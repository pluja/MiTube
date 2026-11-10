package progress

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDamagedFileIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "progress", "leo.json")
	os.WriteFile(path, []byte(`{"a": {"t": 10,`), 0o600)
	if err := s.Set("leo", "video", 30, 100); err == nil {
		t.Error("saving over a file that can't be read should fail")
	}
	if b, _ := os.ReadFile(path); string(b) != `{"a": {"t": 10,` {
		t.Errorf("the damaged file was changed: %s", b)
	}
	if got := s.All("leo"); got == nil || len(got) != 0 {
		t.Errorf("all: %v", got)
	}
}
