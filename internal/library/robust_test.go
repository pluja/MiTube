package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNewFolderNeverReusesAName(t *testing.T) {
	parent := t.TempDir()
	taken := map[string]bool{"2024-01-01_a-2": true}
	var got []string
	for range 3 {
		dir, err := newFolder(parent, "2024-01-01_a", func(id string) bool { return taken[id] })
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, filepath.Base(dir))
	}
	if want := []string{"2024-01-01_a", "2024-01-01_a-3", "2024-01-01_a-4"}; !slices.Equal(got, want) {
		t.Errorf("folders: %v, want %v", got, want)
	}
}

// A rescan that read the disk before an edit mustn't undo it.
func TestRescanKeepsChangesMadeWhileWalking(t *testing.T) {
	lib := openLib(t, t.TempDir(), Options{})
	live := &Video{ID: "edited", Meta: Meta{Title: "new"}}
	lib.byID["edited"] = live
	lib.touched = map[string]bool{"edited": true, "trashed": true}
	read := []*Video{{ID: "edited", Meta: Meta{Title: "old"}}, {ID: "trashed"}, {ID: "other"}}
	lib.mu.Lock()
	got := lib.keepChanges(read)
	lib.mu.Unlock()
	var ids []string
	for _, v := range got {
		ids = append(ids, v.ID)
		if v.ID == "edited" && v != live {
			t.Error("the edited video should be the live one")
		}
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"edited", "other"}) {
		t.Errorf("kept: %v", ids)
	}
}

func TestSplitThatLeavesAFileKeepsTheFolderLoose(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "phone")
	os.MkdirAll(dir, 0o755)
	makeClip(t, filepath.Join(dir, "good.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	os.WriteFile(filepath.Join(dir, "broken.mp4"), []byte("not a video"), 0o644)
	lib := openLib(t, root, Options{})
	lib.Scan()
	if loose := lib.Loose(); len(loose) != 1 || loose[0].Path != "phone" {
		t.Fatalf("loose: %v", loose)
	}
	if n, err := lib.Split("phone"); err != nil || n != 1 {
		t.Fatalf("split: %d, %v", n, err)
	}
	lib.Wait()
	// One file is left. It must not turn the backup folder into a video.
	lib.Scan()
	lib.Wait()
	if loose := lib.Loose(); len(loose) != 1 || loose[0].Path != "phone" {
		t.Errorf("loose after the split: %v", loose)
	}
	if _, ok := lib.Get("phone"); ok {
		t.Error("the folder became a video")
	}
	if _, err := os.Stat(filepath.Join(dir, MetaFile)); err == nil {
		t.Error("a meta.json was written into the folder")
	}
}
