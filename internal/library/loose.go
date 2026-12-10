package library

import (
	"log"
	"os"
	"path/filepath"
	"slices"

	"mitube/internal/jobs"
	"mitube/internal/usererr"
)

// Loose is a folder holding several videos and no meta.json (a copied
// phone backup), or the library root holding any. MiTube shows one video
// per folder, so these wait for an admin to split them.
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

// Split puts the new folders inside the loose one, so its grouping is
// kept (the root's videos go to year folders), and returns how many
// videos it placed.
func (l *Library) Split(path string) (int, error) {
	l.mu.RLock()
	known := slices.ContainsFunc(l.loose, func(x Loose) bool { return x.Path == path })
	l.mu.RUnlock()
	if !known { // also keeps arbitrary paths out
		return 0, usererr.NotFound("That folder isn't waiting to be split.")
	}
	dir := filepath.Join(l.Root, filepath.FromSlash(path))
	parent, folder := dir, filepath.Base(dir)
	if dir == l.Root {
		parent, folder = "", ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	n, failed := 0, false
	for _, f := range videoFiles(entries) {
		src := filepath.Join(dir, f)
		fi, err := os.Stat(src)
		if err != nil {
			return n, err
		}
		date, guessed := nameDate([]string{f}, folder, fi.ModTime())
		if _, err := l.placeVideo(src, parent, f, f, Details{Date: date}, guessed, nil, jobs.PriorityUpkeep); err != nil {
			log.Printf("library: split %s: %v", src, err)
			failed = true // e.g. a broken file: leave it where it is
			continue
		}
		n++
	}
	if !failed { // else the folder is still loose: with one file left, a scan would take it for a video
		l.mu.Lock()
		l.loose = slices.DeleteFunc(l.loose, func(x Loose) bool { return x.Path == path })
		l.libraryChanged()
		l.mu.Unlock()
	}
	return n, nil
}
