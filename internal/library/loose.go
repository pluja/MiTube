package library

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mitube/internal/usererr"
)

// Loose is a folder holding several videos and no meta.json, say a copied
// phone backup, or videos placed straight in the library root. MiTube
// shows one video per folder, so these wait for an admin to split them.
type Loose struct {
	Path   string `json:"path"` // relative to the library root; "." is the root
	Videos int    `json:"videos"`
}

var errLoose = usererr.Error("This folder holds several videos; split it first.")

func (l *Library) Loose() []Loose {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.Clone(l.loose)
}

// Split gives every video in a loose folder a folder of its own, named
// after its filming date and file name, inside the loose folder (so its
// grouping is kept), or inside the year folders for the library root.
// It returns how many videos it placed.
func (l *Library) Split(path string) (int, error) {
	l.mu.RLock()
	known := slices.ContainsFunc(l.loose, func(x Loose) bool { return x.Path == path })
	l.mu.RUnlock()
	if !known { // also keeps arbitrary paths out
		return 0, usererr.NotFound("That folder isn't waiting to be split.")
	}
	dir := filepath.Join(l.Root, filepath.FromSlash(path))
	parent := dir
	if dir == l.Root {
		parent = ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range videoFiles(entries) {
		src := filepath.Join(dir, f)
		fi, err := os.Stat(src)
		if err != nil {
			return n, err
		}
		date, title := parseFolderName(strings.TrimSuffix(f, filepath.Ext(f)), fi.ModTime())
		if _, err := l.placeVideo(src, parent, f, Details{Title: title, Date: date}, true); err != nil {
			log.Printf("library: split %s: %v", src, err)
			continue // e.g. a broken file: leave it where it is
		}
		n++
	}
	l.mu.Lock()
	l.loose = slices.DeleteFunc(l.loose, func(x Loose) bool { return x.Path == path })
	l.mu.Unlock()
	return n, nil
}
