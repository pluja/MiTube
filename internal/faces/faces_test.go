package faces

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mitube/internal/ai"
	"mitube/internal/atomicfile"
	"mitube/internal/library"
)

// face makes a vector pointing mostly at axis, nudged so no two are equal.
func face(axis int, nudge float64) vector {
	v := make([]float32, 8)
	v[axis] = 1
	v[(axis+1)%8] = float32(nudge)
	return normalized(v)
}

func newLibrary(t *testing.T, videos map[string][]vector, people map[string][]string) (*Service, *library.Library) {
	return newLibraryWith(t, library.Options{}, videos, people)
}

func newLibraryWith(t *testing.T, opt library.Options, videos map[string][]vector, people map[string][]string) (*Service, *library.Library) {
	root := t.TempDir()
	for name, vs := range videos {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		m, _ := json.Marshal(map[string]any{"title": name, "date": name[:10], "video": "video.mp4", "duration": 60,
			"videoCodec": "h264", "probed": 99, "people": people[name]})
		os.WriteFile(filepath.Join(dir, library.MetaFile), m, 0o644)
		f := File{Version: version, Model: "test"}
		for _, v := range vs {
			f.Faces = append(f.Faces, Face{Seen: 4, Side: 100, Vector: v})
		}
		atomicfile.WriteJSON(filepath.Join(dir, library.FacesFile), f, 0o644)
	}
	opt.Data = t.TempDir()
	lib, err := library.Open(root, opt)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	return New(lib, ai.Endpoint{Model: "test"}, nil), lib
}

func TestNamingFindsThemElsewhere(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(0, 0), face(3, 0)},
		"2002-01-01_b": {face(0, 0.3)},
		"2003-01-01_c": {face(0, 0.4), face(5, 0)},
	}, map[string][]string{"2003-01-01_c": {"Maya"}})

	groups, _ := s.Review()
	if len(groups) != 3 || groups[0].Videos != 3 || groups[0].Guess != "" {
		t.Fatalf("before naming: %+v", groups)
	}
	firstName, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "maya")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := lib.Get("2001-01-01_a"); !slices.Equal(v.People, []string{"Maya"}) {
		t.Errorf("people after naming: %v (the spelling already in use wins)", v.People)
	}
	groups, _ = s.Review()
	if groups[0].Person != "Maya" || len(groups[0].Faces) != 2 {
		t.Fatalf("Maya's other faces should be offered: %+v", groups[0])
	}

	// Not Maya: no longer offered as her, and back among the unnamed.
	if _, err := s.Not([]Ref{{"2002-01-01_b", 0, ""}}, "Maya"); err != nil {
		t.Fatal(err)
	}
	groups, _ = s.Review()
	if len(groups[0].Faces) != 1 || groups[0].Faces[0].Video != "2003-01-01_c" {
		t.Errorf("after not: %+v", groups)
	}

	// Renaming, then undoing, brings back the earlier name.
	renamed, _ := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Leo")
	if v, _ := lib.Get("2001-01-01_a"); !slices.Equal(v.People, []string{"Leo"}) {
		t.Errorf("people after renaming: %v", v.People)
	}
	if err := s.Restore(renamed); err != nil {
		t.Fatal(err)
	}
	if v, _ := lib.Get("2001-01-01_a"); !slices.Equal(v.People, []string{"Maya"}) {
		t.Errorf("people after undoing the rename: %v", v.People)
	}

	// Undo takes the name off the video, but only because MiTube added it.
	lastName, _ := s.Name([]Ref{{"2003-01-01_c", 0, ""}}, "Maya")
	s.Restore(append(firstName, lastName...))
	if v, _ := lib.Get("2001-01-01_a"); len(v.People) != 0 {
		t.Errorf("undo should remove the name MiTube added: %v", v.People)
	}
	if v, _ := lib.Get("2003-01-01_c"); !slices.Equal(v.People, []string{"Maya"}) {
		t.Errorf("a name typed by hand stays: %v", v.People)
	}
	if o := s.Overview(); o.Faces != 5 || o.Named != 0 || o.Scanned != 3 {
		t.Errorf("overview: %+v", o)
	}
}

func TestNamingIsInTheVideosHistory(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0)}}, nil)
	if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Maya"); err != nil {
		t.Fatal(err)
	}
	h, err := lib.History("2001-01-01_a")
	if err != nil || len(h) != 1 || h[0].Field != "people" || h[0].By.Kind != "mitube" {
		t.Errorf("history after naming a face: %+v, %v", h, err)
	}
}

func TestGuessFromTags(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(2, 0)},
		"2002-01-01_b": {face(2, 0.2)},
		"2003-01-01_c": {face(2, 0.3)},
	}, map[string][]string{"2001-01-01_a": {"Leo"}, "2002-01-01_b": {"Leo", "Ana"}})
	groups, _ := s.Review()
	if len(groups) != 1 || groups[0].Guess != "Leo" {
		t.Errorf("tagged on 2 of 3 videos: %+v", groups)
	}
}

func TestIgnoreHides(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(1, 0)}, "2002-01-01_b": {face(1, 0.1)}}, nil)
	groups, _ := s.Review()
	s.Ignore([]Ref{groups[0].Faces[0].Ref, groups[0].Faces[1].Ref})
	if groups, _ := s.Review(); len(groups) != 0 {
		t.Errorf("ignored faces still offered: %+v", groups)
	}
	b, _ := os.ReadFile(filepath.Join(s.idx.videos["2001-01-01_a"].v.Dir(), library.FacesFile))
	var f File
	json.Unmarshal(b, &f)
	if !f.Faces[0].Ignored {
		t.Error("ignoring isn't saved")
	}
}

// Siblings alike enough to pass for one person stay apart within a video.
func TestOnePersonPerVideo(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2005-12-24_eve":   {face(4, 0), face(4, 0.5)},
		"2006-12-24_again": {face(4, 0.1)},
	}, nil)
	groups, _ := s.Review()
	if len(groups) != 2 || groups[0].Videos != 2 || groups[1].Videos != 1 {
		t.Fatalf("groups: %+v", groups)
	}
	s.Name([]Ref{{"2006-12-24_again", 0, ""}}, "William")
	s.Name([]Ref{{"2005-12-24_eve", 0, ""}}, "William")
	if _, err := s.Name([]Ref{{"2005-12-24_eve", 7, ""}}, "William"); err == nil {
		t.Error("a face that isn't there should be an error")
	}
	groups, _ = s.Review()
	if len(groups) != 1 || groups[0].Person != "" {
		t.Errorf("the other face in the video isn't William: %+v", groups)
	}

	// Two faces like Ben in one video: one is offered, the other after.
	s2, _ := newLibrary(t, map[string][]vector{
		"2005-12-24_eve":   {face(6, 0.1), face(6, 0.4)},
		"2006-12-24_again": {face(6, 0)},
	}, nil)
	if _, err := s2.Name([]Ref{{"2006-12-24_again", 0, ""}}, "Ben"); err != nil {
		t.Fatal(err)
	}
	if groups, _ := s2.Review(); len(groups) != 1 || len(groups[0].Faces) != 1 || groups[0].Faces[0].N != 0 {
		t.Errorf("one face per video, the likeliest: %+v", groups)
	}
}

func TestVectorRoundTrip(t *testing.T) {
	v := vector{0.5, -0.25, float32(math.Pi)}
	b, _ := json.Marshal(v)
	var back vector
	if err := json.Unmarshal(b, &back); err != nil || !slices.Equal(v, back) {
		t.Errorf("%s → %v (%v)", b, back, err)
	}
}

func TestFailedDecisionChangesNothing(t *testing.T) {
	var many []string
	for i := range library.MaxListed {
		many = append(many, fmt.Sprint("Person ", i))
	}
	s, lib := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0)}, "2002-01-01_b": {face(0, 0.1)}},
		map[string][]string{"2001-01-01_a": many})
	if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Zoe"); err == nil {
		t.Fatal("a 31st person was accepted")
	}
	b, _ := os.ReadFile(filepath.Join(s.idx.videos["2001-01-01_a"].v.Dir(), library.FacesFile))
	var f File
	json.Unmarshal(b, &f)
	if f.Faces[0].Person != "" {
		t.Error("faces.json says Zoe, but the video's people don't")
	}
	if v, _ := lib.Get("2001-01-01_a"); len(v.People) != library.MaxListed {
		t.Errorf("people: %v", v.People)
	}
	if groups, _ := s.Review(); len(groups) != 1 || groups[0].Person != "" || groups[0].Videos != 2 {
		t.Errorf("the face should still be open, with the one like it: %+v", groups)
	}
}

// Unnaming one face frees the other faces of its video to be that person.
func TestUnnamingFreesTheOthersInTheVideo(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(0, 0)},
		"2002-01-01_b": {face(0, 0.1), face(0, 0.2)},
	}, nil)
	s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Maya")
	s.Name([]Ref{{"2002-01-01_b", 0, ""}}, "Maya")
	if _, err := s.Not([]Ref{{"2002-01-01_b", 0, ""}}, "Maya"); err != nil {
		t.Fatal(err)
	}
	groups, _ := s.Review()
	if len(groups) == 0 || groups[0].Person != "Maya" || len(groups[0].Faces) != 1 || groups[0].Faces[0].Ref != (Ref{"2002-01-01_b", 1, ""}) {
		t.Errorf("the other face should now look like Maya: %+v", groups)
	}
}

func TestRestoreCleansNames(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0)}}, nil)
	long := State{Ref: Ref{"2001-01-01_a", 0, ""}, Person: strings.Repeat("x", 60)}
	if err := s.Restore([]State{long}); err == nil {
		t.Error("a 60-letter name was restored")
	}
	spaced := State{Ref: Ref{"2001-01-01_a", 0, ""}, Person: "  Maya   Lou "}
	if err := s.Restore([]State{spaced}); err != nil {
		t.Fatal(err)
	}
	if v := s.idx.videos["2001-01-01_a"].entries[0].face.Person; v != "Maya Lou" {
		t.Errorf("restored as %q", v)
	}
}

// ffmpeg failing is a damaged file, not tried again until asked; the service
// failing is not the video's fault.
func TestOnlyDamagedVideosAreSkipped(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "restarting", 503) }))
	defer down.Close()
	s, lib := newLibrary(t, map[string][]vector{"2001-01-01_ok": nil, "2002-01-01_bad": nil}, nil)
	good, _ := lib.Get("2001-01-01_ok")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x240:duration=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", good.VideoFile()).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	s.api = ai.Endpoint{URL: down.URL, Model: "test"}
	s.sync()
	for _, id := range []string{"2001-01-01_ok", "2002-01-01_bad"} {
		os.Remove(filepath.Join(s.idx.videos[id].v.Dir(), library.FacesFile))
		s.idx.videos[id].scanned = false
		if _, err := s.Rescan(id); err == nil {
			t.Fatalf("%s: no error", id)
		}
	}
	if len(s.damaged) != 1 || !s.damaged["2002-01-01_bad"] {
		t.Errorf("damaged: %v", s.damaged)
	}
	if got := s.missing(); !slices.Equal(got, []string{"2001-01-01_ok"}) {
		t.Errorf("missing: %v", got)
	}
	if got := s.Unscanned(); len(got) != 2 {
		t.Errorf("to find faces in when asked: %v", got)
	}
}

// When the service fails, finding faces pauses and says why, rather than
// reading each video waiting only to fail on it; it goes on once the
// service answers again.
func TestServiceFailingPausesScans(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	var failing atomic.Bool
	failing.Store(true)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ping":
			w.Write([]byte("pong"))
		case failing.Load():
			http.Error(w, "out of memory", 500)
		default:
			w.Write([]byte(`{"facial-recognition": []}`))
		}
	}))
	defer fake.Close()
	ids := []string{"2001-01-01_a", "2002-01-01_b"}
	s, lib := newLibrary(t, map[string][]vector{ids[0]: nil, ids[1]: nil}, nil)
	for _, id := range ids {
		v, _ := lib.Get(id)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=320x240:duration=3",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", v.VideoFile()).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
	}
	s.api = ai.Endpoint{URL: fake.URL, Model: "test"}
	s.sync()
	for _, id := range ids {
		os.Remove(filepath.Join(s.idx.videos[id].v.Dir(), library.FacesFile))
		s.idx.videos[id].scanned = false
	}

	if _, err := s.RequestAll(context.Background()); err != nil {
		t.Fatal(err)
	}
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

	failing.Store(false)
	if _, err := s.RequestAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.jobs.Wait()
	if left := s.Unscanned(); len(left) != 0 {
		t.Errorf("not scanned once the service answers again: %v", left)
	}
}

func TestPortraitIsTheClearestConfirmedFace(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(0, 0)},
		"2002-01-01_b": {face(0, 0.1)},
	}, nil)
	if _, found := s.Portraits().Of("Maya"); found {
		t.Fatal("a portrait before anyone is named")
	}
	s.Name([]Ref{{"2002-01-01_b", 0, ""}, {"2001-01-01_a", 0, ""}}, "Maya")
	s.idx.videos["2002-01-01_b"].entries[0].quality++ // clearer
	portrait, found := s.Portraits().Of("MAYA")
	if !found || portrait != (Portrait{"2002-01-01_b", 0, ""}) {
		t.Errorf("portrait: %+v, %v", portrait, found)
	}
}

// Changing the model must not send the whole library back to be scanned, and
// must not lose anyone's decisions; only faces scanned alike are compared.
func TestOlderScansStayInUse(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{
		"2001-01-01_old": {face(0, 0)},
		"2002-01-01_new": {face(0, 0.1)},
	}, nil)
	old, _ := lib.Get("2001-01-01_old")
	older := File{Version: version, Model: "older", Faces: []Face{{Seen: 4, Side: 100, Vector: face(0, 0), Person: "Maya"}}}
	if err := atomicfile.WriteJSON(filepath.Join(old.Dir(), library.FacesFile), older, 0o644); err != nil {
		t.Fatal(err)
	}
	s = New(lib, ai.Endpoint{Model: "test"}, nil)

	if got := s.missing(); len(got) != 0 {
		t.Errorf("videos scanned with another model were queued again: %v", got)
	}
	if o := s.Overview(); o.Scanned != 2 || o.Named != 1 {
		t.Errorf("overview: %+v", o)
	}
	faces, _ := s.VideoFaces("2002-01-01_new")
	if len(faces) != 1 || faces[0].Like != "" {
		t.Errorf("a face was matched with someone another model named: %+v", faces)
	}
}

// The matching is left until the review is opened, so a library of thousands
// of faces is ready at once.
func TestFacesAreMatchedWhenReviewed(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(0, 0)},
		"2002-01-01_b": {face(0, 0.1)},
	}, nil)
	s.sync()
	if len(s.idx.open) != 0 || len(s.idx.pending) != 2 {
		t.Fatalf("matched early: %d open, %d pending", len(s.idx.open), len(s.idx.pending))
	}
	if groups, _ := s.Review(); len(groups) != 1 || groups[0].Videos != 2 {
		t.Errorf("groups: %+v", groups)
	}
	if len(s.idx.pending) != 0 {
		t.Errorf("%d faces still waiting", len(s.idx.pending))
	}
}

func TestAppearancesJoinNearbySightings(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0), face(0, 0.1), face(0, 0.2), face(3, 0)}}, nil)
	s.sync()
	faces := s.idx.videos["2001-01-01_a"].entries
	for i, span := range []Span{{0, 10}, {11, 20}, {40, 50}} {
		faces[i].face.From, faces[i].face.To = span.From, span.To
	}
	s.Name([]Ref{{"2001-01-01_a", 0, ""}, {"2001-01-01_a", 1, ""}, {"2001-01-01_a", 2, ""}}, "Maya")
	s.Name([]Ref{{"2001-01-01_a", 3, ""}}, "Leo")

	cast := s.Appearances("2001-01-01_a")
	if len(cast) != 2 || cast[0].Name != "Maya" || !slices.Equal(cast[0].Spans, []Span{{0, 20}, {40, 50}}) {
		t.Errorf("cast: %+v", cast)
	}
	if s.Appearances("2001-01-01_missing") != nil {
		t.Error("a cast for a video that isn't there")
	}
}

// A decision that leaves a video's people as they were doesn't write its
// meta.json: on a slow disk, each write is felt when naming many faces.
func TestSamePeopleLeaveMetaAlone(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(3, 0)}, "2002-01-01_b": {face(3, 0.1)}},
		map[string][]string{"2001-01-01_a": {"Leo"}})
	s.Review() // reads the faces in
	refs := []Ref{{"2001-01-01_a", 0, ""}, {"2002-01-01_b", 0, ""}}
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, id := range []string{"2001-01-01_a", "2002-01-01_b"} {
		os.Chtimes(filepath.Join(s.idx.videos[id].v.Dir(), library.MetaFile), old, old)
	}
	if _, err := s.Name(refs, "Leo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Not(refs[1:], "Leo"); err != nil {
		t.Fatal(err)
	}
	for id, rewritten := range map[string]bool{"2001-01-01_a": false, "2002-01-01_b": true} {
		fi, _ := os.Stat(filepath.Join(s.idx.videos[id].v.Dir(), library.MetaFile))
		if fi.ModTime().After(old) != rewritten {
			t.Errorf("%s: meta.json rewritten %v, want %v", id, fi.ModTime().After(old), rewritten)
		}
	}
	if v := s.idx.videos["2002-01-01_b"].v; len(v.People) != 0 {
		t.Errorf("unnamed face left %v on the video", v.People)
	}
}

// When faces.json can't be saved, the decision is undone everywhere: the
// faces in memory and the names it put on meta.json, so nothing disagrees
// after a restart.
func TestUnsavedFacesLeaveNoNames(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(4, 0)}, "2002-01-01_b": {face(4, 0.1)}}, nil)
	s.Review()
	blocked := filepath.Join(s.idx.videos["2002-01-01_b"].v.Dir(), library.FacesFile)
	os.Remove(blocked)
	os.Mkdir(blocked, 0o755) // a file can't be renamed over a folder
	if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}, {"2002-01-01_b", 0, ""}}, "Leo"); err == nil {
		t.Fatal("no error")
	}
	for _, id := range []string{"2001-01-01_a", "2002-01-01_b"} {
		iv := s.idx.videos[id]
		var m library.Meta
		b, _ := os.ReadFile(filepath.Join(iv.v.Dir(), library.MetaFile))
		json.Unmarshal(b, &m)
		var f File
		b, _ = os.ReadFile(filepath.Join(iv.v.Dir(), library.FacesFile))
		json.Unmarshal(b, &f)
		saved := len(f.Faces) > 0 && f.Faces[0].Person == "Leo"
		inMemory := iv.entries[0].face.Person == "Leo"
		if inMemory != saved || slices.Contains(m.People, "Leo") != saved || slices.Contains(iv.v.People, "Leo") != saved {
			t.Errorf("%s: faces.json says named %v, memory %v, meta.json people %v, index people %v", id, saved, inMemory, m.People, iv.v.People)
		}
	}
}

// Faces in videos filmed before someone was born aren't suggested as them,
// but kept apart in their group, for when a birthday or a date is wrong.
func TestNoSuggestionsFromBeforeABirthday(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2010-05-05_a": {face(6, 0)},
		"2012-05-05_b": {face(6, 0.2)},
		"2005-05-05_c": {face(6, 0.3)},
	}, nil)
	born := map[string]string{}
	s.birthdays = func() map[string]string { return born }
	s.Review()
	if _, err := s.Name([]Ref{{"2010-05-05_a", 0, ""}}, "Leo"); err != nil {
		t.Fatal(err)
	}
	videos := func(fs []Shown) string {
		var ids []string
		for _, f := range fs {
			ids = append(ids, f.Video)
		}
		slices.Sort(ids)
		return fmt.Sprint(ids)
	}
	leo := func() (suggested, early string) {
		groups, _ := s.Review()
		for _, g := range groups {
			if g.Person == "Leo" {
				return videos(g.Faces), videos(g.Early)
			}
		}
		return "no group", ""
	}
	for _, step := range []struct {
		birthday, suggested, early string
	}{
		{"", "[2005-05-05_c 2012-05-05_b]", "[]"},
		{"2008-03-01", "[2012-05-05_b]", "[2005-05-05_c]"},
		{"", "[2005-05-05_c 2012-05-05_b]", "[]"}, // taken off again
	} {
		born["Leo"] = step.birthday
		if suggested, early := leo(); suggested != step.suggested || early != step.early {
			t.Errorf("birthday %q: suggested %s, kept apart %s; want %s and %s", step.birthday, suggested, early, step.suggested, step.early)
		}
	}
	born["Leo"] = "2008-03-01"
	if _, err := s.Name([]Ref{{"2005-05-05_c", 0, ""}}, "Leo"); err != nil { // by hand, a birthday doesn't stop it
		t.Fatal(err)
	}
}

// A vague date counts by its last day; a guessed one (the file's age) not at all.
func TestBornAfterVagueDates(t *testing.T) {
	x := newIndex()
	x.born = map[string]string{"leo": "2008-06-01"}
	for date, want := range map[string]bool{"2008-05-31": true, "2008": false, "2007": true, "2005/2009": false, "2008-05": true, "": false} {
		if got := x.unborn(&indexed{v: library.Video{Meta: library.Meta{Date: date}}}, "Leo"); got != want {
			t.Errorf("filmed %q, born 2008-06-01: before %v, want %v", date, got, want)
		}
	}
	if x.unborn(&indexed{v: library.Video{Meta: library.Meta{Date: "2001-01-01", DateGuessed: true}}}, "Leo") {
		t.Error("a guessed date ruled someone out")
	}
}

// Videos scanned before faces.json said when each face is on screen are
// told apart, to scan them again.
func TestScansWithoutSpans(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{
		"2001-01-01_old": {face(0, 0)},
		"2002-01-01_new": {face(1, 0)},
		"2003-01-01_not": nil,
	}, nil)
	old, _ := lib.Get("2001-01-01_old")
	older := File{Version: 2, Model: "test", Faces: []Face{{From: 0, To: 8, Seen: 4, Side: 100, Vector: face(0, 0)}}}
	if err := atomicfile.WriteJSON(filepath.Join(old.Dir(), library.FacesFile), older, 0o644); err != nil {
		t.Fatal(err)
	}
	unscanned, _ := lib.Get("2003-01-01_not")
	if err := os.Remove(filepath.Join(unscanned.Dir(), library.FacesFile)); err != nil {
		t.Fatal(err)
	}
	s = New(lib, ai.Endpoint{Model: "test"}, nil)

	scanned := s.Scanned()
	slices.Sort(scanned)
	if !slices.Equal(scanned, []string{"2001-01-01_old", "2002-01-01_new"}) {
		t.Errorf("scanned: %v", scanned)
	}
	if got := s.ScannedWithoutSpans(); !slices.Equal(got, []string{"2001-01-01_old"}) {
		t.Errorf("scanned without spans: %v", got)
	}
	if got := s.Unscanned(); !slices.Equal(got, []string{"2003-01-01_not"}) {
		t.Errorf("unscanned: %v", got)
	}
}
