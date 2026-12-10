package server

import (
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"mitube/internal/ai"
	"mitube/internal/library"
	"mitube/internal/picsearch"
)

func TestSearchByPictures(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	// The fake service's fingerprint of a frame is the colour in its middle;
	// "lake" is blue.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := make([]float32, 64)
		v[63] = 0.05
		if r.URL.Path != "/predict" || r.ParseMultipartForm(10<<20) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if upload, _, err := r.FormFile("image"); err == nil {
			frame, err := jpeg.Decode(upload)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			b := frame.Bounds()
			red, green, blue, _ := frame.At(b.Dx()/2, b.Dy()/2).RGBA()
			v[0], v[1], v[2] = float32(red), float32(green), float32(blue)
		} else if r.FormValue("text") == "lake" {
			v[2] = 1
		} else {
			v[3] = 1
		}
		numbers, _ := json.Marshal(v)
		json.NewEncoder(w).Encode(map[string]string{"clip": string(numbers)})
	}))
	defer fake.Close()

	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		for name, colour := range map[string]string{"2026-05-05_lake": "blue", "2026-06-06_garden": "red", "2026-07-07_boat": "blue"} {
			dir := filepath.Join(d.Library.Root, name)
			os.MkdirAll(dir, 0o755)
			if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color="+colour+":size=320x240:duration=4",
				"-c:v", "libx264", "-pix_fmt", "yuv420p", filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
				t.Fatalf("ffmpeg: %v %s", err, out)
			}
		}
		pictures, err := picsearch.New(d.Library, ai.Endpoint{URL: fake.URL, Model: "test-model"}, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		d.Pictures = pictures
	})
	admin, fam := adminAndFamilyOn(t, srv, st)

	code, run := admin.do("POST", "/api/admin/tasks", map[string]any{"kind": "search.pictures", "scope": map[string]any{"type": "all"}})
	if code != 200 || run["total"] != 3.0 {
		t.Fatalf("index pictures: %d %v", code, run)
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, tasks := admin.do("GET", "/api/admin/tasks", nil)
		if history := tasks["history"].([]any); len(history) > 0 {
			if r := history[0].(map[string]any); r["done"] != 3.0 {
				t.Fatalf("finished run: %v", r)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("indexing never finished")
		}
	}

	found := func(query string) (string, bool) {
		t.Helper()
		_, res := fam.do("GET", "/api/videos?"+query, nil)
		var items []string
		for _, item := range res["items"].([]any) {
			v := item.(map[string]any)
			if at, ok := v["seenAt"]; ok {
				items = append(items, fmt.Sprintf("%s@%v", v["id"], at))
			} else {
				items = append(items, v["id"].(string))
			}
		}
		return fmt.Sprint(items), res["picturesFailed"] == true
	}
	for query, want := range map[string]string{
		"q=lake":                 "[2026-05-05_lake 2026-07-07_boat@0]",
		"q=lake&from=2026-07-01": "[2026-07-07_boat@0]",
		"q=lake&order=oldest":    "[2026-05-05_lake 2026-07-07_boat@0]",
		"q=garden":               "[2026-06-06_garden]",
	} {
		if got, failed := found(query); got != want || failed {
			t.Errorf("%s: %s (failed: %v), want %s", query, got, failed, want)
		}
	}
	if _, facets := fam.do("GET", "/api/facets?q=lake", nil); fmt.Sprint(facets["years"]) != "[map[count:2 value:2026]]" {
		t.Errorf("facets count picture matches: %v", facets["years"])
	}

	// With the service down, words still find what they find.
	fake.Close()
	if got, failed := found("q=boat"); got != "[2026-07-07_boat]" || !failed {
		t.Errorf("service down: %s (failed: %v)", got, failed)
	}
}
