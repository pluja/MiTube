package atomicfile

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func TestWriteAllReplacesEach(t *testing.T) {
	root := t.TempDir()
	var files []File
	for i := range 100 {
		dir := filepath.Join(root, fmt.Sprint(i%7))
		os.MkdirAll(dir, 0o755)
		path := filepath.Join(dir, fmt.Sprintf("%d.json", i))
		os.WriteFile(path, []byte("old"), 0o644)
		files = append(files, File{path, []byte(fmt.Sprint("new ", i)), 0o600})
	}
	if n, err := WriteAll(files); err != nil || n != len(files) {
		t.Fatalf("wrote %d: %v", n, err)
	}
	for i, f := range files {
		b, _ := os.ReadFile(f.Path)
		fi, _ := os.Stat(f.Path)
		if string(b) != fmt.Sprint("new ", i) || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %q %v", f.Path, b, fi.Mode())
		}
	}
	assertNoTemps(t, root)
}

func TestWriteAllReplacesNoneIfOneFails(t *testing.T) {
	root := t.TempDir()
	kept := filepath.Join(root, "meta.json")
	os.WriteFile(kept, []byte("old"), 0o644)
	_, err := WriteAll([]File{
		{kept, []byte("new"), 0o644},
		{filepath.Join(root, "gone", "meta.json"), []byte("new"), 0o644},
	})
	if err == nil {
		t.Fatal("no error for a folder that doesn't exist")
	}
	if b, _ := os.ReadFile(kept); string(b) != "old" {
		t.Errorf("replaced although another failed: %q", b)
	}
	assertNoTemps(t, root)
}

func assertNoTemps(t *testing.T, root string) {
	t.Helper()
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if strings.Contains(d.Name(), ".tmp") {
			t.Errorf("temporary file left: %s", path)
		}
		return nil
	})
}
