// Package subtitles makes subtitles for videos with a speech-to-text
// service (see ai.Endpoint.Transcribe), one video at a time, on request:
// for one video, or for every video that has sound and no subtitles yet.
package subtitles

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"mitube/internal/ai"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// maxDuration: longer audio is too big for the API's 25 MB upload limit.
const maxDuration = 3 * time.Hour

type Service struct {
	lib  *library.Library
	api  ai.Endpoint
	jobs *jobs.Queue
}

// New starts the service; with a disabled endpoint it does nothing.
func New(lib *library.Library, api ai.Endpoint) *Service {
	s := &Service{lib: lib, api: api}
	s.jobs = jobs.New("subtitles", func(id string) (any, error) { return nil, s.transcribe(id) })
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
	s.jobs.Add(id)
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

// Status of a video's subtitles while they're made (or if that failed);
// nil when there's nothing going on.
func (s *Service) Status(id string) *jobs.Status {
	if st := s.jobs.Status(id); st != nil && st.State != "done" {
		return st
	}
	return nil
}

// Pending counts videos queued or being transcribed.
func (s *Service) Pending() int { return s.jobs.Pending() }

func (s *Service) transcribe(id string) error {
	v, ok := s.lib.Get(id)
	if !ok {
		return library.ErrNotFound
	}
	if time.Duration(v.Duration*float64(time.Second)) > maxDuration {
		return fmt.Errorf("longer than %s", maxDuration)
	}
	audio, err := extractAudio(v.VideoFile())
	if err != nil {
		return err
	}
	defer os.Remove(audio)
	t, err := s.api.Transcribe(context.Background(), audio)
	if err != nil {
		return err
	}
	cues := make([]library.Cue, len(t.Segments))
	for i, seg := range t.Segments {
		cues[i] = library.Cue{Start: seg.Start, End: seg.End, Text: seg.Text}
	}
	_, err = s.lib.SetSubtitles(id, t.Language, cues)
	return err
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
