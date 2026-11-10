package social

import (
	"os"
	"path/filepath"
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
