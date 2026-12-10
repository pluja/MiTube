package faces

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync"
	"testing"

	"mitube/internal/ai"
)

// seen is a face the fake service finds in a frame: whose, and where.
type seen struct {
	who int // see signature
	box box
}

// signature is a face signature as long as the service's, one for each who.
func signature(who int) vector {
	v := make([]float32, 64)
	v[who] = 1
	return v
}

// immich fakes Immich's machine-learning service: found says who is in each
// frame it's sent.
func immich(t *testing.T, found func(frame image.Image) []seen) ai.Endpoint {
	var mu sync.Mutex // found runs on the server's goroutines
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.Write([]byte("pong"))
			return
		}
		upload, _, err := r.FormFile("image")
		if r.URL.Path != "/predict" || err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		frame, err := jpeg.Decode(upload)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		mu.Lock()
		faces := found(frame)
		mu.Unlock()
		out := []map[string]any{}
		for _, f := range faces {
			embedding, _ := json.Marshal([]float32(signature(f.who))) // numbers, as Immich sends them
			out = append(out, map[string]any{"score": 0.9, "embedding": string(embedding),
				"boundingBox": map[string]float64{"x1": f.box.X1, "y1": f.box.Y1, "x2": f.box.X2, "y2": f.box.Y2}})
		}
		json.NewEncoder(w).Encode(map[string]any{"facial-recognition": out})
	}))
	t.Cleanup(fake.Close)
	return ai.Endpoint{URL: fake.URL, Model: "test"}
}

// film writes a clip made from ffmpeg's arguments.
func film(t *testing.T, path string, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	args = append(append([]string{"-v", "error", "-y"}, args...), "-c:v", "libx264", "-pix_fmt", "yuv420p", path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
}

// Old tapes have wide pixels (720×576 shown as 16:9): faces are looked for
// in frames the shape people see.
func TestScanSquaresWidePixels(t *testing.T) {
	_, lib := newLibrary(t, map[string][]vector{"2001-01-01_tape": nil}, nil)
	v, _ := lib.Get("2001-01-01_tape")
	film(t, v.VideoFile(), "-f", "lavfi", "-i", "testsrc2=size=720x576:duration=4", "-vf", "setsar=64/45")
	var sizes []string
	api := immich(t, func(frame image.Image) []seen {
		sizes = append(sizes, fmt.Sprintf("%dx%d", frame.Bounds().Dx(), frame.Bounds().Dy()))
		return nil
	})
	if _, _, err := scan(context.Background(), api, v); err != nil {
		t.Fatal(err)
	}
	if len(sizes) == 0 {
		t.Fatal("no frames looked at")
	}
	for _, size := range sizes {
		if size != "1024x576" {
			t.Errorf("frames looked at: %v, want 1024x576", sizes)
			break
		}
	}
}
