package faces

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"mitube/internal/ai"
	"mitube/internal/library"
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

	if err := s.RenamePerson("Grandama", "Grandma Rose"); err != nil {
		t.Fatal(err)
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

	if err := s.RenamePerson("Tommy", "Uncle Tom"); err != nil {
		t.Fatal(err)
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
		planned := s.planRename("Grandama")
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
		if err := s.commitRename(planned[:saved], "Grandama", "Grandma Rose"); err != nil {
			t.Fatal(err)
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
	if err := s.RenamePerson("Grandama", "Grandma Rose"); err != nil {
		t.Fatal(err)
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
