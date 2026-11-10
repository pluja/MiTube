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

// Details are the fields people edit.
type Details struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Date         string   `json:"date"`
	Tags         []string `json:"tags"`
	People       []string `json:"people"`
	Downloadable bool     `json:"downloadable"`
}

func (d Details) apply(m *Meta) {
	m.Title, m.Description, m.Date, m.Tags, m.People, m.Downloadable =
		d.Title, d.Description, d.Date, d.Tags, d.People, d.Downloadable
}

// Clean trims and validates details; empty title/date are allowed here
// (callers fill defaults).
func (d *Details) Clean() error {
	d.Title = strings.Join(strings.Fields(d.Title), " ")
	d.Description = strings.TrimSpace(strings.ReplaceAll(d.Description, "\r\n", "\n"))
	d.Date = strings.TrimSpace(d.Date)
	switch {
	case utf8.RuneCountInString(d.Title) > 200:
		return usererr.Error("Keep the title under 200 characters.")
	case utf8.RuneCountInString(d.Description) > 10000:
		return usererr.Error("The description is too long.")
	}
	if d.Date != "" {
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
			return usererr.Error("Use a date like 2026-07-14.")
		}
	}
	var err error
	if d.Tags, err = cleanList(d.Tags, "tag"); err != nil {
		return err
	}
	d.People, err = cleanList(d.People, "name")
	return err
}

func cleanList(in []string, what string) ([]string, error) {
	out := []string{}
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if what == "tag" {
			s = strings.ToLower(strings.TrimPrefix(s, "#"))
		}
		if s == "" || slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, s) }) {
			continue
		}
		if utf8.RuneCountInString(s) > 40 {
			return nil, usererr.Error(fmt.Sprintf("Keep each %s under 40 characters.", what))
		}
		out = append(out, s)
	}
	if len(out) > 30 {
		return nil, usererr.Error(fmt.Sprintf("That's a lot of %ss. Keep it to 30.", what))
	}
	return out, nil
}

// AddFolder indexes one new video folder (after an upload).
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
	l.mu.Unlock()
	l.enqueue(v)
	got, _ := l.Get(v.ID)
	return got, nil
}

// UpdateMeta changes meta.json for one video. The folder keeps its name, so
// links, comments and guest links keep working.
func (l *Library) UpdateMeta(id string, fn func(*Meta) error) (Video, error) {
	l.mu.Lock()
	v := l.lookup(id)
	if v == nil {
		l.mu.Unlock()
		return Video{}, ErrNotFound
	}
	m := v.Meta
	m.Tags, m.People = slices.Clone(m.Tags), slices.Clone(m.People)
	if err := fn(&m); err != nil {
		l.mu.Unlock()
		return Video{}, err
	}
	if err := writeMeta(v.dir, &m); err != nil {
		l.mu.Unlock()
		return Video{}, err
	}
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
		l.maybeTranscode(id, m)
	}
	got, _ := l.Get(id)
	return got, nil
}

// SetDetails applies edited details.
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

// Trash moves a video folder to library/.trash/. Nothing is ever deleted
// by MiTube; empty the trash folder yourself when you're sure. A source
// video is hidden instead: its file isn't MiTube's to move.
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
	return nil
}

// ThumbFromFrame uses the frame at `at` seconds as the thumbnail.
func (l *Library) ThumbFromFrame(id string, at float64) (Video, error) {
	v, ok := l.Get(id)
	if !ok {
		return Video{}, ErrNotFound
	}
	at = max(0, min(at, v.Duration-0.1))
	src, hdr := v.PlayFile(), false
	if v.Web == "" { // the web copy is already tone-mapped; the original may be HDR
		p, _ := probe(src)
		hdr = isHDR(p.Transfer)
	}
	if err := frameAt(src, v.ThumbFile(), at, hdr); err != nil {
		return Video{}, err
	}
	return l.refreshed(id)
}

// ThumbFromImage replaces the thumbnail with an uploaded picture.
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
	v, _ := l.Get(id)
	return v, nil
}
