// Package faces finds the people in each video with Immich's
// machine-learning service, gathers the same face across videos, and turns
// what someone confirms into names in meta.json.
//
// Scanning is local and free, so it runs by itself: every video gets
// faces.json and faces.jpg next to it, and new videos are picked up as they
// arrive.
package faces

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"mitube/internal/ai"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

const settleBatch = 200

// QueueName names the scanning queue on the library's scheduler.
const QueueName = "faces"

type Service struct {
	lib       *library.Library
	api       ai.Endpoint
	jobs      *jobs.Queue
	birthdays func() map[string]string // by name; nil without people's profiles

	mu      sync.Mutex
	idx     *index
	damaged map[string]bool // videos ffmpeg couldn't read: only tried again when asked
}

func New(lib *library.Library, api ai.Endpoint, birthdays func() map[string]string) *Service {
	s := &Service{lib: lib, api: api, birthdays: birthdays, idx: newIndex(), damaged: map[string]bool{}}
	s.jobs = lib.Jobs().New(QueueName, jobs.Heavy, s.scanQueued)
	if api.Enabled() {
		go s.keepUp()
	}
	return s
}

// scanQueued is Rescan for the queue, which waits while the service fails
// rather than reading each video waiting only to fail on it.
func (s *Service) scanQueued(id string) (any, error) {
	result, err := s.Rescan(id)
	if errors.Is(err, errService) {
		s.jobs.PauseFor(fmt.Sprintf("%s failed, so finding faces waits. MiTube tries it again every 15 minutes; Resume tries now.", s.Host()))
	}
	return result, err
}

func (s *Service) Enabled() bool { return s.api.Enabled() }

func (s *Service) Host() string { return s.api.Host() }

func (s *Service) keepUp() {
	for {
		time.Sleep(time.Minute)
		s.RequestAll(context.Background(), false)
		time.Sleep(14 * time.Minute)
	}
}

// RequestAll queues every video not scanned yet, if the service answers;
// otherwise each would fail in turn. A video ffmpeg couldn't read (a
// damaged file) is only tried again on retry, or each round would read it
// again; one the service failed on is tried again each round, and scans
// paused as it failed go on.
func (s *Service) RequestAll(ctx context.Context, retry bool) (int, error) {
	if !s.Enabled() {
		return 0, nil
	}
	if err := s.Ping(ctx); err != nil {
		return 0, err
	}
	s.jobs.EndPauseFor()
	return s.queue(s.missing(retry)), nil
}

// queue says how many it queued: a video already waiting isn't queued twice.
func (s *Service) queue(ids []string) int {
	n := 0
	for _, id := range ids {
		if s.jobs.Add(id) {
			n++
		}
	}
	return n
}

// Ping says, as an error meant for people, if the service doesn't answer.
func (s *Service) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.api.Check(ctx, "/ping"); err != nil {
		log.Printf("faces: %v", err)
		return usererr.Error(fmt.Sprintf("%s doesn't answer.", s.Host()))
	}
	return nil
}

func (s *Service) missing(retry bool) []string {
	s.mu.Lock()
	if retry {
		clear(s.damaged)
	}
	s.mu.Unlock()
	ids := s.Unscanned()
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(ids, func(id string) bool { return s.damaged[id] })
}

// Unscanned are the videos with a picture not scanned yet, those ffmpeg
// couldn't read included.
func (s *Service) Unscanned() []string {
	return s.videosWhere(func(iv *indexed) bool { return !iv.scanned })
}

func (s *Service) Scanned() []string {
	return s.videosWhere(func(iv *indexed) bool { return iv.scanned })
}

// ScannedWithoutSpans are the videos scanned before faces.json said when
// each face is on screen: a page shows each person there from their first
// sighting to their last.
func (s *Service) ScannedWithoutSpans() []string {
	return s.videosWhere(func(iv *indexed) bool { return iv.scanned && iv.file.Version < spansVersion })
}

func (s *Service) videosWhere(keep func(*indexed) bool) []string {
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for _, iv := range s.idx.videos {
		if keep(iv) {
			ids = append(ids, iv.v.ID)
		}
	}
	return ids
}

type Overview struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host,omitempty"`
	Videos  int    `json:"videos"`  // with a picture
	Scanned int    `json:"scanned"` // of those
	Pending int    `json:"pending"`
	Faces   int    `json:"faces"`
	Named   int    `json:"named"`
}

func (s *Service) Overview() Overview {
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	o := Overview{Enabled: s.Enabled(), Host: s.Host(), Pending: s.jobs.Pending()}
	for _, v := range s.idx.videos {
		o.Videos++
		if v.scanned {
			o.Scanned++
		}
		for _, e := range v.entries {
			o.Faces++
			if e.face.Person != "" {
				o.Named++
			}
		}
	}
	return o
}

// settle matches the waiting faces a few at a time, so the rest of the app
// is served in between.
func (s *Service) settle() {
	for {
		s.mu.Lock()
		done := s.idx.settle(settleBatch)
		s.mu.Unlock()
		if done {
			return
		}
	}
}

// sync brings the index in line with the library: new, moved and removed
// videos. Only videos it hasn't seen in that folder are read from disk.
func (s *Service) sync() {
	all, _ := s.lib.List(library.Query{})
	type found struct {
		v   library.Video
		f   File
		err error // reading faces.json
	}
	var fresh []found
	s.mu.Lock()
	keep := make(map[string]bool, len(all))
	var unknown []library.Video
	for _, v := range all {
		if v.VideoCodec == "" {
			continue
		}
		keep[v.ID] = true
		if e := s.idx.videos[v.ID]; e == nil || e.v.Dir() != v.Dir() {
			unknown = append(unknown, v)
		} else {
			e.v = v // titles and people change
		}
	}
	for id := range s.idx.videos {
		if !keep[id] {
			s.idx.drop(id)
		}
	}
	s.mu.Unlock()

	for _, v := range unknown { // outside the lock: a cold disk is slow
		f, err := readFile(v.Dir())
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("faces: %s: %s can't be read, so it's left as it is: %v", v.ID, library.FacesFile, err)
		}
		fresh = append(fresh, found{v, f, err})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range fresh {
		if e := s.idx.videos[x.v.ID]; e != nil && e.v.Dir() == x.v.Dir() {
			continue // scanned meanwhile
		}
		switch {
		case x.err == nil:
			s.idx.put(x.v, x.f, true)
		case errors.Is(x.err, os.ErrNotExist):
			s.idx.put(x.v, File{}, false)
		default:
			s.idx.putUnreadable(x.v)
		}
	}
	if s.birthdays != nil {
		s.idx.setBirthdays(s.birthdays())
	}
}

// unreadableError is why a scan won't write over a faces.json it can't read:
// every decision in it would be lost.
func unreadableError(err error) error {
	return usererr.Error(fmt.Sprintf("This video's %s can't be read (%v): mend it or move it away to scan the video again.", library.FacesFile, err))
}

func readFile(dir string) (File, error) {
	b, err := os.ReadFile(filepath.Join(dir, library.FacesFile))
	if err != nil {
		return File{}, err
	}
	var f File
	return f, json.Unmarshal(b, &f)
}
