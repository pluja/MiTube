// Package subtitles makes subtitles for videos with a speech-to-text
// service (see ai.Endpoint.Transcribe), one video at a time, on request:
// for one video, or for every video that has sound and no subtitles yet.
package subtitles

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"

	"mitube/internal/ai"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// maxDuration: longer audio is too big for the API's 25 MB upload limit.
const maxDuration = 3 * time.Hour

// Status of a video's subtitles while they're being made.
type Status struct {
	State string `json:"state"` // queued | working | failed
	Error string `json:"error,omitempty"`
}

type Service struct {
	lib   *library.Library
	api   ai.Endpoint
	queue chan string
	mu    sync.Mutex
	jobs  map[string]*Status
}

// New starts the service; with a disabled endpoint it does nothing.
func New(lib *library.Library, api ai.Endpoint) *Service {
	s := &Service{lib: lib, api: api, queue: make(chan string, 1<<16), jobs: map[string]*Status{}}
	if api.Enabled() {
		go s.worker()
	}
	return s
}

func (s *Service) Enabled() bool { return s.api.Enabled() }

// Host is where audio is sent, for the UI to say so.
func (s *Service) Host() string { return s.api.Host() }

// Request queues one video (again, if it already has subtitles).
func (s *Service) Request(id string) error {
	if !s.Enabled() {
		return usererr.Error("No transcription service is set up (MITUBE_TRANSCRIPTION_API_ENDPOINT).")
	}
	v, ok := s.lib.Get(id)
	if !ok {
		return library.ErrNotFound
	}
	if v.AudioCodec == "" {
		return usererr.Error("This video has no sound.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.jobs[id]; st != nil && st.State != "failed" {
		return nil // already on it
	}
	s.jobs[id] = &Status{State: "queued"}
	s.queue <- id
	return nil
}

// Missing lists the videos that have sound and no subtitles.
func (s *Service) Missing() []string {
	all, _ := s.lib.List(library.Query{})
	var ids []string
	for _, v := range all {
		if v.AudioCodec != "" && v.Subtitles == "" {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

// RequestAll queues every video still missing subtitles.
func (s *Service) RequestAll() int {
	n := 0
	for _, id := range s.Missing() {
		if s.Request(id) == nil {
			n++
		}
	}
	return n
}

// Status of a queued or failed video; nil when there's nothing going on.
func (s *Service) Status(id string) *Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.jobs[id]; st != nil {
		c := *st
		return &c
	}
	return nil
}

// Pending counts videos queued or being transcribed.
func (s *Service) Pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, st := range s.jobs {
		if st.State != "failed" {
			n++
		}
	}
	return n
}

func (s *Service) set(id string, st *Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st == nil {
		delete(s.jobs, id)
	} else {
		s.jobs[id] = st
	}
}

func (s *Service) worker() {
	for id := range s.queue {
		s.set(id, &Status{State: "working"})
		start := time.Now()
		lang, n, err := s.transcribe(id)
		if err != nil {
			log.Printf("subtitles: %s: %v", id, err)
			s.set(id, &Status{State: "failed", Error: err.Error()})
			continue
		}
		log.Printf("subtitles: %s: %d lines in %s (%s)", id, n, lang, time.Since(start).Round(time.Second))
		s.set(id, nil)
	}
}

func (s *Service) transcribe(id string) (lang string, lines int, err error) {
	v, ok := s.lib.Get(id)
	if !ok {
		return "", 0, library.ErrNotFound
	}
	if time.Duration(v.Duration*float64(time.Second)) > maxDuration {
		return "", 0, fmt.Errorf("longer than %s", maxDuration)
	}
	audio, err := extractAudio(v.VideoFile())
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(audio)
	t, err := s.api.Transcribe(context.Background(), audio)
	if err != nil {
		return "", 0, err
	}
	cues := make([]library.Cue, len(t.Segments))
	for i, seg := range t.Segments {
		cues[i] = library.Cue{Start: seg.Start, End: seg.End, Text: seg.Text}
	}
	_, err = s.lib.SetSubtitles(id, t.Language, cues)
	return t.Language, len(cues), err
}

// extractAudio makes a small speech-quality copy of the sound: mono,
// 16 kHz, Opus at 20 kbit/s (about 9 MB an hour).
func extractAudio(video string) (string, error) {
	f, err := os.CreateTemp("", "mitube-audio-*.ogg")
	if err != nil {
		return "", err
	}
	f.Close()
	out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-i", video, "-vn", "-ac", "1", "-ar", "16000",
		"-c:a", "libopus", "-b:a", "20k", f.Name()).CombinedOutput()
	if err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("extracting the sound: %v: %s", err, out)
	}
	return f.Name(), nil
}
