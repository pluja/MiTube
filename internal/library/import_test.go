//go:build unix

package library

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Copying a big video takes a while. A second import of it meanwhile is
// refused, and what's changed in it meanwhile comes along, as its history
// does. The source file is a pipe here, so the copy waits for the test.
func TestImportTakesWhatChangedDuringTheCopy(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(sources, "NAS"), 0o755)
	makeClip(t, filepath.Join(sources, "NAS", "kites.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	lib.Wait()
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 1 {
		t.Fatalf("waiting: %d", len(waiting))
	}
	src := waiting[0]
	clip, err := os.ReadFile(src.VideoFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(src.VideoFile()); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(src.VideoFile(), 0o644); err != nil {
		t.Fatal(err)
	}

	type imported struct {
		v   Video
		err error
	}
	first := make(chan imported, 1)
	go func() { v, err := lib.Import(src.ID); first <- imported{v, err} }()
	pipe, err := os.OpenFile(src.VideoFile(), os.O_WRONLY, 0) // waits for the copy to start
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pipe.Close() })

	second := make(chan error, 1)
	go func() { _, err := lib.Import(src.ID); second <- err }()
	select {
	case err := <-second:
		if err == nil || err.Error() != "This video is already being imported." {
			t.Errorf("a second import: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a second import is copying the video too")
	}

	if _, err := lib.EditMeta(src.ID, someone, func(m *Meta) error { m.Title = "Kites on the beach"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := pipe.Write(clip); err != nil {
		t.Fatal(err)
	}
	pipe.Close()
	got := <-first
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.v.Title != "Kites on the beach" {
		t.Errorf("imported as %q", got.v.Title)
	}
	if h := historyOf(t, lib, got.v.ID); len(h) != 1 || !h[0].Restorable {
		t.Errorf("imported video's history: %+v", h)
	}
}
