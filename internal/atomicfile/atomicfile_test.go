package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReplacesAndLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "meta.json")
	for _, text := range []string{"one", "two"} {
		if err := Write(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(path); string(b) != "two" {
		t.Errorf("content: %q", b)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

// /dev/shm is another mount than the temp folder on most Linux systems,
// where a plain rename fails; elsewhere it's just a move.
func TestMoveAcrossFolders(t *testing.T) {
	other, err := os.MkdirTemp("/dev/shm", "mitube-test")
	if err != nil {
		t.Skip("no /dev/shm")
	}
	defer os.RemoveAll(other)
	from := filepath.Join(t.TempDir(), "comments.json")
	os.WriteFile(from, []byte("hello"), 0o600)
	to := filepath.Join(other, "comments.json")
	if err := Move(from, to); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); string(b) != "hello" {
		t.Errorf("moved content: %q", b)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Error("the original is still there")
	}
}
