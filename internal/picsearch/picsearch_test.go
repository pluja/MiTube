package picsearch

import (
	"context"
	"encoding/json"
	"image/jpeg"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"mitube/internal/ai"
	"mitube/internal/library"
)

// fakeCLIP fakes Immich's machine-learning service: a frame's fingerprint
// is its average colour, and words name a colour, or else nothing seen.
type fakeCLIP struct {
	mu       sync.Mutex
	pictures int  // frames asked about
	words    int  // words asked about
	down     bool // answers what it's asked with an error, but pings
}

var colours = map[string][3]float32{"red": {1, 0, 0}, "rojo": {1, 0, 0}, "green": {0, 1, 0}, "blue": {0, 0, 1}}

const (
	visualEntries  = `{"clip":{"visual":{"modelName":"test-model"}}}`
	textualEntries = `{"clip":{"textual":{"modelName":"test-model","options":{"language":"en"}}}}`
)

func (f *fakeCLIP) serve(t *testing.T) ai.Endpoint {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.Write([]byte("pong"))
			return
		}
		if r.URL.Path != "/predict" || r.ParseMultipartForm(10<<20) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if f.isDown() {
			http.Error(w, "out of memory", 500)
			return
		}
		v := make([]float32, 64)
		v[63] = 0.05 // never all zeros
		upload, _, imageErr := r.FormFile("image")
		switch entries := r.FormValue("entries"); {
		case entries == visualEntries && imageErr == nil:
			frame, err := jpeg.Decode(upload)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			b := frame.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					r, g, bl, _ := frame.At(x, y).RGBA()
					v[0], v[1], v[2] = v[0]+float32(r), v[1]+float32(g), v[2]+float32(bl)
				}
			}
			f.count(&f.pictures)
		case entries == textualEntries && r.FormValue("text") != "":
			if c, ok := colours[r.FormValue("text")]; ok {
				v[0], v[1], v[2] = c[0], c[1], c[2]
			} else {
				v[3] = 1
			}
			f.count(&f.words)
		default:
			http.Error(w, "bad request: "+entries, 400)
			return
		}
		numbers, _ := json.Marshal(v)
		json.NewEncoder(w).Encode(map[string]string{"clip": string(numbers)})
	}))
	t.Cleanup(srv.Close)
	return ai.Endpoint{URL: srv.URL, Model: "test-model"}
}

func (f *fakeCLIP) count(n *int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*n++
}

func (f *fakeCLIP) isDown() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.down
}

func (f *fakeCLIP) setDown(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
}

func (f *fakeCLIP) asked() (pictures, words int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pictures, f.words
}

// film writes a clip made from ffmpeg's arguments into a new folder of
// the library.
func film(t *testing.T, root, name string, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := filepath.Join(root, name)
	os.MkdirAll(dir, 0o755)
	args = append(append([]string{"-v", "error", "-y"}, args...), "-c:v", "libx264", "-pix_fmt", "yuv420p", filepath.Join(dir, "video.mp4"))
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
}

// colourClips: a still red shot, and a red shot then a blue one.
func colourClips(t *testing.T, root string) {
	film(t, root, "2001-01-01_red-kite", "-f", "lavfi", "-i", "color=red:size=320x240:duration=30")
	film(t, root, "2002-01-01_two-shots", "-f", "lavfi", "-i", "color=red:size=320x240:duration=10",
		"-f", "lavfi", "-i", "color=blue:size=320x240:duration=10", "-filter_complex", "concat=n=2")
}

func openLibrary(t *testing.T, root string) *library.Library {
	t.Helper()
	lib, err := library.Open(root, library.Options{Data: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	return lib
}

func open(t *testing.T, lib *library.Library, api ai.Endpoint, dir string) *Service {
	t.Helper()
	s := New(lib, api, dir)
	if !s.Enabled() {
		t.Fatal(s.Unavailable())
	}
	return s
}

// indexAll is the upkeep that runs every quarter of an hour.
func indexAll(s *Service) {
	s.queueMissing()
	s.jobs.Wait()
}

func found(t *testing.T, s *Service, words string) map[string]library.Sighting {
	t.Helper()
	got, err := s.Find(context.Background(), words)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestIndexKeepsOneFrameAShotAndReloads(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	colourClips(t, root)
	lib := openLibrary(t, root)
	var clip fakeCLIP
	api := clip.serve(t)
	s := open(t, lib, api, dir)

	indexAll(s)
	if pictures, _ := clip.asked(); pictures != 3 {
		t.Errorf("frames sent: %d, want 1 for the still shot and 2 for the two shots", pictures)
	}
	if v := s.videos["2002-01-01_two-shots"]; v == nil || !slices.Equal(v.at, []float32{0, 10}) {
		t.Errorf("frames kept of the two shots: %+v", v)
	}

	again := open(t, lib, api, dir)
	for _, id := range []string{"2001-01-01_red-kite", "2002-01-01_two-shots"} {
		v, _ := lib.Get(id)
		if !again.Indexed(v) {
			t.Errorf("%s isn't indexed after loading the file", id)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "test-model.bin")); err != nil {
		t.Error(err)
	}
	if got := found(t, again, "blue"); len(got) != 1 || got["2002-01-01_two-shots"].At != 10 {
		t.Errorf("blue: %+v, want the second shot, 10 seconds in", got)
	}
	if got := found(t, again, "rojo"); len(got) != 2 || got["2001-01-01_red-kite"].At != 0 {
		t.Errorf("rojo: %+v, want both", got)
	}
	if got := found(t, again, "a dog"); len(got) != 0 {
		t.Errorf("words no picture shows found %+v", got)
	}

	// What the words find comes first; what only the pictures show after,
	// with the second it's seen at.
	q := library.Query{Q: "red"}
	q.Pictures = found(t, again, library.PictureWords(q.Q))
	items, _ := lib.List(q)
	if len(items) != 2 || items[0].ID != "2001-01-01_red-kite" || items[0].SeenAt != nil ||
		items[1].ID != "2002-01-01_two-shots" || items[1].SeenAt == nil || *items[1].SeenAt != 0 {
		t.Errorf("listed: %+v", items)
	}
}

// When the service fails, indexing pauses and says why, rather than
// reading each video waiting only to fail on it; it goes on once the
// service answers again.
func TestServiceFailingPausesIndexing(t *testing.T) {
	root := t.TempDir()
	colourClips(t, root)
	lib := openLibrary(t, root)
	var clip fakeCLIP
	clip.setDown(true)
	s := open(t, lib, clip.serve(t), t.TempDir())

	s.queueMissing()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if r := s.jobs.Report(); len(r.Batch.Failed) == 1 && r.Working == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the first video never failed: %+v", s.jobs.Report())
		}
	}
	time.Sleep(20 * time.Millisecond)
	if r := s.jobs.Report(); !r.Paused || !strings.Contains(r.Why, s.Host()) || r.Waiting != 1 || len(r.Batch.Failed) != 1 {
		t.Errorf("after the service failed: %+v", r)
	}

	clip.setDown(false)
	indexAll(s)
	for _, id := range []string{"2001-01-01_red-kite", "2002-01-01_two-shots"} {
		if v, _ := lib.Get(id); !s.Indexed(v) {
			t.Errorf("%s isn't indexed once the service answers again", id)
		}
	}
	if r := s.jobs.Report(); r.Paused {
		t.Errorf("still paused: %+v", r)
	}
}

func TestUnreadableVideosWaitUntilAsked(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2003-01-01_damaged")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
	os.WriteFile(filepath.Join(dir, library.MetaFile),
		[]byte(`{"title":"Damaged","date":"2003-01-01","video":"video.mp4","duration":10,"videoCodec":"h264","probed":99}`), 0o644)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	lib := openLibrary(t, root)
	var clip fakeCLIP
	s := open(t, lib, clip.serve(t), t.TempDir())

	indexAll(s)
	if st := s.jobs.Status("2003-01-01_damaged"); st == nil || st.State != "failed" {
		t.Fatalf("indexing a damaged file: %+v", st)
	}
	s.jobs.Forget("2003-01-01_damaged")
	indexAll(s)
	if st := s.jobs.Status("2003-01-01_damaged"); st != nil {
		t.Errorf("a damaged file was tried again by itself: %+v", st)
	}
	if v, _ := lib.Get("2003-01-01_damaged"); s.Indexed(v) || !Indexable(v) {
		t.Error("a damaged file must stay to index when someone asks")
	}
}

func TestDamagedEndIsDropped(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	colourClips(t, root)
	lib := openLibrary(t, root)
	var clip fakeCLIP
	api := clip.serve(t)
	indexAll(open(t, lib, api, dir))

	file := filepath.Join(dir, "test-model.bin")
	whole, _ := os.ReadFile(file)
	// A crash while the second record was written.
	os.WriteFile(file, whole[:len(whole)-20], 0o600)
	s := open(t, lib, api, dir)
	if len(s.videos) != 1 {
		t.Fatalf("videos after a damaged end: %d, want the first", len(s.videos))
	}
	indexAll(s)
	if len(open(t, lib, api, dir).videos) != 2 {
		t.Error("the video whose record was damaged wasn't indexed again, or its record is unreadable")
	}
}

func TestGoneVideosDropOut(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	colourClips(t, root)
	lib := openLibrary(t, root)
	var clip fakeCLIP
	api := clip.serve(t)
	s := open(t, lib, api, dir)
	indexAll(s)
	if _, err := s.index("2001-01-01_red-kite"); err != nil { // its first record is now unused
		t.Fatal(err)
	}
	file := filepath.Join(dir, "test-model.bin")
	before, _ := os.Stat(file)

	os.RemoveAll(filepath.Join(root, "2002-01-01_two-shots"))
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	s.tidy()
	if s.videos["2002-01-01_two-shots"] != nil {
		t.Error("a video gone from the library is still searched")
	}
	after, _ := os.Stat(file)
	if after.Size() >= before.Size()/2 {
		t.Errorf("the file wasn't written afresh: %d bytes, %d before", after.Size(), before.Size())
	}
	if again := open(t, lib, api, dir); len(again.videos) != 1 || again.videos["2001-01-01_red-kite"] == nil {
		t.Errorf("after writing afresh: %v", slices.Collect(maps.Keys(again.videos)))
	}
}

func TestEachModelHasItsFile(t *testing.T) {
	if got := fileName("org/XLM-Roberta-Large-ViT-H-14__frozen laion5b"); got != "org_XLM-Roberta-Large-ViT-H-14__frozen_laion5b.bin" {
		t.Errorf("file name: %s", got)
	}
	dir := t.TempDir()
	lib := openLibrary(t, t.TempDir())
	st := store{file: filepath.Join(dir, fileName("a/b")), model: "a/b"}
	v := &video{id: "x"}
	v.add(0, fingerprintOf(make([]float32, 64)))
	if err := st.add(v); err != nil {
		t.Fatal(err)
	}
	// Another model whose name makes the same file name.
	if s := New(lib, ai.Endpoint{URL: "http://127.0.0.1:1", Model: "a_b"}, dir); s.Enabled() || !strings.Contains(s.Unavailable(), "it holds fingerprints of a/b") {
		t.Errorf("fingerprints of another model were loaded: %q", s.Unavailable())
	}
}

// The fingerprints can always be taken again: a file that can't be read,
// or written afresh, turns search by pictures off and says why, rather
// than stopping MiTube.
func TestUnusableFileTurnsSearchOff(t *testing.T) {
	lib := openLibrary(t, t.TempDir())
	api := ai.Endpoint{URL: "http://127.0.0.1:1", Model: "test-model"}
	unreadable := t.TempDir()
	os.WriteFile(filepath.Join(unreadable, "test-model.bin"), []byte("not fingerprints"), 0o600)
	s := New(lib, api, unreadable)
	if s.Enabled() || !strings.Contains(s.Unavailable(), "test-model.bin") {
		t.Errorf("an unreadable file: %q", s.Unavailable())
	}
	if got := found(t, s, "red"); got != nil {
		t.Errorf("found with search by pictures off: %v", got)
	}

	if os.Getuid() == 0 {
		t.Skip("root writes in read-only folders")
	}
	damaged := t.TempDir()
	st := store{file: filepath.Join(damaged, "test-model.bin"), model: "test-model"}
	v := &video{id: "x"}
	v.add(0, fingerprintOf(make([]float32, 64)))
	if err := st.add(v); err != nil {
		t.Fatal(err)
	}
	whole, _ := os.ReadFile(st.file)
	os.WriteFile(st.file, whole[:len(whole)-20], 0o600)
	os.Chmod(damaged, 0o500)
	t.Cleanup(func() { os.Chmod(damaged, 0o700) })
	if s := New(lib, api, damaged); s.Enabled() || !strings.Contains(s.Unavailable(), "test-model") {
		t.Errorf("a damaged file that can't be written afresh: %q", s.Unavailable())
	}
}
