// Package subtitles makes subtitles with a speech-to-text service, one
// video at a time.
package subtitles

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sync"
	"time"

	"mitube/internal/ai"
	"mitube/internal/calendar"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/lowpriority"
	"mitube/internal/usererr"
)

// Speech-quality Opus at audioBitrate keeps maxDuration of audio (21.6 MB)
// under the 25 MB upload limit of OpenAI-compatible APIs.
const (
	audioBitrate = "16k"
	maxDuration  = 3 * time.Hour
)

type Service struct {
	lib       *library.Library
	api       ai.Endpoint
	languages []string // the family's, ISO 639-1; empty trusts Whisper's guess
	jobs      *jobs.Queue

	mu     sync.Mutex
	chosen map[string]string // video ID → the language someone said it's in
}

func New(lib *library.Library, api ai.Endpoint, languages []string) *Service {
	s := &Service{lib: lib, api: api, languages: languages, chosen: map[string]string{}}
	s.jobs = jobs.New("subtitles", func(id string) (any, error) { return nil, s.transcribe(id) })
	return s
}

func (s *Service) Enabled() bool { return s.api.Enabled() }

func (s *Service) Host() string { return s.api.Host() }

// Languages are those someone can say a video is in: the family's, or
// else the ones MiTube itself speaks.
func (s *Service) Languages() []string {
	if len(s.languages) > 0 {
		return s.languages
	}
	return calendar.Languages
}

// Request redoes videos that already have subtitles. lang ("es") is the
// language someone says the video is in, for when the service got it wrong;
// empty lets the service tell.
func (s *Service) Request(id, lang string) error {
	if !s.Enabled() {
		return usererr.Error("No transcription service is set up (MITUBE_TRANSCRIPTION_API_ENDPOINT).")
	}
	v, ok := s.lib.Get(id)
	if !ok {
		return library.ErrNotFound
	}
	switch {
	case v.AudioCodec == "":
		return usererr.Error("This video has no sound.")
	case tooLong(v):
		return usererr.Error(fmt.Sprintf("This video is longer than %s, more than a transcription service takes.", maxDuration))
	case lang != "" && !slices.Contains(s.Languages(), lang):
		return usererr.Error("Pick one of the languages offered.")
	case s.jobs.Status(id) != nil && s.jobs.Status(id).State == "working":
		return usererr.Error("Its subtitles are being made right now; ask again once they're done.")
	}
	s.mu.Lock()
	if lang == "" {
		delete(s.chosen, id)
	} else {
		s.chosen[id] = lang
	}
	s.mu.Unlock()
	s.jobs.Add(id)
	return nil
}

func tooLong(v library.Video) bool {
	return time.Duration(v.Duration*float64(time.Second)) > maxDuration
}

func (s *Service) Missing() []string {
	all, _ := s.lib.List(library.Query{})
	var ids []string
	for _, v := range all {
		if v.AudioCodec != "" && v.Subtitles == "" && !tooLong(v) {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

func (s *Service) RequestAll() int {
	n := 0
	for _, id := range s.Missing() {
		if s.Request(id, "") == nil {
			n++
		}
	}
	return n
}

func (s *Service) Status(id string) *jobs.Status {
	if st := s.jobs.Status(id); st != nil && st.State != "done" {
		return st
	}
	return nil
}

func (s *Service) Pending() int { return s.jobs.Pending() }

func (s *Service) Batch() jobs.Batch { return s.jobs.Batch() }

func (s *Service) transcribe(id string) error {
	v, ok := s.lib.Get(id)
	if !ok {
		return library.ErrNotFound
	}
	audio, err := extractAudio(v.VideoFile())
	if err != nil {
		return err
	}
	defer os.Remove(audio)
	s.mu.Lock()
	lang := s.chosen[id]
	delete(s.chosen, id)
	s.mu.Unlock()
	t, err := s.api.Transcribe(context.Background(), audio, lang)
	if err != nil {
		return err
	}
	if lang == "" && len(s.languages) > 0 && !slices.Contains(s.languages, t.Language) {
		t = s.inFamilyLanguage(audio, t)
	}
	cues := make([]library.Cue, len(t.Segments))
	for i, seg := range t.Segments {
		cues[i] = library.Cue{Start: seg.Start, End: seg.End, Text: seg.Text}
	}
	_, err = s.lib.SetSubtitles(id, t.Language, cues)
	return err
}

// Whisper guesses the language from the first 30 seconds, so music or a
// stranger there makes it transcribe, or even translate, into the wrong one.
// Each of the family's languages is tried instead, and the likeliest kept.
func (s *Service) inFamilyLanguage(audio string, guess ai.Transcript) ai.Transcript {
	best, found := guess, false
	for _, lang := range s.languages {
		t, err := s.api.Transcribe(context.Background(), audio, lang)
		if err == nil && (!found || t.Confidence > best.Confidence) {
			best, found = t, true
		}
	}
	return best
}

func extractAudio(video string) (string, error) {
	f, err := os.CreateTemp("", "mitube-audio-*.ogg")
	if err != nil {
		return "", err
	}
	f.Close()
	// Far faster than real time; the limit only stops a file that hangs.
	const limit = 2 * time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-y", "-i", video, "-vn", "-ac", "1", "-ar", "16000",
		"-c:a", "libopus", "-b:a", audioBitrate, f.Name())
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = lowpriority.Start(cmd)
	if err == nil {
		err = cmd.Wait()
	}
	if err != nil {
		os.Remove(f.Name())
		if ctx.Err() != nil {
			return "", fmt.Errorf("extracting the sound: not done after %v", limit)
		}
		return "", fmt.Errorf("extracting the sound: %v: %s", err, out.Bytes())
	}
	return f.Name(), nil
}
