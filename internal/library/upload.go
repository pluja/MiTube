package library

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Uploads arrive in chunks so they survive flaky Wi-Fi and proxy body-size
// limits, and can resume where they stopped. Parts live in
// library/.uploads/ (same disk, so finishing is an instant rename).

type Upload struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Offset  int64     `json:"offset"`
	Created time.Time `json:"created"`
}

var ErrOffset = errors.New("offset mismatch")

type uploads struct {
	mu   sync.Mutex
	busy map[string]bool
}

var up = uploads{busy: map[string]bool{}}

func (l *Library) uploadDir() string { return filepath.Join(l.Root, ".uploads") }

func (l *Library) uploadPaths(id string) (part, state string, err error) {
	if len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
		return "", "", ErrNotFound
	}
	d := l.uploadDir()
	return filepath.Join(d, id+".part"), filepath.Join(d, id+".json"), nil
}

func (l *Library) StartUpload(name string, size int64) (Upload, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if !videoExts[strings.ToLower(filepath.Ext(name))] {
		return Upload{}, InputError("That doesn't look like a video file.")
	}
	if size <= 0 {
		return Upload{}, InputError("The file is empty.")
	}
	if err := os.MkdirAll(l.uploadDir(), 0o755); err != nil {
		return Upload{}, err
	}
	b := make([]byte, 16)
	rand.Read(b)
	u := Upload{ID: hex.EncodeToString(b), Name: name, Size: size, Created: time.Now().UTC()}
	part, state, _ := l.uploadPaths(u.ID)
	if err := os.WriteFile(part, nil, 0o644); err != nil {
		return Upload{}, err
	}
	js, _ := json.Marshal(u)
	return u, os.WriteFile(state, js, 0o644)
}

func (l *Library) UploadStatus(id string) (Upload, error) {
	part, state, err := l.uploadPaths(id)
	if err != nil {
		return Upload{}, err
	}
	var u Upload
	b, err := os.ReadFile(state)
	if err != nil {
		return Upload{}, ErrNotFound
	}
	json.Unmarshal(b, &u)
	fi, err := os.Stat(part)
	if err != nil {
		return Upload{}, ErrNotFound
	}
	u.Offset = fi.Size()
	return u, nil
}

// UploadChunk appends data at offset. A mismatched offset (e.g. a retried
// chunk) returns ErrOffset with the current status, so the client resumes.
func (l *Library) UploadChunk(id string, offset int64, r io.Reader) (Upload, error) {
	up.mu.Lock()
	if up.busy[id] {
		up.mu.Unlock()
		return Upload{}, ErrOffset
	}
	up.busy[id] = true
	up.mu.Unlock()
	defer func() { up.mu.Lock(); delete(up.busy, id); up.mu.Unlock() }()

	u, err := l.UploadStatus(id)
	if err != nil {
		return u, err
	}
	if offset != u.Offset {
		return u, ErrOffset
	}
	part, _, _ := l.uploadPaths(id)
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return u, err
	}
	n, err := io.Copy(f, io.LimitReader(r, u.Size-u.Offset+1))
	cerr := f.Close()
	u.Offset += n
	if u.Offset > u.Size {
		os.Truncate(part, u.Size)
		return u, InputError("The upload is bigger than announced.")
	}
	if err == nil {
		err = cerr
	}
	return u, err
}

func (l *Library) CancelUpload(id string) {
	part, state, err := l.uploadPaths(id)
	if err == nil {
		os.Remove(part)
		os.Remove(state)
	}
}

// FinishUpload turns a complete upload into a video folder:
// library/YYYY/YYYY-MM-DD_title/video.ext + meta.json. With dateAuto, the
// filming date recorded by the camera wins over the browser's guess.
func (l *Library) FinishUpload(id string, d Details, dateAuto bool) (Video, error) {
	if err := d.Clean(); err != nil {
		return Video{}, err
	}
	u, err := l.UploadStatus(id)
	if err != nil {
		return Video{}, err
	}
	if u.Offset != u.Size {
		return Video{}, InputError("The upload isn't complete yet.")
	}
	part, state, _ := l.uploadPaths(id)
	p, err := probe(part)
	if err != nil {
		return Video{}, InputError("This file couldn't be read as a video.")
	}
	if dateAuto && !p.Created.IsZero() && p.Created.Year() > 1990 {
		d.Date = p.Created.Local().Format(time.DateOnly)
	}
	if d.Date == "" {
		d.Date = time.Now().Format(time.DateOnly)
	}
	if d.Title == "" {
		d.Title = strings.TrimSuffix(u.Name, filepath.Ext(u.Name))
	}

	base := d.Date + "_" + slug(d.Title)
	dir := filepath.Join(l.Root, d.Date[:4], base)
	for i := 2; ; i++ {
		if _, exists := l.Get(filepath.Base(dir)); !exists {
			if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
				break
			}
		}
		dir = filepath.Join(l.Root, d.Date[:4], fmt.Sprintf("%s-%d", base, i))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Video{}, err
	}
	file := "video" + strings.ToLower(filepath.Ext(u.Name))
	if err := os.Rename(part, filepath.Join(dir, file)); err != nil {
		return Video{}, err
	}
	os.Remove(state)
	m := Meta{Title: d.Title, Description: d.Description, Date: d.Date, Tags: d.Tags, People: d.People,
		Video: file, Duration: p.Duration, Width: p.Width, Height: p.Height,
		VideoCodec: p.VideoCodec, AudioCodec: p.AudioCodec, Added: time.Now().UTC().Format(time.RFC3339)}
	if err := writeMeta(dir, &m); err != nil {
		return Video{}, err
	}
	return l.AddFolder(dir)
}

// CleanUploads removes abandoned uploads older than a week.
func (l *Library) CleanUploads() {
	entries, _ := os.ReadDir(l.uploadDir())
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 7*24*time.Hour {
			os.Remove(filepath.Join(l.uploadDir(), e.Name()))
			log.Printf("library: removed abandoned upload %s", e.Name())
		}
	}
}

// slug makes a folder-name-safe version of a title: "Maya's 5th birthday!"
// becomes "maya-s-5th-birthday". Non-Latin letters are kept.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if r := []rune(out); len(r) > 60 {
		out = strings.TrimSuffix(string(r[:60]), "-")
	}
	if out == "" {
		return "video"
	}
	return out
}
