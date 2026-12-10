// Package picsearch finds videos by what's in their pictures, in any
// language: "the sea", "a red bus", "nieve". Immich's machine-learning
// service turns frames of each video, and the words searched for, into
// CLIP fingerprints, which are alike when the words describe the picture.
// The frames' fingerprints are kept in data/search/<model>.bin and in
// memory, where a search goes through all of them.
//
// Indexing is local and free, so it runs by itself, as videos arrive.
package picsearch

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"mitube/internal/ai"
	"mitube/internal/jobs"
	"mitube/internal/library"
)

// QueueName names the indexing queue on the library's scheduler.
const QueueName = "pictures"

type Service struct {
	lib    *library.Library
	api    ai.Endpoint
	jobs   *jobs.Queue
	recent recentWords

	fileMu sync.Mutex // one change to the file at a time; taken before mu
	store  store

	mu         sync.Mutex
	dims       int // numbers per fingerprint; 0 until the first is known
	videos     map[string]*video
	searchable []*video        // the videos, for searches to go through; nil after a change
	wasted     int64           // bytes of records in the file that are no longer used
	unreadable map[string]bool // videos ffmpeg couldn't read: only tried again when asked

	unavailable string // why it's off
}

// New loads the fingerprints api's model made, kept in dir, and keeps them
// up to date as videos arrive. With no model set, it's Off; with a file it
// can't use, it's off too, and says why: the fingerprints can be taken
// again, so that needn't stop MiTube.
func New(lib *library.Library, api ai.Endpoint, dir string) *Service {
	s := Off(lib)
	if !api.Enabled() {
		return s
	}
	st := store{file: filepath.Join(dir, fileName(api.Model)), model: api.Model}
	videos, wasted, damage, err := st.load()
	if err == nil && damage != nil {
		log.Printf("picsearch: %s: %v; the videos after it are looked at again", st.file, damage)
		wasted = 0
		if err = st.rewrite(slices.Collect(maps.Values(videos))); err != nil {
			err = fmt.Errorf("%s: %w", st.file, err)
		}
	}
	if err != nil {
		log.Printf("picsearch: OFF: %v", err)
		s.unavailable = fmt.Sprintf("Search by pictures is off: %v. Move the file away and restart MiTube to index the pictures again.", err)
		return s
	}
	s.api, s.store = api, st
	s.videos, s.wasted, s.dims = videos, wasted, st.dims
	frames := 0
	for _, v := range videos {
		frames += len(v.at)
	}
	log.Printf("picsearch: %d videos, %d frames (%.1f MB) of %s", len(videos), frames, float64(s.store.size)/(1<<20), api.Model)
	go s.keepUp()
	return s
}

// Off is the service when search by pictures is turned off.
func Off(lib *library.Library) *Service {
	s := &Service{lib: lib, videos: map[string]*video{}, unreadable: map[string]bool{}}
	s.recent.fetch = s.wordsPrint
	s.jobs = lib.Jobs().New(QueueName, jobs.Heavy, s.index)
	return s
}

func (s *Service) Enabled() bool { return s.api.Enabled() }

// Unavailable says why search by pictures is off; empty while it's on.
func (s *Service) Unavailable() string {
	if s.Enabled() {
		return ""
	}
	return cmp.Or(s.unavailable, "No picture search model is set up (MITUBE_SEARCH_MODEL).")
}

func (s *Service) Host() string { return s.api.Host() }

// fileName is the model's name, made safe for a file name.
func fileName(model string) string {
	return strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) || strings.ContainsRune("._-", r) {
			return r
		}
		return '_'
	}, model) + ".bin"
}

func (s *Service) keepUp() {
	for {
		time.Sleep(time.Minute)
		s.tidy()
		s.queueMissing()
		time.Sleep(14 * time.Minute)
	}
}

// Indexable: the video has a picture to look at.
func Indexable(v library.Video) bool { return v.VideoCodec != "" && v.Duration > 0 }

// Indexed: the video's frames were looked at, and it hasn't been replaced
// by another of a different length since.
func (s *Service) Indexed(v library.Video) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	known := s.videos[v.ID]
	return known != nil && math.Abs(float64(known.length)-v.Duration) < 1
}

// queueMissing queues the videos not indexed yet, but for those ffmpeg
// couldn't read, if the service answers; otherwise each would fail in turn.
// Indexing paused as the service failed goes on.
func (s *Service) queueMissing() {
	if !s.answers() {
		return
	}
	s.jobs.EndPauseFor()
	s.mu.Lock()
	unreadable := maps.Clone(s.unreadable)
	s.mu.Unlock()
	all, _ := s.lib.List(library.Query{})
	for _, v := range all {
		if Indexable(v) && !unreadable[v.ID] && !s.Indexed(v) {
			s.jobs.Add(v.ID)
		}
	}
}

// answers: the service is up. Why not is logged.
func (s *Service) answers() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.api.Check(ctx, "/ping"); err != nil {
		log.Printf("picsearch: %v", err)
		return false
	}
	return true
}

// tidy forgets the videos gone from the library, and writes the file
// afresh once records no longer used are half of it.
func (s *Service) tidy() {
	if s.lib.Loading() || slices.ContainsFunc(s.lib.Sources(), func(src library.Source) bool { return src.Missing }) {
		return // a video may only seem gone
	}
	all, _ := s.lib.List(library.Query{})
	shown := make(map[string]bool, len(all))
	for _, v := range all {
		shown[v.ID] = true
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	s.mu.Lock()
	for id, v := range s.videos {
		if !shown[id] {
			delete(s.videos, id)
			s.wasted += v.size
			s.searchable = nil
		}
	}
	worth := s.wasted > 0 && s.wasted*2 >= s.store.size
	keep := slices.Collect(maps.Values(s.videos))
	s.mu.Unlock()
	if !worth {
		return
	}
	if err := s.store.rewrite(keep); err != nil {
		log.Printf("picsearch: %v", err)
		return
	}
	s.mu.Lock()
	s.wasted = 0
	s.mu.Unlock()
}

// put keeps a video's fingerprints, in the file and for searches, in
// place of those it had.
func (s *Service) put(v *video) error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if err := s.store.add(v); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.videos[v.id]; old != nil {
		s.wasted += old.size
	}
	s.videos[v.id] = v
	s.searchable = nil
	s.dims = s.store.dims
	delete(s.unreadable, v.id)
	return nil
}

// snapshot is the videos for a search to go through, and how long their
// fingerprints are.
func (s *Service) snapshot() ([]*video, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.searchable == nil {
		s.searchable = slices.Collect(maps.Values(s.videos))
	}
	return s.searchable, s.dims
}
