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

	if err := s.Request(id, "es"); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestForRun(id, "", "run_1"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if got := s.chosen[id]; got != "es" {
		t.Errorf("language: %q", got)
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

	if err := s.Request("2026-05-05_party", ""); err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(30 * time.Second):
		t.Fatal("the service was never asked")
	}
	if err := s.Request("2026-05-05_party", "es"); err == nil {
		t.Error("Spanish was taken while the subtitles were being made")
	}
	close(answer)
	for deadline := time.Now().Add(30 * time.Second); s.Pending() > 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
}
