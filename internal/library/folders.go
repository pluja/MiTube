package library

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// folder is what FoldersChanged saw of one. Its shape is what a scan sees
// in it: the names of its folders, links and videos. MiTube's own files
// (meta.json, thumbnails, copies, subtitles) aren't part of it, so its own
// writes, which change the folder's modification time too, don't count.
type folder struct {
	modified time.Time
	shape    uint64
	subdirs  []string
}

// FoldersChanged says whether a folder in the library or a source changed
// shape since the last call: a video or folder added, removed or renamed.
// Only folders whose modification time changed are read again. The first
// call only takes note.
func (l *Library) FoldersChanged() (bool, error) {
	l.foldersMu.Lock()
	defer l.foldersMu.Unlock()
	if _, err := os.Stat(l.Root); err != nil {
		return false, err
	}
	seen := map[string]folder{}
	changed := l.noteFolder(l.Root, seen)
	for _, root := range l.sourceRoots() {
		changed = l.noteFolder(root, seen) || changed
	}
	for dir := range l.folders {
		if _, ok := seen[dir]; !ok {
			changed = true
		}
	}
	first := l.folders == nil
	l.folders = seen
	return changed && !first, nil
}

// noteFolder notes dir and the folders inside it in seen, and says whether
// any is new or changed shape. Links aren't followed, as in a scan. Caller
// holds foldersMu.
func (l *Library) noteFolder(dir string, seen map[string]folder) bool {
	fi, err := os.Stat(dir)
	if err != nil {
		return false // gone: it isn't seen
	}
	before, known := l.folders[dir]
	now := before
	if !known || !fi.ModTime().Equal(before.modified) {
		now = readFolder(dir, fi.ModTime())
	}
	seen[dir] = now
	changed := !known || now.shape != before.shape
	for _, sub := range now.subdirs {
		changed = l.noteFolder(filepath.Join(dir, sub), seen) || changed
	}
	return changed
}

// readFolder: one that can't be read has no shape, and so doesn't change
// again until it can be.
func readFolder(dir string, modified time.Time) folder {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return folder{modified: modified}
	}
	f := folder{modified: modified}
	h := fnv.New64a()
	for _, e := range entries {
		name := e.Name()
		isLink := e.Type()&os.ModeSymlink != 0
		switch {
		case strings.HasPrefix(name, "."):
		case e.IsDir():
			f.subdirs = append(f.subdirs, name)
			h.Write([]byte(name + "/"))
		case isLink || isVideoFile(e):
			h.Write([]byte(name + "/"))
		}
	}
	f.shape = h.Sum64()
	return f
}

// sourceRoots are the sources folder and the folders its links lead to.
func (l *Library) sourceRoots() []string {
	if l.opt.Sources == "" || l.opt.Data == "" {
		return nil
	}
	roots := []string{l.opt.Sources}
	entries, _ := os.ReadDir(l.opt.Sources)
	for _, e := range entries {
		if e.Type()&os.ModeSymlink == 0 || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if root, err := filepath.EvalSymlinks(filepath.Join(l.opt.Sources, e.Name())); err == nil {
			roots = append(roots, root)
		}
	}
	return roots
}
