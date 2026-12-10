package suggest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"mitube/internal/ai"
	"mitube/internal/library"
)

// A review run that joins a video while the AI looks at it for an apply
// run gets the suggestion for review: it isn't applied behind its back.
func TestRunJoiningMidwayIsHeard(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "IMG_0001"), 0o755)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p",
		filepath.Join(root, "IMG_0001", "video.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	lib, err := library.Open(root, library.Options{Data: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.Wait)
	lib.Scan()
	lib.Wait()

	asked, answer := make(chan struct{}), make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-answer
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{
			"content": `{"title": "Kites over the dunes", "description": "Two kites tangle.", "tags": ["kite"]}`}}}})
	}))
	t.Cleanup(model.Close)
	waiting, err := OpenWaiting(filepath.Join(t.TempDir(), "suggestions.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(lib, ai.Endpoint{URL: model.URL + "/v1", Model: "qwen2.5vl:7b"}, "en", nil, nil, waiting)
	before := video(t, lib, "IMG_0001")

	s.RequestForRun("IMG_0001", "run_apply", ModeApply)
	<-asked
	s.RequestForRun("IMG_0001", "run_review", ModeReview)
	close(answer)
	s.applying.Wait()

	if v := video(t, lib, "IMG_0001"); v.Title != before.Title || v.TitleModel != "" {
		t.Errorf("applied with a review run waiting for it: %+v", v.Meta)
	}
	reviews, _ := s.Reviews(0, 10)
	if len(reviews) != 1 || reviews[0].Title != "Kites over the dunes" {
		t.Fatalf("waiting: %+v", reviews)
	}
	if p, _ := s.waiting.get(reviews[0].ID); !slices.Equal(p.Runs, []string{"run_apply", "run_review"}) {
		t.Errorf("made for runs %v", p.Runs)
	}
}
