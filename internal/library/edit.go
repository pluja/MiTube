package library

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mitube/internal/usererr"
)

var ErrNotFound = usererr.NotFound("Video not found.")

// MaxTitle is the longest title, in letters.
const MaxTitle = 200

// MaxListed is how many tags, or people, a video may have.
const MaxListed = 30

type Details struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Date         string   `json:"date"`
	Tags         []string `json:"tags"`
	People       []string `json:"people"`
	Authors      []string `json:"authors"`
	Downloadable bool     `json:"downloadable"`
}

func (d Details) apply(m *Meta) {
	m.Title, m.Description, m.Date, m.Tags, m.People, m.Authors, m.Downloadable =
		d.Title, d.Description, d.Date, d.Tags, d.People, d.Authors, d.Downloadable
}

// Clean allows an empty title and date.
func (d *Details) Clean() error {
	d.Title = strings.Join(strings.Fields(d.Title), " ")
	d.Description = strings.TrimSpace(strings.ReplaceAll(d.Description, "\r\n", "\n"))
	d.Date = strings.TrimSpace(d.Date)
	switch {
	case utf8.RuneCountInString(d.Title) > MaxTitle:
		return usererr.Error(fmt.Sprintf("Keep the title under %d characters.", MaxTitle))
	case utf8.RuneCountInString(d.Description) > 10000:
		return usererr.Error("The description is too long.")
	}
	if d.Date != "" {
		date, ok := NormalizeDate(d.Date)
		if !ok {
			return usererr.Error("Write the date like 2009-08-02, or 1987-12, 1980 or 1975-1982 when unsure.")
		}
		d.Date = date
	}
	var err error
	if d.Tags, err = cleanList(d.Tags, "tag"); err != nil {
		return err
	}
	if d.People, err = cleanList(d.People, "name"); err != nil {
		return err
	}
	d.Authors, err = cleanList(d.Authors, "name")
	return err
}

// CleanName tidies a person's name as the edit form does.
func CleanName(name string) (string, error) {
	out, err := cleanList([]string{name}, "name")
	if err != nil {
		return "", err
	}
	if len(out) == 0 {
		return "", usererr.Error("Type a name.")
	}
	return out[0], nil
}

func cleanList(in []string, what string) ([]string, error) {
	out := []string{}
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if what == "tag" {
			s = strings.ToLower(strings.TrimPrefix(s, "#"))
		}
		if s == "" || ContainsFold(out, s) {
			continue
		}
		if utf8.RuneCountInString(s) > 40 {
			return nil, usererr.Error(fmt.Sprintf("Keep each %s under 40 characters.", what))
		}
		out = append(out, s)
	}
	if len(out) > MaxListed {
		return nil, usererr.Error(fmt.Sprintf("That's a lot of %ss. Keep it to %d.", what, MaxListed))
	}
	return out, nil
}

func (l *Library) AddFolder(dir string) (Video, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Video{}, err
	}
	v, err := l.load(dir, entries)
	if err != nil {
		return Video{}, err
	}
	if v == nil {
		return Video{}, fmt.Errorf("no video in %s", dir)
	}
	l.mu.Lock()
	if _, dup := l.byID[v.ID]; dup {
		l.mu.Unlock()
		return Video{}, fmt.Errorf("folder name %q already used", v.ID)
	}
	l.show(v)
	l.touch(v.ID)
	l.mu.Unlock()
	l.enqueue(v)
	got, _ := l.Get(v.ID)
	return got, nil
}

// UpdateMeta never renames the folder, so links, comments and guest links
// keep working. Updates run one at a time, so none undoes another; the
// library stays readable while meta.json is written, which waits for the
// disk.
func (l *Library) UpdateMeta(id string, fn func(*Meta) error) (Video, error) {
	l.metaMu.Lock()
	defer l.metaMu.Unlock()
	l.mu.RLock()
	v := l.lookup(id)
	var m Meta
	if v != nil {
		m = v.Meta
		m.Tags, m.People, m.Authors = slices.Clone(m.Tags), slices.Clone(m.People), slices.Clone(m.Authors)
	}
	l.mu.RUnlock()
	if v == nil {
		return Video{}, ErrNotFound
	}
	if err := fn(&m); err != nil {
		return Video{}, err
	}
	if err := writeMeta(v.dir, &m); err != nil {
		return Video{}, err
	}

	l.mu.Lock()
	// A scan that finished meanwhile may have read the old meta.json: the
	// new one goes on whatever it put in the index.
	v = l.lookup(id)
	if v == nil { // trashed meanwhile
		l.mu.Unlock()
		return Video{}, ErrNotFound
	}
	l.touch(id)
	// Re-place it: the date sets its position, and for source videos the
	// decision (or a now-known length) can move it in or out of the library.
	_, wasShown := l.byID[id]
	if wasShown {
		l.unshow(v)
	}
	subtitlesChanged := v.Subtitles != m.Subtitles
	v.Meta = m
	if subtitlesChanged {
		v.loadTranscript()
	}
	nowShown := l.place(v)
	l.mu.Unlock()
	if nowShown && !wasShown {
		l.makeCopies(id, m)
	}
	got, _ := l.Find(id)
	return got, nil
}

func (l *Library) SetDetails(id string, d Details) (Video, error) {
	if err := d.Clean(); err != nil {
		return Video{}, err
	}
	if d.Title == "" {
		return Video{}, usererr.Error("Give the video a title.")
	}
	if d.Date == "" {
		return Video{}, usererr.Error("Pick the date it was filmed.")
	}
	return l.UpdateMeta(id, func(m *Meta) error {
		if d.Title != m.Title {
			m.AutoTitle, m.TitleModel = false, "" // someone named it: MiTube leaves it alone now
		}
		if d.Date != m.Date {
			m.DateGuessed = false
		}
		d.apply(m)
		return nil
	})
}

// Trash never deletes: emptying library/.trash/ is left to people. A
// source video is hidden instead, as its file isn't MiTube's to move.
func (l *Library) Trash(id string) error {
	if v, ok := l.Get(id); ok && v.Source != "" {
		return l.Decide(id, Hidden)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.byID[id]
	if !ok {
		return ErrNotFound
	}
	trash := filepath.Join(l.Root, ".trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(trash, time.Now().Format("2006-01-02_150405")+"_"+v.ID)
	if err := os.Rename(v.dir, dest); err != nil {
		return err
	}
	l.unshow(v)
	l.touch(id)
	return nil
}

// ThumbFromFrame: at is in seconds.
func (l *Library) ThumbFromFrame(id string, at float64) (Video, error) {
	v, ok := l.Get(id)
	if !ok {
		return Video{}, ErrNotFound
	}
	at = max(0, min(at, v.Duration-0.1))
	src, hdr := frameSource(v)
	if err := frameAt(src, v.ThumbFile(), at, hdr); err != nil {
		return Video{}, err
	}
	return l.refreshed(id)
}

func (l *Library) ThumbFromImage(id string, r io.Reader) (Video, error) {
	v, ok := l.Get(id)
	if !ok {
		return Video{}, ErrNotFound
	}
	if err := SaveImage(r, v.ThumbFile(), Wide); err != nil {
		return Video{}, err
	}
	return l.refreshed(id)
}

func (l *Library) refreshed(id string) (Video, error) {
	l.mu.Lock()
	if v := l.lookup(id); v != nil {
		v.refreshThumb()
	}
	l.mu.Unlock()
	v, _ := l.Find(id)
	return v, nil
}
