package subtitles

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"mitube/internal/ai"
	"mitube/internal/library"
)

// A task run asking for subtitles someone is waiting for keeps the
// language they picked.
func TestRunKeepsTheLanguagePicked(t *testing.T) {
	root := t.TempDir()
	const id = "2026-05-05_party"
	dir := filepath.Join(root, id)
	os.MkdirAll(dir, 0o755)
	for _, file := range []string{"video.mp4", library.ThumbFile, library.StoryboardFile} {
		os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644)
	}
	os.WriteFile(filepath.Join(dir, library.MetaFile), []byte(`{"title":"Party","date":"2026-05-05","video":"video.mp4",`+
		`"duration":2,"videoCodec":"h264","audioCodec":"aac","probed":99}`), 0o644)
	lib, err := library.Open(root, library.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Jobs().Pause()
	s := New(lib, ai.Endpoint{URL: "http://transcription.invalid/v1", Model: "whisper"}, []string{"en", "es"})

	if err := s.Request(id, Ask{Language: "es"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestForRun(id, "", "run_1"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if got := s.chosen[id].Language; got != "es" {
		t.Errorf("language: %q", got)
	}
}

// fixedParty is a library of one video, id, whose subtitles were fixed by
// hand; no ffmpeg can read its clip. Its jobs are paused.
func fixedParty(t *testing.T, id string) *library.Library {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, id)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("video"), 0o644)
	os.WriteFile(filepath.Join(dir, "video.edit1.en.vtt"), []byte("WEBVTT\n\n00:00.000 --> 00:01.000\nHappy birthday!\n"), 0o644)
	os.WriteFile(filepath.Join(dir, library.MetaFile), []byte(`{"title":"Party","date":"2026-05-05","video":"video.mp4",`+
		`"duration":2,"videoCodec":"h264","audioCodec":"aac","probed":99,"subtitles":"video.edit1.en.vtt","subtitlesEdited":true}`), 0o644)
	lib, err := library.Open(root, library.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Jobs().Pause()
	return lib
}

// Subtitles someone fixed by hand after a run took the video stay, and
// its sound isn't sent.
func TestRunLeavesSubtitlesFixedByHand(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the sound was sent")
		http.Error(w, "no", http.StatusInternalServerError)
	}))
	defer fake.Close()
	const id = "2026-05-05_party"
	lib := fixedParty(t, id)
	s := New(lib, ai.Endpoint{URL: fake.URL + "/v1", Key: "sk-test", Model: "whisper"}, nil)

	if err := s.RequestForRun(id, "en", "run_1"); err != nil {
		t.Fatal(err)
	}
	made, err := s.transcribe(id)
	if err != nil || made != (Made{KeptFixed: true}) {
		t.Errorf("made: %+v %v", made, err)
	}
	v, _ := lib.Get(id)
	if v.Subtitles != "video.edit1.en.vtt" || !v.SubtitlesEdited {
		t.Errorf("subtitles: %q, fixed by hand %v", v.Subtitles, v.SubtitlesEdited)
	}

	// An admin agrees to replace the fixes they see, and the subtitles are
	// fixed again before their turn.
	for _, ask := range []Ask{{}, {Replace: "video.en.vtt"}} {
		if err := s.Request(id, ask); err == nil {
			t.Errorf("%+v replaces fixes nobody agreed to replace", ask)
		}
	}
	if err := s.Request(id, Ask{Replace: "video.edit1.en.vtt"}); err != nil {
		t.Fatal(err)
	}
	transcript, err := v.Transcript()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.FixSubtitles(id, transcript.Version, []library.LineFix{{Line: 0, Text: "Happy birthday, Ana!"}}, library.ByPerson("u_1", "Alex")); err != nil {
		t.Fatal(err)
	}
	if made, err := s.transcribe(id); err != nil || made != (Made{KeptFixed: true}) {
		t.Errorf("made after fixing again: %+v %v", made, err)
	}
}

// What someone asked for stays until it's done, so a retry after a failure
// still redoes the fixed subtitles they agreed to replace, in their language.
func TestRetryKeepsWhatWasAsked(t *testing.T) {
	const id = "2026-05-05_party"
	lib := fixedParty(t, id)
	s := New(lib, ai.Endpoint{URL: "http://transcription.invalid/v1", Model: "whisper"}, []string{"en", "es"})
	ask := Ask{Language: "es", Replace: "video.edit1.en.vtt"}
	if err := s.Request(id, ask); err != nil {
		t.Fatal(err)
	}
	lib.Jobs().Resume()
	for deadline := time.Now().Add(30 * time.Second); s.Pending() > 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if st := s.Status(id); st == nil || st.State != "failed" {
		t.Fatalf("made subtitles from a clip nothing can read: %+v", st)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if got := s.chosen[id]; got != ask {
		t.Errorf("asked for, after a failure: %+v, want %+v", got, ask)
	}
}

// A language picked while the video's subtitles are being made can't
// reach the service any more: saying it was taken would be a lie.
func TestLanguageChosenWhileTranscribing(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	asked, answer := make(chan struct{}), make(chan struct{})
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-answer
		w.Write([]byte(`{"language":"english","segments":[{"start":0,"end":1,"text":"Hello."}]}`))
	}))
	defer fake.Close()

	root := t.TempDir()
	dir := filepath.Join(root, "2026-05-05_party")
	os.MkdirAll(dir, 0o755)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=2", "-f", "lavfi", "-i", "sine=duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	lib, err := library.Open(root, library.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.Wait)
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	s := New(lib, ai.Endpoint{URL: fake.URL + "/v1", Key: "sk-test", Model: "whisper"}, []string{"en", "es"})

	if err := s.Request("2026-05-05_party", Ask{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(30 * time.Second):
		t.Fatal("the service was never asked")
	}
	if err := s.Request("2026-05-05_party", Ask{Language: "es"}); err == nil {
		t.Error("Spanish was taken while the subtitles were being made")
	}
	close(answer)
	for deadline := time.Now().Add(30 * time.Second); s.Pending() > 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
}
