package faces

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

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
	lib, err := library.Open(root, library.Options{Data: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	return New(lib, Endpoint{Model: "test"}), lib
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
	firstName, err := s.Name([]Ref{{"2001-01-01_a", 0}}, "maya")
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
	if _, err := s.Not([]Ref{{"2002-01-01_b", 0}}, "Maya"); err != nil {
		t.Fatal(err)
	}
	groups, _ = s.Review()
	if len(groups[0].Faces) != 1 || groups[0].Faces[0].Video != "2003-01-01_c" {
		t.Errorf("after not: %+v", groups)
	}

	// Renaming, then undoing, brings back the earlier name.
	renamed, _ := s.Name([]Ref{{"2001-01-01_a", 0}}, "Leo")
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
	lastName, _ := s.Name([]Ref{{"2003-01-01_c", 0}}, "Maya")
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
	s.Name([]Ref{{"2006-12-24_again", 0}}, "William")
	s.Name([]Ref{{"2005-12-24_eve", 0}}, "William")
	if _, err := s.Name([]Ref{{"2005-12-24_eve", 7}}, "William"); err == nil {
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
	if _, err := s2.Name([]Ref{{"2006-12-24_again", 0}}, "Ben"); err != nil {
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
