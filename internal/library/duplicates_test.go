package library

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDuplicatesAcrossFoldersAndSources(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	clip, other := filepath.Join(t.TempDir(), "clip.mp4"), filepath.Join(t.TempDir(), "other.mp4")
	makeClip(t, clip, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	makeClip(t, other, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-vf", "hflip")
	same, _ := os.ReadFile(clip)
	different, _ := os.ReadFile(other)
	writeVideo(t, filepath.Join(root, "2026", "2026-05-03_picnic"), same)
	writeVideo(t, filepath.Join(root, "2026", "2026-05-03_picnic-again"), same)
	writeVideo(t, filepath.Join(root, "2026", "2026-06-01_zoo"), different)
	for _, f := range []string{"NAS/Phone/picnic.mp4", "NAS/Backup/picnic.mp4"} {
		os.MkdirAll(filepath.Dir(filepath.Join(sources, f)), 0o755)
		os.WriteFile(filepath.Join(sources, f), same, 0o644)
	}
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 2 {
		t.Fatalf("waiting: %d", len(waiting))
	}
	var hidden string
	for _, v := range waiting {
		if strings.Contains(v.Path, "Backup") {
			hidden = v.ID
		}
	}
	if err := lib.Decide(Hidden, hidden); err != nil {
		t.Fatal(err)
	}

	groups, total := lib.FindDuplicates(0, 10)
	if total != 1 || len(groups) != 1 {
		t.Fatalf("duplicates: %d %+v", total, groups)
	}
	var paths []string
	for _, v := range groups[0].Videos {
		paths = append(paths, v.Path)
		if v.Size != int64(len(same)) || v.Waiting != (v.Source != "") {
			t.Errorf("duplicate: %+v", v)
		}
	}
	want := []string{"2026/2026-05-03_picnic", "2026/2026-05-03_picnic-again", "NAS/Phone/picnic.mp4"}
	if groups[0].SHA256 != sumOf(same) || !reflect.DeepEqual(paths, want) {
		t.Errorf("duplicates of %s: %v", groups[0].SHA256, paths)
	}

	// A published source copy says so, for an undo of hiding it.
	phone := groups[0].Videos[2].ID
	if err := lib.Decide(Published, phone); err != nil {
		t.Fatal(err)
	}
	groups, _ = lib.FindDuplicates(0, 10)
	if got := groups[0].Videos[2]; got.ID != phone || got.Decision != Published || got.Waiting {
		t.Errorf("published source copy: %+v", got)
	}
	if groups, total := lib.FindDuplicates(1, 10); total != 1 || len(groups) != 0 {
		t.Errorf("past the last page: %d %+v", total, groups)
	}
}
