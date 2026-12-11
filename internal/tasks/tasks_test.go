package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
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
	"mitube/internal/atomicfile"
	"mitube/internal/faces"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/picsearch"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
)

var alex = Admin{ID: "u_1", Name: "Alex"}

// fakeVideos are folders whose video no ffmpeg can read: each item done
// on them fails.
func fakeVideos(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
		os.WriteFile(filepath.Join(dir, library.MetaFile),
			[]byte(`{"title":"`+name+`","date":"`+name[:10]+`","video":"video.mp4","duration":10,"probed":99}`), 0o644)
	}
}

func openLibrary(t *testing.T, root string) *library.Library {
	t.Helper()
	lib, err := library.Open(root, library.Options{Transcode: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	return lib
}

// services use the AI services given; an empty endpoint is none.
func services(t *testing.T, lib *library.Library, transcription, recognition ai.Endpoint) Services {
	return Services{Library: lib, Rescan: lib.Scan, OnChange: func() {},
		Subtitles: subtitles.New(lib, transcription, nil), Suggest: suggest.New(lib, ai.Endpoint{}, "en", nil, nil, waitingIn(t)),
		Faces: faces.New(lib, recognition, nil), Pictures: picsearch.Off(lib)}
}

func waitingIn(t *testing.T) *suggest.Waiting {
	t.Helper()
	w, err := suggest.OpenWaiting(filepath.Join(t.TempDir(), "suggestions.json"))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func start(t *testing.T, lib *library.Library, file string) *Manager {
	t.Helper()
	return startWith(t, file, services(t, lib, ai.Endpoint{}, ai.Endpoint{}))
}

func startWith(t *testing.T, file string, svc Services) *Manager {
	t.Helper()
	m, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	m.Start(svc)
	return m
}

// film makes a video folder with a clip made from ffmpeg's arguments, and
// meta.json as given; the library reads the rest from the clip.
func film(t *testing.T, root, name string, meta map[string]any, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := filepath.Join(root, name)
	os.MkdirAll(dir, 0o755)
	args = append(append([]string{"-v", "error"}, args...), "-pix_fmt", "yuv420p", filepath.Join(dir, "video.mp4"))
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	meta["video"] = "video.mp4"
	writeJSON(t, filepath.Join(dir, library.MetaFile), meta)
	return dir
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	if err := atomicfile.WriteJSON(path, v, 0o644); err != nil {
		t.Fatal(err)
	}
}

func finished(t *testing.T, m *Manager, id string) RunView {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, r := range m.Overview().History {
			if r.ID == id {
				return r
			}
		}
	}
	t.Fatalf("run %s never finished: %+v", id, m.Live().Runs)
	return RunView{}
}

func TestRunCountsItsItems(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	fakeVideos(t, root, "2002-01-01_broken")
	real := filepath.Join(root, "2001-01-01_beach-day")
	os.MkdirAll(real, 0o755)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", filepath.Join(real, "video.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	lib := openLibrary(t, root)
	m := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	defer m.Close()

	remake := false
	req := Request{Kind: "library.storyboards", Scope: Scope{Type: "all"}, OnlyMissing: &remake}
	if e, err := m.Estimate(req); err != nil || e.Videos != 2 {
		t.Fatalf("estimate: %+v %v", e, err)
	}
	run, err := m.Begin(req, alex)
	if err != nil {
		t.Fatal(err)
	}
	if run.Title != "Make seek previews · All videos · remaking existing ones" || run.By != alex || run.Total != 2 {
		t.Errorf("new run: %+v", run)
	}
	got := finished(t, m, run.ID)
	if got.State != done || got.Done != 1 || got.FailedCount != 1 || got.Left != 0 ||
		got.Failed[0].ID != "2002-01-01_broken" || got.Failed[0].Title != "2002-01-01_broken" {
		t.Errorf("finished run: %+v", got)
	}

	if _, err := m.Retry(run.ID); err != nil {
		t.Fatal(err)
	}
	if got := finished(t, m, run.ID); got.Done != 1 || got.FailedCount != 1 || len(m.Live().Runs) != 0 {
		t.Errorf("retried run: %+v", got)
	}
	if _, err := m.Retry(run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Cancel(run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Retry(run.ID); err == nil {
		t.Error("a cancelled run was retried")
	}
}

// The check reads the fingerprinted files again and fails those that
// changed, changing nothing.
func TestFingerprintThenCheckForDamage(t *testing.T) {
	root := t.TempDir()
	ids := []string{"2001-01-01_beach-day", "2002-01-01_garden", "2003-01-01_zoo"}
	fakeVideos(t, root, ids...)
	lib := openLibrary(t, root)
	m := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	defer m.Close()
	all := Scope{Type: "all"}
	check := Request{Kind: "library.check", Scope: all}
	if e, err := m.Estimate(check); err != nil || e.Videos != 0 || e.Skipped != 3 {
		t.Errorf("checking before any fingerprint: %+v %v", e, err)
	}

	fingerprint := Request{Kind: "library.fingerprint", Scope: all}
	run, err := m.Begin(fingerprint, alex)
	if err != nil {
		t.Fatal(err)
	}
	if got := finished(t, m, run.ID); got.Done != 3 || got.FailedCount != 0 {
		t.Fatalf("fingerprinting: %+v", got)
	}
	if e, _ := m.Estimate(fingerprint); e.Videos != 0 {
		t.Errorf("left to fingerprint: %d", e.Videos)
	}

	metaOf := func(id string) string {
		b, _ := os.ReadFile(filepath.Join(root, id, library.MetaFile))
		return string(b)
	}
	before := map[string]string{}
	for _, id := range ids {
		before[id] = metaOf(id)
	}
	os.WriteFile(filepath.Join(root, ids[0], "video.mp4"), []byte("not really a videO"), 0o644)
	os.Remove(filepath.Join(root, ids[1], "video.mp4"))

	if run, err = m.Begin(check, alex); err != nil {
		t.Fatal(err)
	}
	got := finished(t, m, run.ID)
	if got.Title != "Check files for damage · All videos" || got.Done != 1 || got.FailedCount != 2 {
		t.Fatalf("check: %+v", got)
	}
	failed := map[string]string{}
	for _, f := range got.Failed {
		failed[f.ID] = f.Error
	}
	if msg := failed[ids[0]]; !strings.HasPrefix(msg, "This file changed since it was fingerprinted on ") ||
		!strings.HasSuffix(msg, "accept the new file if you replaced it on purpose.") {
		t.Errorf("changed file: %q", msg)
	}
	if msg := failed[ids[1]]; msg != "This file is missing. Restore it from a backup, or plug in the disk it's on." {
		t.Errorf("missing file: %q", msg)
	}
	for _, id := range ids {
		if metaOf(id) != before[id] {
			t.Errorf("the check changed %s's meta.json", id)
		}
	}
}

// readyVideos are folders with all MiTube makes by itself already there,
// so reading the library queues no work for them.
func readyVideos(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		for _, file := range []string{"video.mp4", library.ThumbFile, library.StoryboardFile} {
			os.WriteFile(filepath.Join(dir, file), []byte(name+" "+file), 0o644)
		}
		writeJSON(t, filepath.Join(dir, library.MetaFile), map[string]any{"title": name, "date": name[:10],
			"video": "video.mp4", "duration": 10, "videoCodec": "h264", "probed": 99})
	}
}

// Every item of a run is put in line, however quickly the first ones are
// done and its progress saved meanwhile.
func TestEveryItemIsQueued(t *testing.T) {
	root := t.TempDir()
	var ids []string
	for i := range 300 {
		ids = append(ids, fmt.Sprintf("2001-01-01_clip-%03d", i))
	}
	readyVideos(t, root, ids...)
	lib := openLibrary(t, root)
	m, err := Open(filepath.Join(t.TempDir(), "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.saveDelay = 0
	m.Start(services(t, lib, ai.Endpoint{}, ai.Endpoint{}))
	defer m.Close()
	run, err := m.Begin(Request{Kind: "library.fingerprint", Scope: Scope{Type: "all"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	if got := finished(t, m, run.ID); got.Done != len(ids) || got.FailedCount != 0 {
		t.Errorf("run: %d done, %d failed: %+v", got.Done, got.FailedCount, got.Failed)
	}
}

// Its items wait while the scheduler is paused; a new one, after a
// restart, does them.
func TestRunGoesOnAfterARestart(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	fakeVideos(t, root, "2001-01-01_a", "2002-01-01_b", "2003-01-01_c")
	lib := openLibrary(t, root)
	lib.Jobs().Pause()
	m := start(t, lib, file)
	run, err := m.Begin(Request{Kind: "library.thumbnails", Scope: Scope{Type: "all"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	if run.State != queued || run.Left != 3 {
		t.Fatalf("new run: %+v", run)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), `"2003-01-01_c"`) {
		t.Errorf("the run's videos weren't saved:\n%s", b)
	}

	again := start(t, openLibrary(t, root), file)
	defer again.Close()
	if runs := again.Live().Runs; len(runs) != 1 || runs[0].ID != run.ID {
		t.Fatalf("runs after the restart: %+v", runs)
	}
	got := finished(t, again, run.ID)
	if got.State != done || got.Total != 3 || got.FailedCount != 3 || got.By != alex {
		t.Errorf("run after the restart: %+v", got)
	}
}

// After a restart, a run goes on once the library has been read, however
// long that takes: until then it knows none of the run's videos.
func TestRunGoesOnOnceTheLibraryIsRead(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	ids := []string{"2001-01-01_a", "2002-01-01_b", "2003-01-01_c"}
	readyVideos(t, root, ids...)
	lib := openLibrary(t, root)
	m := start(t, lib, file)
	all := Scope{Type: "all"}
	run, err := m.Begin(Request{Kind: "library.fingerprint", Scope: all}, alex)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, m, run.ID)
	os.WriteFile(filepath.Join(root, ids[0], "video.mp4"), []byte("damaged"), 0o644)
	lib.Jobs().Pause()
	if run, err = m.Begin(Request{Kind: "library.check", Scope: all}, alex); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}

	// In main's order: the tasks start, then the library is read.
	lib, err = library.Open(root, library.Options{Transcode: true})
	if err != nil {
		t.Fatal(err)
	}
	again := start(t, lib, file)
	defer again.Close()
	lib.Wait() // the reading can take minutes, while the queues are free
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	got := finished(t, again, run.ID)
	if got.Done != 2 || got.FailedCount != 1 || got.Failed[0].ID != ids[0] {
		t.Errorf("check after the restart: %+v", got)
	}
}

// A video removed while a run waits to do it isn't counted as done.
func TestRemovedVideoIsNotDone(t *testing.T) {
	root := t.TempDir()
	ids := []string{"2001-01-01_a", "2002-01-01_b"}
	readyVideos(t, root, ids...)
	lib := openLibrary(t, root)
	lib.Jobs().Pause()
	m := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	defer m.Close()
	run, err := m.Begin(Request{Kind: "library.fingerprint", Scope: Scope{Type: "all"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(filepath.Join(root, ids[0]))
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Jobs().Resume()
	got := finished(t, m, run.ID)
	if got.Done != 1 || got.FailedCount != 1 || got.Failed[0].ID != ids[0] ||
		got.Failed[0].Error != "This video is no longer in the library." {
		t.Errorf("run: %+v", got)
	}
}

// Runs of a task no longer available, as after a restart with copies
// turned off, stop, saying why, and aren't retried.
func TestUnavailableRunsStop(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	const id = "2001-01-01_a"
	readyVideos(t, root, id)
	now := time.Now().UTC()
	unfinished := func(run, kind, state string) *Run {
		return &Run{RunInfo: RunInfo{ID: run, Kind: kind, State: state, Total: 1, Started: now}, LeftIDs: []string{id}}
	}
	failed := func(run, kind string) *Run {
		return &Run{RunInfo: RunInfo{ID: run, Kind: kind, State: done, Total: 1, Started: now, Finished: now},
			Failed: []Failure{{ID: id, Error: "ffmpeg: no video"}}}
	}
	writeJSON(t, file, stored{Settings: defaults,
		Runs:    []*Run{unfinished("run_small", "library.small", running), unfinished("run_paused", "library.web", paused)},
		History: []*Run{failed("run_web", "library.web"), failed("run_gone", "library.gone")}})
	lib, err := library.Open(root, library.Options{Transcode: false})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	m := start(t, lib, file)
	defer m.Close()

	const off = "Making copies is turned off (MITUBE_TRANSCODE=off)."
	if runs := m.Live().Runs; len(runs) != 0 {
		t.Errorf("unfinished: %+v", runs)
	}
	stopped := map[string]RunView{}
	for _, r := range m.Overview().History {
		stopped[r.ID] = r
	}
	for _, run := range []string{"run_small", "run_paused"} {
		if got := stopped[run]; got.State != cancelled || got.Error != off {
			t.Errorf("%s: %+v", run, got)
		}
	}
	for run, why := range map[string]string{"run_web": off, "run_gone": "MiTube no longer knows this task."} {
		if _, err := m.Retry(run); err == nil || err.Error() != why {
			t.Errorf("retrying %s: %v", run, err)
		}
	}
}

// A failure tried again from its queue, once its run has finished, counts
// for the run as it ends.
func TestQueueRetryCountsForAFinishedRun(t *testing.T) {
	root := t.TempDir()
	ids := []string{"2001-01-01_a", "2002-01-01_b"}
	readyVideos(t, root, ids...)
	lib := openLibrary(t, root)
	m := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	defer m.Close()
	video := filepath.Join(root, ids[0], "video.mp4")
	os.Rename(video, video+".away")
	run, err := m.Begin(Request{Kind: "library.fingerprint", Scope: Scope{Type: "all"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	if got := finished(t, m, run.ID); got.Done != 1 || got.FailedCount != 1 {
		t.Fatalf("run: %+v", got)
	}

	os.Rename(video+".away", video)
	if err := m.RetryQueue(library.ChecksumQueue); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if got := finished(t, m, run.ID); got.Done != 2 || got.FailedCount != 0 {
		t.Errorf("after the queue's retry: %+v", got)
	}
}

func TestPausedRunStaysPaused(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	fakeVideos(t, root, "2001-01-01_a", "2002-01-01_b")
	lib := openLibrary(t, root)
	lib.Jobs().Pause()
	m := start(t, lib, file)
	run, err := m.Begin(Request{Kind: "library.thumbnails", Scope: Scope{Type: "year", Value: "2002"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	if paused, err := m.Pause(run.ID); err != nil || paused.State != "paused" {
		t.Fatalf("pause: %+v %v", paused, err)
	}
	if n := lib.Jobs().Queue(library.ProbeQueue).Pending(); n != 0 {
		t.Errorf("%d still waiting", n)
	}
	m.Close()

	lib = openLibrary(t, root)
	again := start(t, lib, file)
	defer again.Close()
	probes := lib.Jobs().Queue(library.ProbeQueue)
	if runs := again.Live().Runs; len(runs) != 1 || runs[0].State != paused || probes.Pending() != 0 {
		t.Fatalf("after the restart: %+v, %d waiting", runs, probes.Pending())
	}
	if _, err := again.Resume(run.ID); err != nil {
		t.Fatal(err)
	}
	if got := finished(t, again, run.ID); got.Total != 1 || got.FailedCount != 1 {
		t.Errorf("resumed run: %+v", got)
	}
}

// immich fakes Immich's machine-learning service, finding no one.
func immich(t *testing.T) ai.Endpoint {
	t.Helper()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.Write([]byte("pong"))
			return
		}
		w.Write([]byte(`{"facial-recognition":[]}`))
	}))
	t.Cleanup(fake.Close)
	return ai.Endpoint{URL: fake.URL, Model: "test"}
}

// scannedFaces leaves faces.json as a scan with that layout would, Ana
// named on its one face, and faces.jpg.
func scannedFaces(t *testing.T, dir string, layout int) {
	t.Helper()
	signature := make([]float32, 64)
	signature[0] = 1
	writeJSON(t, filepath.Join(dir, library.FacesFile), faces.File{Version: layout, Model: "test", Added: []string{"Ana"},
		Faces: []faces.Face{{From: 0, To: 1, Seen: 2, Side: 100, Vector: signature, Person: "Ana"}}})
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewGray(image.Rect(0, 0, 160, 160)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, library.FacesImage), picture.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Scanning faces again is for videos scanned before, by default those from
// before on-screen times. A named face not found again is noted.
func TestRescanningFaces(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	party := film(t, root, "2001-01-01_party", map[string]any{"title": "Garden party", "date": "2001-01-01", "people": []string{"Ana"}},
		"-f", "lavfi", "-i", "testsrc2=size=320x240:duration=2", "-c:v", "libx264")
	scannedFaces(t, party, 2)
	for name, layout := range map[string]int{"2001-06-01_newer": 3, "2002-01-01_older": 2} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
		writeJSON(t, filepath.Join(dir, library.MetaFile), map[string]any{"title": name, "date": name[:10], "video": "video.mp4",
			"duration": 10, "videoCodec": "h264", "probed": 99, "people": []string{"Ana"}})
		scannedFaces(t, dir, layout)
	}
	fakeVideos(t, root, "2003-01-01_unscanned")
	lib := openLibrary(t, root)
	m := startWith(t, file, services(t, lib, ai.Endpoint{}, immich(t)))

	again := false
	for _, c := range []struct {
		req  Request
		want int
	}{
		{Request{Kind: "faces.rescan", Scope: Scope{Type: "all"}}, 2},
		{Request{Kind: "faces.rescan", Scope: Scope{Type: "all"}, OnlyMissing: &again}, 3},
		{Request{Kind: "faces.rescan", Scope: Scope{Type: "year", Value: "2002"}}, 1},
		{Request{Kind: "faces.rescan", Scope: Scope{Type: "person", Value: "Ana"}, OnlyMissing: &again}, 3},
	} {
		if e, err := m.Estimate(c.req); err != nil || e.Videos != c.want || e.SendsTo == "" {
			t.Errorf("%+v: %+v %v, want %d videos", c.req, e, err, c.want)
		}
	}

	lib.Jobs().Pause()
	scans := lib.Jobs().Queue(faces.QueueName)
	waiting, err := m.Begin(Request{Kind: "faces.rescan", Scope: Scope{Type: "all"}, OnlyMissing: &again}, alex)
	if err != nil || waiting.Total != 3 || scans.Pending() != 3 {
		t.Fatalf("run: %+v %v, %d waiting to be scanned", waiting, err, scans.Pending())
	}
	if _, err := m.Cancel(waiting.ID); err != nil || scans.Pending() != 0 {
		t.Errorf("cancelled: %v, %d still waiting", err, scans.Pending())
	}
	lib.Jobs().Resume()

	run, err := m.Begin(Request{Kind: "faces.rescan", Scope: Scope{Type: "year", Value: "2001"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	if run.Title != "Scan faces again · 2001 · Only older scans, without on-screen times" || run.Total != 1 {
		t.Errorf("new run: %+v", run)
	}
	note := Note{ID: "2001-01-01_party", Title: "Garden party", Note: "Kept Ana's face from the old scan: no new face matched it."}
	got := finished(t, m, run.ID)
	if got.State != done || got.Done != 1 || got.By != alex || got.NoteCount != 1 || got.Notes[0] != note {
		t.Errorf("finished run: %+v", got)
	}
	var f faces.File
	if b, err := os.ReadFile(filepath.Join(party, library.FacesFile)); err != nil || json.Unmarshal(b, &f) != nil ||
		f.Version != 3 || f.Scan == "" || len(f.Faces) != 1 || f.Faces[0].Person != "Ana" {
		t.Errorf("faces.json after the scan: %+v %v", f, err)
	}

	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := start(t, lib, file)
	defer reopened.Close()
	if history := reopened.Overview().History; len(history) != 2 || history[0].ID != run.ID || len(history[0].Notes) != 1 || history[0].Notes[0] != note {
		t.Errorf("history after a restart: %+v", history)
	}
}

func TestKeptFacesNote(t *testing.T) {
	kept := func(names ...string) faces.Rescanned {
		r := faces.Rescanned{Faces: 2}
		for _, name := range names {
			r.Missed = append(r.Missed, faces.NamedFace{Name: name})
		}
		return r
	}
	for _, c := range []struct {
		result any
		want   string
	}{
		{kept(), ""},
		{kept("Ana", "Dan", "ana", "Eve"), "Kept the faces of Ana, Dan and Eve from the old scan: no new face matched them."},
		{kept("Ana", "Ana"), "Kept the faces of Ana from the old scan: no new face matched them."},
	} {
		if got := keptFacesNote(c.result); got != c.want {
			t.Errorf("%+v: %q, want %q", c.result, got, c.want)
		}
	}
}

// whisper fakes a speech-to-text service: it answers with answer, or fails
// while that's empty, and keeps the language each request asked for.
type whisper struct {
	mu        sync.Mutex
	answer    string
	languages []string
}

func fakeWhisper(t *testing.T) (*whisper, ai.Endpoint) {
	t.Helper()
	f := &whisper{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseMultipartForm(10 << 20)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.languages = append(f.languages, r.FormValue("language"))
		if f.answer == "" {
			http.Error(w, "down for maintenance", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(f.answer))
	}))
	t.Cleanup(fake.Close)
	return f, ai.Endpoint{URL: fake.URL + "/v1", Key: "sk-test", Model: "whisper"}
}

func (f *whisper) answerWith(answer string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer = answer
}

func (f *whisper) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.languages)
}

// withSound is a video folder whose clip has sound, as meta.json says, and
// subtitles in video.en.vtt if there is one; no ffmpeg can read the clip.
func withSound(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
	writeJSON(t, filepath.Join(dir, library.MetaFile), map[string]any{"title": name, "date": name[:10], "video": "video.mp4",
		"duration": 10, "videoCodec": "h264", "audioCodec": "aac", "probed": 99, "subtitles": "video.en.vtt"})
	return dir
}

func subtitled(t *testing.T, dir, vtt string, written time.Time) {
	t.Helper()
	file := filepath.Join(dir, "video.en.vtt")
	if err := os.WriteFile(file, []byte("WEBVTT\n"+vtt), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, written, written); err != nil {
		t.Fatal(err)
	}
}

// Redoing subtitles is for videos that have some, by default those that say
// something and were made before subtitles got cleaner. The old ones stay
// until new ones are made; when nothing clear is left, the run says so.
func TestRedoingSubtitles(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	before := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC)
	const id = "2001-01-01_toast"
	toast := film(t, root, id, map[string]any{"title": "The toast", "date": "2001-01-01", "people": []string{"Ana"}, "subtitles": "video.en.vtt"},
		"-f", "lavfi", "-i", "testsrc2=size=320x240:duration=2", "-f", "lavfi", "-i", "sine=duration=2",
		"-c:v", "libx264", "-c:a", "aac", "-shortest")
	subtitled(t, toast, "\n00:00:00.000 --> 00:00:01.000\nThanks for watching\n", before)
	subtitled(t, withSound(t, root, "2001-02-01_newer"), "\n00:00:00.000 --> 00:00:01.000\nHello.\n", time.Now())
	subtitled(t, withSound(t, root, "2001-03-01_quiet"), "\nNOTE No speech found.\n", before)
	withSound(t, root, "2002-01-01_unsubtitled")
	lib := openLibrary(t, root)
	service, endpoint := fakeWhisper(t)
	m := startWith(t, file, services(t, lib, endpoint, ai.Endpoint{}))

	all := Options{Which: "all"}
	for _, c := range []struct {
		req  Request
		want int
	}{
		{Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}}, 1},
		{Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}, Options: all}, 3},
		{Request{Kind: "subtitles.redo", Scope: Scope{Type: "year", Value: "2002"}, Options: all}, 0},
	} {
		if e, err := m.Estimate(c.req); err != nil || e.Videos != c.want {
			t.Errorf("%+v: %+v %v, want %d videos", c.req, e, err, c.want)
		}
	}
	v, _ := lib.Get(id)
	if e, _ := m.Estimate(Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}}); e.AudioSeconds != int(v.Duration) || e.AudioSeconds == 0 || e.SendsTo == "" {
		t.Errorf("estimate of the sound sent: %+v", e)
	}
	for _, c := range []struct {
		options Options
		want    string
	}{{Options{Which: "newest"}, "Pick which subtitles to redo."}, {Options{Language: "xx"}, "Pick one of the languages offered."}} {
		if _, err := m.Begin(Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}, Options: c.options}, alex); err == nil || err.Error() != c.want {
			t.Errorf("%+v: %v, want %q", c.options, err, c.want)
		}
	}
	for _, k := range m.Catalog() {
		if k.ID == "subtitles.redo" && k.Options[0].Choices[0].Title != "Made before 9 Dec 2026, when subtitles got cleaner" {
			t.Errorf("which subtitles: %+v", k.Options[0])
		}
	}

	lib.Jobs().Pause()
	run, err := m.Begin(Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}, Options: Options{Language: "es"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	if run.Title != "Redo subtitles · All videos · made before 9 Dec 2026 · Spanish" || run.Total != 1 || run.By != alex {
		t.Errorf("new run: %+v", run)
	}
	if p := lib.Jobs().Queue(subtitles.QueueName).Priority(id); p != jobs.PriorityBatch {
		t.Errorf("queued at priority %d", p)
	}
	lib.Jobs().Resume()
	if got := finished(t, m, run.ID); got.Done != 0 || got.FailedCount != 1 {
		t.Errorf("with the service down: %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(toast, "video.en.vtt")); !strings.Contains(string(b), "Thanks for watching") {
		t.Errorf("the old subtitles went before new ones were made: %s", b)
	}

	service.answerWith(`{"language":"spanish","segments":[{"start":0,"end":1.5,"text":"¡Salud!","avg_logprob":-0.2}]}`)
	if _, err := m.Retry(run.ID); err != nil {
		t.Fatal(err)
	}
	if got := finished(t, m, run.ID); got.Done != 1 || got.FailedCount != 0 || got.NoteCount != 0 {
		t.Errorf("redone: %+v", got)
	}
	if v, _ := lib.Get(id); v.Subtitles != "video.es.vtt" || v.SubtitleText() != "¡Salud!" {
		t.Errorf("subtitles now: %q, %q", v.Subtitles, v.SubtitleText())
	}
	if _, err := os.Stat(filepath.Join(toast, "video.en.vtt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old subtitles are still there: %v", err)
	}

	// Whisper's usual line over music: there's nothing left of it.
	service.answerWith(`{"language":"spanish","segments":[{"start":0,"end":2,"text":"Thanks for watching!","avg_logprob":-0.3}]}`)
	noise, err := m.Begin(Request{Kind: "subtitles.redo", Scope: Scope{Type: "person", Value: "Ana"}, Options: all}, alex)
	if err != nil {
		t.Fatal(err)
	}
	note := Note{ID: id, Title: "The toast", Note: "Nothing clear was said, so its subtitles are now empty."}
	if got := finished(t, m, noise.ID); got.Done != 1 || got.NoteCount != 1 || got.Notes[0] != note {
		t.Errorf("redone with nothing clear said: %+v", got)
	}
	if v, _ := lib.Get(id); v.Subtitles != "video.es.vtt" || v.Captions {
		t.Errorf("subtitles now: %q, captions %v", v.Subtitles, v.Captions)
	}
	if asked := service.asked(); !slices.Equal(asked, []string{"es", "es", ""}) {
		t.Errorf("languages asked for: %q", asked)
	}

	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := start(t, lib, file)
	defer reopened.Close()
	if history := reopened.Overview().History; len(history) != 2 || history[0].ID != noise.ID || len(history[0].Notes) != 1 || history[0].Notes[0] != note {
		t.Errorf("history after a restart: %+v", history)
	}
}

// Redoing subtitles leaves those someone fixed by hand, and says how many
// it leaves. One fixed after the run took it stays too, and its sound
// isn't sent.
func TestRedoingSubtitlesLeavesThoseFixedByHand(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	before := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC)
	const later = "2001-01-01_later"
	subtitled(t, withSound(t, root, later), "\n00:00:00.000 --> 00:00:01.000\nHapy birthday!\n", before)
	for name, written := range map[string]time.Time{"2001-02-01_fixed": before, "2001-03-01_fixed_newer": time.Now()} {
		dir := withSound(t, root, name)
		writeJSON(t, filepath.Join(dir, library.MetaFile), map[string]any{"title": name, "date": name[:10], "video": "video.mp4",
			"duration": 10, "videoCodec": "h264", "audioCodec": "aac", "probed": 99, "subtitles": "video.en.vtt", "subtitlesEdited": true})
		subtitled(t, dir, "\n00:00:00.000 --> 00:00:01.000\nHappy birthday!\n", written)
	}
	lib := openLibrary(t, root)
	service, endpoint := fakeWhisper(t)
	m := startWith(t, file, services(t, lib, endpoint, ai.Endpoint{}))

	all := Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}, Options: Options{Which: "all"}}
	for _, c := range []struct {
		req           Request
		want, skipped int
	}{
		{Request{Kind: "subtitles.redo", Scope: Scope{Type: "all"}}, 1, 1}, // the newer one isn't among the older ones anyway
		{all, 1, 2},
	} {
		if e, err := m.Estimate(c.req); err != nil || e.Videos != c.want || e.Skipped != c.skipped {
			t.Errorf("%+v: %+v %v, want %d videos and %d skipped", c.req.Options, e, err, c.want, c.skipped)
		}
	}
	for _, k := range m.Catalog() {
		if k.ID == "subtitles.redo" && (k.Skipping != "whose subtitles were fixed by hand" || !strings.Contains(k.Description, "fixed by hand")) {
			t.Errorf("redo subtitles says: %q, %q", k.Description, k.Skipping)
		}
	}

	lib.Jobs().Pause()
	run, err := m.Begin(all, alex)
	if err != nil || run.Total != 1 {
		t.Fatalf("run: %+v %v", run, err)
	}
	v, _ := lib.Get(later)
	transcript, err := v.Transcript()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.FixSubtitles(later, transcript.Version, []library.LineFix{{Line: 0, Text: "Happy birthday!"}}, library.ByPerson("u_1", "Alex")); err != nil {
		t.Fatal(err)
	}
	lib.Jobs().Resume()
	note := Note{ID: later, Title: later, Note: "Its subtitles were fixed by hand meanwhile, so they were left as they are."}
	if got := finished(t, m, run.ID); got.Done != 1 || got.FailedCount != 0 || got.NoteCount != 1 || got.Notes[0] != note {
		t.Errorf("run: %+v", got)
	}
	if v, _ := lib.Get(later); v.Subtitles != "video.edit1.en.vtt" || v.SubtitleText() != "Happy birthday!" {
		t.Errorf("subtitles now: %q, %q", v.Subtitles, v.SubtitleText())
	}
	if asked := service.asked(); len(asked) != 0 {
		t.Errorf("the sound was sent: %q", asked)
	}
	// Leaving them took no time that says how long making subtitles takes.
	m.mu.Lock()
	defer m.mu.Unlock()
	if rate := m.state.Measured[subtitles.QueueName]; rate != nil && rate.Videos > 0 {
		t.Errorf("timed: %+v", *rate)
	}
}

func TestNewFoldersAreNoticed(t *testing.T) {
	root := t.TempDir()
	fakeVideos(t, root, "2001-01-01_a")
	lib := openLibrary(t, root)
	m, err := Open(filepath.Join(t.TempDir(), "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.minute = 20 * time.Millisecond
	m.Start(services(t, lib, ai.Endpoint{}, ai.Endpoint{}))
	defer m.Close()
	time.Sleep(50 * time.Millisecond)

	fakeVideos(t, root, "2002-02-02_garden")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, ok := lib.Get("2002-02-02_garden"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the new folder wasn't found")
		}
	}
	lib.Wait()
}

func TestRequestsAreChecked(t *testing.T) {
	root := t.TempDir()
	fakeVideos(t, root, "2001-01-01_a")
	lib := openLibrary(t, root)
	m := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	defer m.Close()
	for _, c := range []struct {
		req  Request
		want string
	}{
		{Request{Kind: "nonsense"}, "Pick a task."},
		{Request{Kind: "subtitles.make", Scope: Scope{Type: "all"}}, "No transcription service is set up."},
		{Request{Kind: "faces.rescan", Scope: Scope{Type: "all"}}, "No face recognition service is set up."},
		{Request{Kind: "library.web", Scope: Scope{Type: "decade"}}, "Pick which videos to run it on."},
		{Request{Kind: "library.web", Scope: Scope{Type: "year", Value: "96"}}, "Pick a year, like 1996."},
		{Request{Kind: "library.web", Scope: Scope{Type: "person"}}, "Pick a person."},
		{Request{Kind: "library.web", Scope: Scope{Type: "all"}}, "No videos need this."}, // they all play in browsers
	} {
		if _, err := m.Begin(c.req, alex); err == nil || err.Error() != c.want {
			t.Errorf("%+v: %v, want %q", c.req, err, c.want)
		}
	}
	for _, k := range m.Catalog() {
		if k.ID == "subtitles.make" && (k.Available || k.SendsTo != "" || k.Options[0].Choices[0].Value != "") {
			t.Errorf("subtitles without a service: %+v", k)
		}
	}
}

// Suggesting is for made-up titles and missing descriptions, redoing for
// what an AI wrote; either way the suggestions wait for review unless the
// run says to apply them.
func TestTitleKinds(t *testing.T) {
	root := t.TempDir()
	for name, details := range map[string]map[string]any{
		"2001-01-01_made-up":      {"title": "1 January 2001", "autoTitle": true},
		"2001-01-02_undescribed":  {"title": "Sports day"},
		"2001-01-03_written":      {"title": "Sack race", "description": "Ana wins."},
		"2001-01-04_ai-titled":    {"title": "Kites over the dunes", "autoTitle": true, "titleModel": "m", "description": "Ben's kite."},
		"2001-01-05_ai-described": {"title": "Kite day", "description": "Two kites.", "descriptionModel": "m"},
	} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		details["date"], details["video"], details["duration"], details["probed"] = name[:10], "video.mp4", 10, 99
		writeJSON(t, filepath.Join(dir, library.MetaFile), details)
	}
	lib := openLibrary(t, root)
	lib.Jobs().Pause()
	svc := services(t, lib, ai.Endpoint{}, ai.Endpoint{})
	svc.Suggest = suggest.New(lib, ai.Endpoint{URL: "http://127.0.0.1:1/v1", Model: "m"}, "en", nil, nil, waitingIn(t))
	m := startWith(t, filepath.Join(t.TempDir(), "tasks.json"), svc)
	defer m.Close()

	all := Scope{Type: "all"}
	for kind, want := range map[string]int{"titles.untitled": 2, "titles.redo": 2} {
		if e, err := m.Estimate(Request{Kind: kind, Scope: all}); err != nil || e.Videos != want {
			t.Errorf("%s: %+v %v, want %d videos", kind, e, err, want)
		}
	}
	if _, err := m.Begin(Request{Kind: "titles.untitled", Scope: all, Options: Options{Mode: "later"}}, alex); err == nil || err.Error() != "Pick what to do with the suggestions." {
		t.Errorf("a mode that isn't one: %v", err)
	}
	for _, c := range []struct{ mode, wantMode, wantTitle string }{
		{"", "review", "Suggest titles and descriptions · All videos · for review"},
		{"apply", "apply", "Suggest titles and descriptions · All videos · applied directly"},
	} {
		run, err := m.Begin(Request{Kind: "titles.untitled", Scope: all, Options: Options{Mode: c.mode}}, alex)
		if err != nil || run.Options.Mode != c.wantMode || run.Title != c.wantTitle {
			t.Errorf("mode %q: %+v %v", c.mode, run.RunInfo, err)
		}
		m.Cancel(run.ID)
	}
	for _, k := range m.Catalog() {
		if strings.HasPrefix(k.ID, "titles.") && (len(k.Options) != 1 || k.Options[0].Choices[0].Value != "review" || k.Options[0].Choices[1].Value != "apply") {
			t.Errorf("%s offers %+v", k.ID, k.Options)
		}
	}
}

func TestIndexPicturesNeedsAModel(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"2001-01-01_a", "2002-01-01_b"} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
		os.WriteFile(filepath.Join(dir, library.MetaFile), []byte(`{"title":"`+name+`","date":"`+name[:10]+
			`","video":"video.mp4","duration":10,"videoCodec":"h264","probed":99}`), 0o644)
	}
	lib := openLibrary(t, root)
	kindOf := func(m *Manager) Kind {
		for _, k := range m.Catalog() {
			if k.ID == "search.pictures" {
				return k
			}
		}
		t.Fatal("no search.pictures in the catalog")
		return Kind{}
	}
	all := Request{Kind: "search.pictures", Scope: Scope{Type: "all"}}

	off := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	if k := kindOf(off); k.Available || k.SendsTo != "" || !strings.Contains(k.Unavailable, "MITUBE_SEARCH_MODEL") {
		t.Errorf("without a model: %+v", k)
	}
	if _, err := off.Estimate(all); err == nil {
		t.Error("an estimate without a model")
	}
	off.Close()

	pictures := picsearch.New(lib, ai.Endpoint{URL: "http://ml.example:3003", Model: "ViT-B-32__openai"}, t.TempDir())
	m, err := Open(filepath.Join(t.TempDir(), "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.Start(Services{Library: lib, Rescan: lib.Scan, OnChange: func() {},
		Subtitles: subtitles.New(lib, ai.Endpoint{}, nil), Suggest: suggest.New(lib, ai.Endpoint{}, "en", nil, nil, waitingIn(t)),
		Faces: faces.New(lib, ai.Endpoint{}, nil), Pictures: pictures})
	defer m.Close()
	if k := kindOf(m); !k.Available || k.SendsTo != "ml.example:3003" || k.OnlyMissing != missingChoice || len(k.Scopes) != 4 {
		t.Errorf("with a model: %+v", k)
	}
	for _, c := range []struct {
		scope Scope
		want  int
	}{{Scope{Type: "all"}, 2}, {Scope{Type: "year", Value: "2002"}, 1}, {Scope{Type: "source", Value: "USB"}, 0}} {
		if e, err := m.Estimate(Request{Kind: "search.pictures", Scope: c.scope}); err != nil || e.Videos != c.want || e.SendsTo != "ml.example:3003" {
			t.Errorf("%+v: %+v %v, want %d videos", c.scope, e, err, c.want)
		}
	}
}

func TestSettings(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "tasks.json")
	lib := openLibrary(t, root)
	m := start(t, lib, file)
	for _, bad := range []Settings{
		{HeavyJobs: 0, CheckMinutes: 10},
		{HeavyJobs: 1, CheckMinutes: -1},
		{HeavyJobs: 1, QuietHours: &QuietHours{From: "1am", To: "07:00"}},
		{HeavyJobs: 1, QuietHours: &QuietHours{From: "07:00", To: "07:00"}},
	} {
		if _, err := m.SetSettings(bad); err == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	want := Settings{HeavyJobs: 2, QuietHours: &QuietHours{From: "23:00", To: "06:30"}, CheckMinutes: 0}
	if _, err := m.SetSettings(want); err != nil {
		t.Fatal(err)
	}
	m.Close()
	again := start(t, lib, file)
	defer again.Close()
	if got := again.Settings(); got.HeavyJobs != 2 || *got.QuietHours != *want.QuietHours || got.CheckMinutes != 0 {
		t.Errorf("settings after a restart: %+v", got)
	}
}

func TestGuesses(t *testing.T) {
	var r Rate
	if r.perLength(60) != 0 || r.perVideo(3) != 0 {
		t.Error("a guess without any work timed")
	}
	r.add(30, 60)
	r.add(10, 20)
	if got := r.perLength(160); got != 80 {
		t.Errorf("per length: %d", got)
	}
	if got := r.perVideo(3); got != 60 {
		t.Errorf("per video: %d", got)
	}
}

func TestOnlyFinishedRunsAreUndone(t *testing.T) {
	root := t.TempDir()
	fakeVideos(t, root, "2001-01-01_a")
	lib := openLibrary(t, root)
	lib.Jobs().Pause()
	m := start(t, lib, filepath.Join(t.TempDir(), "tasks.json"))
	defer m.Close()
	run, err := m.Begin(Request{Kind: "library.thumbnails", Scope: Scope{Type: "all"}}, alex)
	if err != nil {
		t.Fatal(err)
	}
	by := library.ByPerson(alex.ID, alex.Name)
	if _, err := m.Undo(run.ID, by); err == nil || !strings.Contains(err.Error(), "hasn't finished") {
		t.Errorf("undoing a run still going: %v", err)
	}
	lib.Jobs().Resume()
	finished(t, m, run.ID)
	if undone, err := m.Undo(run.ID, by); err != nil || undone.Restored != 0 || len(undone.Skipped) != 0 {
		t.Errorf("undoing a run that changed no details: %+v, %v", undone, err)
	}
}
