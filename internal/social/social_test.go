package social

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDamagedFileIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, File)
	os.WriteFile(path, []byte(`{"comments": [{"id": "c_1",`), 0o644)
	s := NewStore()
	if _, err := s.Update(dir, func(d *Data) error { d.Views++; return nil }); err == nil {
		t.Error("updating a file that can't be read should fail")
	}
	if b, _ := os.ReadFile(path); string(b) != `{"comments": [{"id": "c_1",` {
		t.Errorf("the damaged file was changed: %s", b)
	}
	if d := s.Get(dir); len(d.Comments) != 0 {
		t.Errorf("get: %+v", d)
	}
	os.WriteFile(path, []byte(`{"views": 2}`), 0o644) // repaired by hand
	if d, err := s.Update(dir, func(d *Data) error { d.Views++; return nil }); err != nil || d.Views != 3 {
		t.Errorf("after the repair: %+v, %v", d, err)
	}
}

func TestLikedBy(t *testing.T) {
	s := NewStore()
	ana, both, ben := t.TempDir(), t.TempDir(), t.TempDir()
	like := func(dir, user string) {
		t.Helper()
		if _, err := s.Update(dir, func(d *Data) error { d.Likes = append(d.Likes, Like{UserID: user, Name: user}); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	like(ana, "u_ana")
	like(both, "u_ana")
	like(both, "u_ben")
	like(ben, "u_ben")
	if _, err := s.Update(ana, func(d *Data) error { d.Likes = nil; return nil }); err != nil { // unliked
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(s.LikedBy("u_ana"))); !slices.Equal(got, []string{both}) {
		t.Errorf("liked by Ana: %v, want %v", got, both)
	}
	if got := s.LikedBy("u_nobody"); len(got) != 0 {
		t.Errorf("liked by nobody: %v", got)
	}
}
