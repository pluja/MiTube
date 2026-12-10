// Package atomicfile writes files so readers never see a half-written one:
// data goes to a temporary file in the same folder, is flushed to disk, then
// is renamed into place. A crash leaves either the old file or the new one,
// never a mix or an empty file.
package atomicfile

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
)

func Write(path string, data []byte, perm os.FileMode) error {
	return Create(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// Create is Write for data too big to hold in memory.
func Create(path string, perm os.FileMode, fill func(io.Writer) error) error {
	tmp, err := writeTemp(path, perm, fill)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

type File struct {
	Path string
	Data []byte
	Perm os.FileMode
}

// WriteAll is Write for many files, as safe for each. Waiting for the disk
// to confirm each file in turn is what costs (a tenth of a second each on
// some disks), so they're flushed side by side, which a journaling file
// system confirms together. If any can't be written, none is replaced and
// the first error is returned; if renaming fails part way, the first
// written are in place.
func WriteAll(files []File) (written int, err error) {
	groupWritten, groupErrs := WriteGroups([][]File{files})
	return groupWritten[0], groupErrs[0]
}

// WriteGroups is WriteAll for groups of files, all flushed side by side,
// each group written as WriteAll writes its files: a group that can't be
// written doesn't keep the others from being replaced. By group, written
// is how many of its files are in place, and errs why not all of them.
func WriteGroups(groups [][]File) (written []int, errs []error) {
	all := slices.Concat(groups...)
	temps := make([]string, len(all))
	tempErrs := make([]error, len(all))
	parallel(len(all), func(i int) {
		f := all[i]
		temps[i], tempErrs[i] = writeTemp(f.Path, f.Perm, func(w io.Writer) error { _, err := w.Write(f.Data); return err })
	})
	written, errs = make([]int, len(groups)), make([]error, len(groups))
	var placed []File
	for i, group := range groups {
		written[i], errs[i] = place(group, temps[:len(group)], tempErrs[:len(group)])
		placed = append(placed, group[:written[i]]...)
		temps, tempErrs = temps[len(group):], tempErrs[len(group):]
	}
	var dirs []string
	for _, f := range placed {
		if dir := filepath.Dir(f.Path); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	parallel(len(dirs), func(i int) { syncDir(dirs[i]) })
	return written, errs
}

// place renames a group's temporary files into place in order, unless one
// of them couldn't be written: then none is.
func place(files []File, temps []string, tempErrs []error) (written int, err error) {
	if i := slices.IndexFunc(tempErrs, func(err error) bool { return err != nil }); i >= 0 {
		removeTemps(temps)
		return 0, tempErrs[i]
	}
	for ; written < len(files); written++ {
		if err = os.Rename(temps[written], files[written].Path); err != nil {
			removeTemps(temps[written:])
			break
		}
	}
	return written, err
}

func removeTemps(temps []string) {
	for _, tmp := range temps {
		if tmp != "" {
			os.Remove(tmp)
		}
	}
}

// flushers: enough at once for the file system to confirm many together.
const flushers = 128

func parallel(n int, do func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(n, flushers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				do(i)
			}
		}()
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// writeTemp fills a temporary file next to path and flushes it to disk.
func writeTemp(path string, perm os.FileMode, fill func(io.Writer) error) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return "", err
	}
	err = fill(tmp)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), perm)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// syncDir makes renames in dir survive a power cut too.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}

// Move renames, or copies and then removes when the folders are on
// different disks (separate Docker mounts).
func Move(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := Create(to, 0o644, func(w io.Writer) error { _, err := io.Copy(w, in); return err }); err != nil {
		return err
	}
	return os.Remove(from)
}

func WriteJSON(path string, v any, perm os.FileMode) error {
	b, err := JSON(v)
	if err != nil {
		return err
	}
	return Write(path, b, perm)
}

// JSON is indented with a final newline so people can read the files
// without the app.
func JSON(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}
