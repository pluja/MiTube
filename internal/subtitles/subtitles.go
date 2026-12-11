// Package subtitles makes subtitles with a speech-to-text service, one
// video at a time.
package subtitles

import (
	"bytes"
	"context"
	"errors"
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

// QueueName names its queue on the library's scheduler.
const QueueName = "subtitles"

type Service struct {
	lib       *library.Library
	api       ai.Endpoint
	languages []string // the family's, ISO 639-1; empty trusts Whisper's guess
	jobs      *jobs.Queue

	mu     sync.Mutex
	chosen map[string]Ask // by video ID
}

// Ask is what someone asked for a video's subtitles.
type Ask struct {
	Language string // "es": the one spoken in it, for when the service got it wrong; empty lets the service tell
	// The file of subtitles fixed by hand someone agreed to replace; fixed
	// again since, they stay.
	Replace string
}

func New(lib *library.Library, api ai.Endpoint, languages []string) *Service {
	s := &Service{lib: lib, api: api, languages: languages, chosen: map[string]Ask{}}
	s.jobs = lib.Jobs().New(QueueName, jobs.Light, func(id string) (any, error) { return s.transcribe(id) })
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

// Request makes or redoes a video's subtitles, for someone waiting.
func (s *Service) Request(id string, ask Ask) error {
	if err := s.check(id, ask.Language); err != nil {
		return err
	}
	if v, _ := s.lib.Get(id); v.SubtitlesEdited && v.Subtitles != ask.Replace {
		return usererr.Error("Someone fixed lines of these subtitles by hand meanwhile. Open the page again to redo them anyway.")
	}
	if st := s.jobs.Status(id); st != nil && st.State == "working" {
		return usererr.Error("Its subtitles are being made right now; ask again once they're done.")
	}
	s.choose(id, ask)
	s.jobs.AddAt(id, jobs.PriorityWaiting)
	return nil
}

// RequestForRun is Request for an admin's task run. Subtitles being made
// already count for the run, whatever their language, and so do those
// someone is waiting for, in the language they picked. Subtitles fixed by
// hand stay.
func (s *Service) RequestForRun(id, lang, run string) error {
	if err := s.check(id, lang); err != nil {
		return err
	}
	st := s.jobs.Status(id)
	working := st != nil && st.State == "working"
	if !working && s.jobs.Priority(id) != jobs.PriorityWaiting {
		s.choose(id, Ask{Language: lang})
	}
	s.jobs.AddForRun(id, run)
	return nil
}

func (s *Service) check(id, lang string) error {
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
	}
	return nil
}

func (s *Service) choose(id string, ask Ask) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ask == (Ask{}) {
		delete(s.chosen, id)
	} else {
		s.chosen[id] = ask
	}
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

// Cleaner is when subtitles got cleaner: since then, each line Whisper
// isn't sure of is dropped, where before only whole videos of it were.
var Cleaner = time.Date(2026, time.December, 9, 10, 4, 53, 0, time.FixedZone("CET", 60*60))

// Redoable says whether the video has subtitles a service could make again.
func Redoable(v library.Video) bool { return v.AudioCodec != "" && v.Subtitles != "" && !tooLong(v) }

// MadeBeforeCleaner says whether the video's subtitles were written before
// Cleaner and say something: the cleaning only drops lines, so empty ones
// would stay empty.
func MadeBeforeCleaner(v library.Video) bool {
	if !v.Captions {
		return false
	}
	info, err := os.Stat(v.SubtitleFile())
	return err == nil && info.ModTime().Before(Cleaner)
}

func (s *Service) Status(id string) *jobs.Status {
	if st := s.jobs.Status(id); st != nil && st.State != "done" {
		return st
	}
	return nil
}

func (s *Service) Pending() int { return s.jobs.Pending() }

// Made is how a video's subtitles came out.
type Made struct {
	Lines     int  `json:"lines"`               // none when nothing clear was said
	KeptFixed bool `json:"keptFixed,omitempty"` // they were fixed by hand meanwhile, and stayed as they were
}

// transcribe does what was asked for the video. What was asked stays for a
// retry until it's done.
func (s *Service) transcribe(id string) (Made, error) {
	s.mu.Lock()
	ask := s.chosen[id]
	s.mu.Unlock()
	made, err := s.transcribeAs(id, ask)
	if err == nil {
		s.mu.Lock()
		if s.chosen[id] == ask {
			delete(s.chosen, id)
		}
		s.mu.Unlock()
	}
	return made, err
}

// transcribeAs replaces the video's subtitles only once the new ones are made.
func (s *Service) transcribeAs(id string, ask Ask) (Made, error) {
	v, ok := s.lib.Get(id)
	if !ok {
		return Made{}, library.ErrNotFound
	}
	if v.SubtitlesEdited && v.Subtitles != ask.Replace {
		return Made{KeptFixed: true}, nil
	}
	var audio string
	err := s.jobs.Heavy(func() (err error) {
		audio, err = extractAudio(v.VideoFile())
		return err
	})
	if err != nil {
		return Made{}, err
	}
	defer os.Remove(audio)
	t, err := s.api.Transcribe(context.Background(), audio, ask.Language)
	if err != nil {
		return Made{}, err
	}
	if ask.Language == "" && len(s.languages) > 0 && !slices.Contains(s.languages, t.Language) {
		t = s.inFamilyLanguage(audio, t)
	}
	cues := make([]library.Cue, len(t.Segments))
	for i, seg := range t.Segments {
		cues[i] = library.Cue{Start: seg.Start, End: seg.End, Text: seg.Text}
	}
	if ask.Replace != "" {
		_, err = s.lib.ReplaceSubtitles(id, ask.Replace, t.Language, cues)
	} else {
		_, err = s.lib.SetSubtitles(id, t.Language, cues)
	}
	switch {
	case errors.Is(err, library.ErrSubtitlesFixed):
		return Made{KeptFixed: true}, nil
	case err != nil:
		return Made{}, err
	}
	return Made{Lines: len(cues)}, nil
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
