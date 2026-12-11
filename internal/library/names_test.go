package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRenamePerson(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01", "b": "2002-01-01", "c": "2003-01-01", "d": "2004-01-01"})
	lib := scanned(t, root, Options{})
	given := map[string]Details{
		"a": {People: []string{"Grandama", "Leo"}},
		"b": {People: []string{"Leo"}, Authors: []string{"grandama"}},
		"c": {People: []string{"Grandma Rose", "Grandama"}},
		"d": {People: []string{"Leo"}},
	}
	for id, d := range given {
		if _, err := lib.EditMeta(id, someone, func(m *Meta) error { m.People, m.Authors = d.People, d.Authors; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if got := slices.Sorted(slices.Values(lib.WithName("GRANDAMA"))); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("videos with Grandama: %v", got)
	}

	// One video can't be changed: the others are, and trying again finishes.
	os.WriteFile(filepath.Join(root, "c", HistoryFile), []byte("{not json"), 0o644)
	admin := ByPerson("u_alex", "Alex")
	changed, failed := lib.RenamePerson(lib.WithName("Grandama"), "Grandama", "Grandma Rose", admin)
	if slices.Sort(changed); !slices.Equal(changed, []string{"a", "b"}) || len(failed) != 1 || failed["c"] == nil {
		t.Fatalf("changed %v, failed %v", changed, failed)
	}
	os.Remove(filepath.Join(root, "c", HistoryFile))
	if changed, failed = lib.RenamePerson(lib.WithName("Grandama"), "Grandama", "Grandma Rose", admin); !slices.Equal(changed, []string{"c"}) || len(failed) != 0 {
		t.Fatalf("trying again: changed %v, failed %v", changed, failed)
	}

	want := map[string]Details{
		"a": {People: []string{"Grandma Rose", "Leo"}},
		"b": {People: []string{"Leo"}, Authors: []string{"Grandma Rose"}},
		"c": {People: []string{"Grandma Rose"}}, // once
		"d": {People: []string{"Leo"}},
	}
	reopened := scanned(t, root, Options{})
	for id, d := range want {
		v, _ := reopened.Get(id)
		if !slices.Equal(v.People, d.People) || !slices.Equal(v.Authors, d.Authors) {
			t.Errorf("%s: people %v, authors %v; want %v, %v", id, v.People, v.Authors, d.People, d.Authors)
		}
	}
	if h := historyOf(t, lib, "b"); h[0].Field != "authors" || h[0].By.Account != "u_alex" || h[0].By.Kind != "person" {
		t.Errorf("the rename should be in the history as the admin's: %+v", h[0])
	}
	if len(lib.WithName("Grandama")) != 0 {
		t.Error("Grandama is still on a video")
	}
}
