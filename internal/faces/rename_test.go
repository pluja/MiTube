package faces

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"mitube/internal/ai"
	"mitube/internal/atomicfile"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// onDisk is each face's decisions as its faces.json has them, by video.
func onDisk(t *testing.T, s *Service) map[string][]State {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string][]State{}
	for id, iv := range s.idx.videos {
		f, err := readFile(iv.v.Dir())
		if err != nil {
			t.Fatal(err)
		}
		for n, face := range f.Faces {
			out[id] = append(out[id], State{Ref{id, n, f.Scan}, face.Person, face.Not, face.Ignored})
		}
	}
	return out
}

// inIndex is onDisk as the index has it.
func inIndex(s *Service) map[string][]State {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string][]State{}
	for id, iv := range s.idx.videos {
		for _, e := range iv.entries {
			out[id] = append(out[id], e.state())
		}
	}
	return out
}

func sameStates(a, b map[string][]State) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func TestRenamePersonRenamesTheirFaces(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(0, 0), face(3, 0)},
		"2002-01-01_b": {face(0, 0.3)},
		"2003-01-01_c": {face(0, 0.4)},
		"2004-01-01_d": {face(0, 0.2)},
	}, nil)
	if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}, {"2002-01-01_b", 0, ""}}, "Grandama"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Not([]Ref{{"2003-01-01_c", 0, ""}}, "Grandama"); err != nil {
		t.Fatal(err)
	}
	if !s.Mentions("grandama") || s.Mentions("Grandma Rose") {
		t.Fatal("who is mentioned before renaming")
	}

	if failed := s.RenamePerson("Grandama", "Grandma Rose"); len(failed) > 0 {
		t.Fatal(failed)
	}
	if s.Mentions("Grandama") || !s.Mentions("Grandma Rose") {
		t.Error("who is mentioned after renaming")
	}
	if !sameStates(onDisk(t, s), inIndex(s)) {
		t.Errorf("faces.json and the index disagree:\n%v\n%v", onDisk(t, s), inIndex(s))
	}
	disk := onDisk(t, s)
	if disk["2001-01-01_a"][0].Person != "Grandma Rose" || disk["2002-01-01_b"][0].Person != "Grandma Rose" ||
		!slices.Equal(disk["2003-01-01_c"][0].Not, []string{"Grandma Rose"}) {
		t.Errorf("faces.json after renaming: %v", disk)
	}
	if f, _ := readFile(s.idx.videos["2001-01-01_a"].v.Dir()); !slices.Equal(f.Added, []string{"Grandma Rose"}) {
		t.Errorf("the names MiTube added: %v", f.Added)
	}
	if _, found := s.Portraits().Of("Grandama"); found {
		t.Error("Grandama still has a portrait")
	}
	if _, found := s.Portraits().Of("grandma rose"); !found {
		t.Error("Grandma Rose has no portrait")
	}
	if cast := s.Appearances("2001-01-01_a"); len(cast) != 1 || cast[0].Name != "Grandma Rose" {
		t.Errorf("who is on screen: %+v", cast)
	}
	// Her other face is offered as her new name; the one that isn't her still isn't.
	groups, _ := s.Review()
	if len(groups) == 0 || groups[0].Person != "Grandma Rose" || len(groups[0].Faces) != 1 || groups[0].Faces[0].Video != "2004-01-01_d" {
		t.Errorf("review after renaming: %+v", groups)
	}

	// The index read afresh from the files says the same.
	fresh := New(lib, ai.Endpoint{Model: "test"}, nil)
	fresh.sync()
	if !sameStates(inIndex(fresh), inIndex(s)) {
		t.Errorf("read again: %v", inIndex(fresh))
	}
}

func TestMergingFacesOfTwoNames(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{
		"2001-01-01_a": {face(1, 0), face(2, 0)},
		"2002-01-01_b": {face(1, 0.2)},
	}, nil)
	s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Tommy")
	s.Name([]Ref{{"2001-01-01_a", 1, ""}, {"2002-01-01_b", 0, ""}}, "Uncle Tom")
	s.Not([]Ref{{"2002-01-01_b", 0, ""}}, "Tommy")

	if failed := s.RenamePerson("Tommy", "Uncle Tom"); len(failed) > 0 {
		t.Fatal(failed)
	}
	disk := onDisk(t, s)
	if a := disk["2001-01-01_a"]; a[0].Person != "Uncle Tom" || a[1].Person != "Uncle Tom" {
		t.Errorf("both faces are Uncle Tom's now: %v", a)
	}
	if b := disk["2002-01-01_b"][0]; b.Person != "Uncle Tom" || len(b.Not) != 0 {
		t.Errorf("a face of Uncle Tom isn't also not him: %+v", b)
	}
	if f, _ := readFile(s.idx.videos["2001-01-01_a"].v.Dir()); !slices.Equal(f.Added, []string{"Uncle Tom"}) {
		t.Errorf("the names MiTube added, once: %v", f.Added)
	}
	if cast := s.Appearances("2001-01-01_a"); len(cast) != 1 || cast[0].Name != "Uncle Tom" {
		t.Errorf("one person on screen: %+v", cast)
	}
	if !sameStates(onDisk(t, s), inIndex(s)) {
		t.Errorf("faces.json and the index disagree:\n%v\n%v", onDisk(t, s), inIndex(s))
	}
}

// A face decided about while the renamed files are written, before or
// after they are: faces.json and the index both keep the decision and the
// new name.
func TestRenameKeepsADecisionTakenMeanwhile(t *testing.T) {
	for _, when := range []string{"before saving", "after saving"} {
		s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0), face(5, 0)}}, nil)
		if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Grandama"); err != nil {
			t.Fatal(err)
		}
		decide := func() {
			if _, err := s.Name([]Ref{{"2001-01-01_a", 1, ""}}, "Leo"); err != nil {
				t.Fatal(err)
			}
		}
		planned := s.planRename("Grandama", "Grandma Rose")
		if when == "before saving" {
			decide()
		}
		saved, err := saveRenamed(planned, "Grandama", "Grandma Rose")
		if err != nil {
			t.Fatal(err)
		}
		if when == "after saving" {
			decide()
		}
		if failed := s.commitRename(planned[:saved], "Grandama", "Grandma Rose"); len(failed) > 0 {
			t.Fatal(failed)
		}
		disk := onDisk(t, s)
		if !sameStates(disk, inIndex(s)) {
			t.Errorf("%s: faces.json and the index disagree:\n%v\n%v", when, disk, inIndex(s))
		}
		if a := disk["2001-01-01_a"]; a[0].Person != "Grandma Rose" || a[1].Person != "Leo" {
			t.Errorf("%s: %v", when, a)
		}
	}
}

// A decision taken meanwhile that takes the old name off the video's faces
// is kept too: the renamed file saved may have written over it.
func TestRenameKeepsADecisionThatDropsTheName(t *testing.T) {
	for _, when := range []string{"before saving", "after saving"} {
		s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0)}}, nil)
		if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Grandama"); err != nil {
			t.Fatal(err)
		}
		decide := func() {
			if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Leo"); err != nil {
				t.Fatal(err)
			}
		}
		planned := s.planRename("Grandama", "Grandma Rose")
		if when == "before saving" {
			decide()
		}
		saved, err := saveRenamed(planned, "Grandama", "Grandma Rose")
		if err != nil {
			t.Fatal(err)
		}
		if when == "after saving" {
			decide()
		}
		if failed := s.commitRename(planned[:saved], "Grandama", "Grandma Rose"); len(failed) > 0 {
			t.Fatal(failed)
		}
		if disk := onDisk(t, s); !sameStates(disk, inIndex(s)) || disk["2001-01-01_a"][0].Person != "Leo" {
			t.Errorf("%s: faces.json and the index:\n%v\n%v", when, disk, inIndex(s))
		}
	}
}

// Faces are decided about while a rename writes its files: what's saved
// and what the index holds still agree, and keep both.
func TestRenameWhileDeciding(t *testing.T) {
	videos := map[string][]vector{}
	for i := range 12 {
		videos[fmt.Sprintf("20%02d-01-01_v", i+1)] = []vector{face(0, float64(i)/40), face(5, float64(i)/40)}
	}
	s, _ := newLibrary(t, videos, nil)
	var named []Ref
	for id := range videos {
		named = append(named, Ref{id, 0, ""})
	}
	if _, err := s.Name(named, "Grandama"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for id := range videos {
			if _, err := s.Name([]Ref{{id, 1, ""}}, "Leo"); err != nil {
				t.Error(err)
			}
		}
	}()
	if failed := s.RenamePerson("Grandama", "Grandma Rose"); len(failed) > 0 {
		t.Fatal(failed)
	}
	wg.Wait()
	disk := onDisk(t, s)
	if !sameStates(disk, inIndex(s)) {
		t.Fatalf("faces.json and the index disagree:\n%v\n%v", disk, inIndex(s))
	}
	for id, states := range disk {
		if states[0].Person != "Grandma Rose" || states[1].Person != "Leo" {
			t.Errorf("%s: %v", id, states)
		}
	}
	for id := range videos {
		if v, _ := s.lib.Get(id); !library.ContainsFold(v.People, "Leo") {
			t.Errorf("%s: people %v", id, v.People)
		}
	}
}

// A video not shown, waiting in the Inbox, set aside or hidden, has its
// faces renamed too, or they'd have the old name back once it's shown.
func TestRenamePersonInVideosNotShown(t *testing.T) {
	sources := t.TempDir()
	os.MkdirAll(filepath.Join(sources, "Phone"), 0o755)
	os.WriteFile(filepath.Join(sources, "Phone", "picnic.mp4"), []byte("x"), 0o644)
	s, lib := newLibraryWith(t, library.Options{Sources: sources}, map[string][]vector{"2001-01-01_a": {face(0, 0)}}, nil)
	lib.Wait()
	held := lib.HeldVideos()
	if len(held) != 1 {
		t.Fatalf("not shown: %+v", held)
	}
	dir := held[0].Dir()
	err := atomicfile.WriteJSON(filepath.Join(dir, library.FacesFile), File{Version: version, Model: "test", Added: []string{"Grandama"}, Faces: []Face{
		{Seen: 4, Side: 100, Vector: face(0, 0.1), Person: "Grandama"},
		{Seen: 4, Side: 100, Vector: face(3, 0), Not: []string{"Grandama"}},
	}}, 0o644)
	if err != nil {
		t.Fatal(err)
	}

	if !s.Mentions("grandama") {
		t.Fatal("the video not shown mentions her")
	}
	if failed := s.RenamePerson("Grandama", "Grandma Rose"); len(failed) > 0 {
		t.Fatal(failed)
	}
	f, err := readFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.Faces[0].Person != "Grandma Rose" || !slices.Equal(f.Faces[1].Not, []string{"Grandma Rose"}) || !slices.Equal(f.Added, []string{"Grandma Rose"}) {
		t.Errorf("faces.json of the video not shown: %+v", f)
	}
	if s.Mentions("Grandama") {
		t.Error("Grandama is still mentioned")
	}
}

// A faces.json that can't be read is left as it is, and the rename is
// unfinished for it only if it may have the name: as a name, not inside
// another word. Mended, it's renamed. Only a file that can be read
// mentions anyone, or a name no one has would seem taken.
func TestRenameWithFacesThatCantBeRead(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0)}, "2002-01-01_b": nil, "2003-01-01_c": nil}, nil)
	dirOf := func(id string) string {
		v, _ := lib.Get(id)
		return v.Dir()
	}
	for id, text := range map[string]string{
		"2002-01-01_b": `{"faces":[{"person":"GRANDAMA"`,
		"2003-01-01_c": `{"version":3,"model":"buffalo_l","faces":[{"person":"Leo"`,
	} {
		os.WriteFile(filepath.Join(dirOf(id), library.FacesFile), []byte(text), 0o644)
	}
	if _, err := s.Name([]Ref{{"2001-01-01_a", 0, ""}}, "Grandama"); err != nil {
		t.Fatal(err)
	}

	failed := s.RenamePerson("Grandama", "Grandma Rose")
	var meant usererr.Error
	if len(failed) != 1 || !errors.As(failed["2002-01-01_b"], &meant) || !strings.HasPrefix(string(meant), "This video's faces.json can't be read") {
		t.Fatalf("unfinished: %v", failed)
	}
	if f, _ := readFile(dirOf("2001-01-01_a")); f.Faces[0].Person != "Grandma Rose" {
		t.Errorf("the faces that could be read: %+v", f)
	}
	if b, _ := os.ReadFile(filepath.Join(dirOf("2002-01-01_b"), library.FacesFile)); string(b) != `{"faces":[{"person":"GRANDAMA"` {
		t.Errorf("a file that can't be read was written over: %s", b)
	}
	if s.Mentions("Grandama") || s.Mentions("Leo") {
		t.Error("a file that can't be read mentions someone")
	}
	if failed := s.RenamePerson("Al", "Alan"); len(failed) > 0 {
		t.Errorf("Al, inside buffalo_l: %v", failed)
	}

	err := atomicfile.WriteJSON(filepath.Join(dirOf("2002-01-01_b"), library.FacesFile), File{Version: version, Model: "test",
		Faces: []Face{{Seen: 4, Side: 100, Vector: face(0, 0.1), Person: "Grandama"}}}, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if failed := s.RenamePerson("Grandama", "Grandma Rose"); len(failed) > 0 {
		t.Fatal(failed)
	}
	if f, _ := readFile(dirOf("2002-01-01_b")); f.Faces[0].Person != "Grandma Rose" {
		t.Errorf("mended, then renamed: %+v", f)
	}
	if s.Mentions("Grandama") {
		t.Error("Grandama is still mentioned")
	}
}
