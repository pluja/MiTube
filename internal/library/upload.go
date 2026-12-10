package library

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"mitube/internal/atomicfile"
	"mitube/internal/jobs"
	"mitube/internal/usererr"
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
		return Upload{}, usererr.Error("That doesn't look like a video file.")
	}
	if size <= 0 {
		return Upload{}, usererr.Error("The file is empty.")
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
	return u, atomicfile.WriteJSON(state, u, 0o644)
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
	if err := json.Unmarshal(b, &u); err != nil {
		return Upload{}, fmt.Errorf("upload %s: %w", id, err)
	}
	fi, err := os.Stat(part)
	if err != nil {
		return Upload{}, ErrNotFound
	}
	u.Offset = fi.Size()
	return u, nil
}

// UploadChunk returns ErrOffset with the current status on a mismatched
// offset (e.g. a retried chunk), so the client can resume from there.
func (l *Library) UploadChunk(id string, offset int64, r io.Reader) (Upload, error) {
	// One chunk at a time per upload; a concurrent retry gets ErrOffset.
	if _, busy := l.uploading.LoadOrStore(id, true); busy {
		return Upload{}, ErrOffset
	}
	defer l.uploading.Delete(id)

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
		return u, usererr.Error("The upload is bigger than announced.")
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

// FinishUpload: with dateAuto, the date is only the browser's guess (the
// file's age), so the filming date the camera recorded wins over it.
func (l *Library) FinishUpload(id string, d Details, dateAuto bool) (Video, error) {
	u, err := l.UploadStatus(id)
	if err != nil {
		return Video{}, err
	}
	if u.Offset != u.Size {
		return Video{}, usererr.Error("The upload isn't complete yet.")
	}
	part, state, _ := l.uploadPaths(id)
	v, err := l.placeVideo(part, "", "video"+strings.ToLower(filepath.Ext(u.Name)), u.Name, d, dateAuto, nil, jobs.PriorityWaiting)
	if err == nil {
		os.Remove(state)
	}
	return v, err
}

// placeVideo moves src to parent/<date>_<slug>/file; parent "" means the
// date's year folder. name is the original file name, for a made-up
// title. With guessed, d.Date is only the file's age. adjust, if given,
// sees the new folder and its meta before the video is shown, so what it
// adds is there from the start. urgency is how urgent the work on it is.
func (l *Library) placeVideo(src, parent, file, name string, d Details, guessed bool, adjust func(dir string, m *Meta), urgency jobs.Priority) (Video, error) {
	if err := d.Clean(); err != nil {
		return Video{}, err
	}
	p, err := probe(src)
	if err != nil {
		return Video{}, usererr.Error("This file couldn't be read as a video.")
	}
	if p.Date != "" && (guessed || within(p.Date, d.Date)) {
		d.Date, guessed = p.Date, false
	}
	if d.Date == "" {
		d.Date = time.Now().Format(time.DateOnly)
	}
	auto, slug := false, Slug(d.Title)
	if d.Title == "" {
		folder := ""
		if parent != "" {
			folder = filepath.Base(parent)
		}
		filmed := d.Date
		if guessed {
			filmed = ""
		}
		d.Title, auto = l.title([]string{name}, folder, filmed, p.Place)
		slug = Slug(cleanName(name)) // the folder keeps the camera's name, not the date twice
	}
	if parent == "" {
		parent = filepath.Join(l.Root, d.Date[:4])
	}
	if strings.EqualFold(file, WebFile) || strings.EqualFold(file, LiteFile) { // MiTube's own copies are called that
		file = "video" + strings.ToLower(filepath.Ext(file))
	}

	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Video{}, err
	}
	dir, err := newFolder(parent, strings.ReplaceAll(d.Date, "/", "-")+"_"+slug, func(id string) bool { _, used := l.Find(id); return used })
	if err != nil {
		return Video{}, err
	}
	if err := os.Rename(src, filepath.Join(dir, file)); err != nil {
		os.Remove(dir)
		return Video{}, err
	}
	m := Meta{Video: file, Added: time.Now().UTC().Format(time.RFC3339)}
	applyProbe(&m, p)
	d.apply(&m)
	m.AutoTitle, m.DateGuessed = auto, guessed
	if adjust != nil {
		adjust(dir, &m)
	}
	if err := writeMeta(dir, &m); err != nil {
		return Video{}, err
	}
	return l.AddFolder(dir, urgency)
}

// newFolder creates parent/base, or base-2, base-3… if the name is taken
// (used says whether a video already has it). Mkdir fails on an existing
// folder, so two placements at once can't pick the same one.
func newFolder(parent, base string, used func(id string) bool) (string, error) {
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		if used(name) {
			continue
		}
		dir := filepath.Join(parent, name)
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
}

func (l *Library) CleanUploads() {
	entries, _ := os.ReadDir(l.uploadDir())
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 7*24*time.Hour {
			os.Remove(filepath.Join(l.uploadDir(), e.Name()))
			log.Printf("library: removed abandoned upload %s", e.Name())
		}
	}
}

// Slug: "Maya's 5th birthday!" → "maya-s-5th-birthday". Non-Latin letters
// are kept.
func Slug(s string) string {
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
