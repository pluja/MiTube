// Package library treats a plain folder tree as the source of truth.
//
// Every video lives in its own folder:
//
//	library/2025/2025-07-14_crete-beach/
//	    video.mp4    the original, never modified
//	    meta.json    human-readable metadata (title, description, date, tags…)
//	    thumb.jpg    poster image (generated if missing)
//
// The in-memory index is disposable: it is rebuilt from disk on every start.
package library

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	MetaFile  = "meta.json"
	ThumbFile = "thumb.jpg"
)

var videoExts = map[string]bool{".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true}

// Meta is exactly what is stored in meta.json. Keep it boring and stable:
// it must remain readable decades from now without this app.
type Meta struct {
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Date        string   `json:"date"` // YYYY-MM-DD, when it was filmed
	Tags        []string `json:"tags,omitempty"`
	People      []string `json:"people,omitempty"`
	Video       string   `json:"video"` // file name inside the folder
	Duration    float64  `json:"duration,omitempty"`
	Width       int      `json:"width,omitempty"`
	Height      int      `json:"height,omitempty"`
	Added       string   `json:"added,omitempty"` // RFC 3339, when it entered the library
}

type Video struct {
	ID   string `json:"id"`   // folder name, unique across the library
	Path string `json:"path"` // folder path relative to the library root
	Meta
	Size     int64  `json:"size"`
	Thumb    string `json:"thumb,omitempty"` // URL, empty if no thumbnail yet
	dir      string
	thumbMod int64
}

func (v *Video) Dir() string       { return v.dir }
func (v *Video) VideoFile() string { return filepath.Join(v.dir, v.Video) }
func (v *Video) ThumbFile() string { return filepath.Join(v.dir, ThumbFile) }

type Library struct {
	Root string

	mu      sync.RWMutex
	videos  []*Video // sorted newest first
	byID    map[string]*Video
	work    chan *Video
	pending sync.WaitGroup
}

func Open(root string) (*Library, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	l := &Library{Root: abs, byID: map[string]*Video{}, work: make(chan *Video, 4096)}
	go l.worker()
	return l, nil
}

// Scan walks the library and rebuilds the index. Folders without a
// meta.json get one; missing probe data and thumbnails are queued.
func (l *Library) Scan() error {
	start := time.Now()
	var found []*Video
	if err := l.walk(l.Root, &found); err != nil {
		return err
	}
	slices.SortStableFunc(found, func(a, b *Video) int {
		if c := strings.Compare(b.Date, a.Date); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	byID := make(map[string]*Video, len(found))
	unique := found[:0]
	for _, v := range found {
		if prev, dup := byID[v.ID]; dup {
			log.Printf("library: skipping %s: folder name already used by %s", v.Path, prev.Path)
			continue
		}
		byID[v.ID] = v
		unique = append(unique, v)
	}
	l.mu.Lock()
	l.videos, l.byID = unique, byID
	l.mu.Unlock()
	for _, v := range unique {
		if v.Duration == 0 || v.Thumb == "" {
			l.pending.Add(1)
			l.work <- v
		}
	}
	log.Printf("library: indexed %d videos in %s", len(unique), time.Since(start).Round(time.Millisecond))
	return nil
}

func (l *Library) walk(dir string, out *[]*Video) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if v, err := l.load(dir, entries); err != nil {
		log.Printf("library: %s: %v", dir, err)
	} else if v != nil {
		*out = append(*out, v)
		return nil // a video folder is a leaf
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			if err := l.walk(filepath.Join(dir, e.Name()), out); err != nil {
				log.Printf("library: %v", err)
			}
		}
	}
	return nil
}

// load returns the video in dir, or nil if dir is not a video folder.
func (l *Library) load(dir string, entries []os.DirEntry) (*Video, error) {
	var m Meta
	hasMeta := false
	if b, err := os.ReadFile(filepath.Join(dir, MetaFile)); err == nil {
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("invalid %s: %w", MetaFile, err)
		}
		hasMeta = true
	}
	if m.Video == "" {
		for _, e := range entries {
			if !e.IsDir() && videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
				m.Video = e.Name()
				break
			}
		}
	}
	if m.Video == "" {
		if hasMeta {
			return nil, fmt.Errorf("%s has no video file", MetaFile)
		}
		return nil, nil
	}
	fi, err := os.Stat(filepath.Join(dir, m.Video))
	if err != nil {
		return nil, err
	}

	name := filepath.Base(dir)
	if !hasMeta {
		m.Date, m.Title = parseFolderName(name, fi.ModTime())
		m.Added = time.Now().UTC().Format(time.RFC3339)
		if err := writeMeta(dir, &m); err != nil {
			return nil, err
		}
	}
	if m.Title == "" {
		m.Title = name
	}
	if m.Date == "" {
		m.Date = fi.ModTime().Format(time.DateOnly)
	}
	rel, _ := filepath.Rel(l.Root, dir)
	v := &Video{ID: name, Path: filepath.ToSlash(rel), Meta: m, Size: fi.Size(), dir: dir}
	v.refreshThumb()
	return v, nil
}

func (v *Video) refreshThumb() {
	if fi, err := os.Stat(v.ThumbFile()); err == nil {
		v.thumbMod = fi.ModTime().Unix()
		v.Thumb = fmt.Sprintf("/media/%s/thumb?v=%d", urlSegment(v.ID), v.thumbMod)
	}
}

var datePrefix = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[ _-]*(.*)$`)

// parseFolderName turns "2025-07-14_crete-beach-day" into
// ("2025-07-14", "Crete beach day").
func parseFolderName(name string, fallback time.Time) (date, title string) {
	date, rest := fallback.Format(time.DateOnly), name
	if m := datePrefix.FindStringSubmatch(name); m != nil {
		if _, err := time.Parse(time.DateOnly, m[1]); err == nil {
			date, rest = m[1], m[2]
		}
	}
	title = strings.Join(strings.FieldsFunc(rest, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }), " ")
	if title == "" {
		return date, name
	}
	r := []rune(title)
	r[0] = unicode.ToUpper(r[0])
	return date, string(r)
}

func writeMeta(dir string, m *Meta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+MetaFile+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, MetaFile))
}

// worker fills in probe data and thumbnails in the background, so a large
// import never blocks startup.
func (l *Library) worker() {
	for v := range l.work {
		l.mu.RLock()
		m := v.Meta
		l.mu.RUnlock()
		changed := false
		if m.Duration == 0 {
			if p, err := probe(v.VideoFile()); err != nil {
				log.Printf("library: probe %s: %v", v.Path, err)
			} else {
				m.Duration, m.Width, m.Height = p.Duration, p.Width, p.Height
				changed = true
			}
		}
		if changed {
			if err := writeMeta(v.dir, &m); err != nil {
				log.Printf("library: write meta %s: %v", v.Path, err)
			}
		}
		thumbMissing := v.Thumb == ""
		if thumbMissing {
			if err := makeThumb(v.VideoFile(), v.ThumbFile(), m.Duration); err != nil {
				log.Printf("library: thumbnail %s: %v", v.Path, err)
			}
		}
		l.mu.Lock()
		v.Meta = m
		if thumbMissing {
			v.refreshThumb()
		}
		l.mu.Unlock()
		l.pending.Done()
	}
}

func (l *Library) Get(id string) (Video, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	v, ok := l.byID[id]
	if !ok {
		return Video{}, false
	}
	return *v, true
}

type Query struct {
	Q, Tag, Person, Year string
	Offset, Limit        int
}

func (l *Library) List(q Query) (items []Video, total int) {
	terms := strings.Fields(strings.ToLower(q.Q))
	l.mu.RLock()
	defer l.mu.RUnlock()
	var titleHits, otherHits []Video
	for _, v := range l.videos {
		if q.Year != "" && !strings.HasPrefix(v.Date, q.Year) ||
			q.Tag != "" && !containsFold(v.Tags, q.Tag) ||
			q.Person != "" && !containsFold(v.People, q.Person) {
			continue
		}
		if len(terms) == 0 {
			otherHits = append(otherHits, *v)
			continue
		}
		title := strings.ToLower(v.Title)
		hay := strings.ToLower(strings.Join([]string{v.Title, v.Description, strings.Join(v.Tags, " "), strings.Join(v.People, " ")}, " "))
		all, inTitle := true, true
		for _, t := range terms {
			all = all && strings.Contains(hay, t)
			inTitle = inTitle && strings.Contains(title, t)
		}
		switch {
		case all && inTitle:
			titleHits = append(titleHits, *v)
		case all:
			otherHits = append(otherHits, *v)
		}
	}
	items = append(titleHits, otherHits...)
	total = len(items)
	items = items[min(q.Offset, total):]
	if q.Limit > 0 && len(items) > q.Limit {
		items = items[:q.Limit]
	}
	return items, total
}

// Related returns videos close in time to v, which for family memories
// works better than any recommendation algorithm.
func (l *Library) Related(v Video, n int) []Video {
	l.mu.RLock()
	defer l.mu.RUnlock()
	t, _ := time.Parse(time.DateOnly, v.Date)
	out := make([]Video, 0, len(l.videos))
	for _, o := range l.videos {
		if o.ID != v.ID {
			out = append(out, *o)
		}
	}
	dist := func(o Video) time.Duration {
		ot, _ := time.Parse(time.DateOnly, o.Date)
		d := ot.Sub(t)
		if d < 0 {
			d = -d
		}
		// Shared people or tags pull a video closer.
		for _, p := range o.People {
			if containsFold(v.People, p) {
				d /= 2
			}
		}
		for _, tg := range o.Tags {
			if containsFold(v.Tags, tg) {
				d /= 2
			}
		}
		return d
	}
	slices.SortStableFunc(out, func(a, b Video) int { return cmp.Compare(dist(a), dist(b)) })
	return out[:min(n, len(out))]
}

type Facet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type Facets struct {
	Years  []Facet `json:"years"`
	Tags   []Facet `json:"tags"`
	People []Facet `json:"people"`
}

func (l *Library) Facets() Facets {
	years, tags, people := map[string]int{}, map[string]int{}, map[string]int{}
	l.mu.RLock()
	for _, v := range l.videos {
		if len(v.Date) >= 4 {
			years[v.Date[:4]]++
		}
		for _, t := range v.Tags {
			tags[t]++
		}
		for _, p := range v.People {
			people[p]++
		}
	}
	l.mu.RUnlock()
	byCount := func(m map[string]int) []Facet {
		out := make([]Facet, 0, len(m))
		for k, c := range m {
			out = append(out, Facet{k, c})
		}
		slices.SortFunc(out, func(a, b Facet) int {
			if a.Count != b.Count {
				return b.Count - a.Count
			}
			return strings.Compare(a.Value, b.Value)
		})
		return out
	}
	ys := byCount(years)
	slices.SortFunc(ys, func(a, b Facet) int { return strings.Compare(b.Value, a.Value) })
	return Facets{Years: ys, Tags: byCount(tags), People: byCount(people)}
}

// Wait blocks until background processing is done (used by `mitube scan`).
func (l *Library) Wait() { l.pending.Wait() }

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}

func urlSegment(s string) string { return url.PathEscape(s) }
