// Package library treats a plain folder tree as the source of truth.
//
// Every video lives in its own folder:
//
//	library/2025/2025-07-14_crete-beach/
//	    video.mp4    the original, never modified
//	    meta.json    human-readable metadata (title, description, date, tags…)
//	    thumb.jpg    poster image (generated if missing)
//	    web.mp4      browser-friendly copy, only when the original won't play
//	                 everywhere (e.g. iPhone HEVC); can always be re-created
//
// The in-memory index is disposable: it is rebuilt from disk on every start.
package library

import (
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

	"mitube/internal/atomicfile"
)

const (
	MetaFile  = "meta.json"
	ThumbFile = "thumb.jpg"
	WebFile   = "web.mp4"
)

var videoExts = map[string]bool{".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true,
	".avi": true, ".3gp": true, ".mts": true, ".m2ts": true, ".wmv": true, ".mpg": true, ".mpeg": true}

// Meta is exactly what is stored in meta.json. Keep it boring and stable:
// it must remain readable decades from now without this app.
type Meta struct {
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Date        string   `json:"date"` // YYYY-MM-DD, when it was filmed
	Tags        []string `json:"tags,omitempty"`
	People      []string `json:"people,omitempty"`
	// Downloadable lets family members download the original (admins always can).
	Downloadable bool    `json:"downloadable,omitempty"`
	Video        string  `json:"video"` // file name inside the folder
	Duration     float64 `json:"duration,omitempty"`
	Width        int     `json:"width,omitempty"`
	Height       int     `json:"height,omitempty"`
	VideoCodec   string  `json:"videoCodec,omitempty"`
	AudioCodec   string  `json:"audioCodec,omitempty"`
	Web          string  `json:"web,omitempty"`   // browser-friendly copy, if one was made
	Added        string  `json:"added,omitempty"` // RFC 3339, when it entered the library
}

type Video struct {
	ID   string `json:"id"`   // folder name, unique across the library
	Path string `json:"path"` // folder path relative to the library root
	Meta
	Size  int64  `json:"size"`
	Thumb string `json:"thumb,omitempty"` // URL, empty if no thumbnail yet
	// Transcode reports progress while a web copy is being made.
	Transcode *TranscodeStatus `json:"transcode,omitempty"`
	dir       string
}

func (v *Video) Dir() string       { return v.dir }
func (v *Video) VideoFile() string { return filepath.Join(v.dir, v.Video) }
func (v *Video) ThumbFile() string { return filepath.Join(v.dir, ThumbFile) }

// PlayFile is what browsers should stream: the web copy if there is one,
// otherwise the original.
func (v *Video) PlayFile() string {
	if v.Web != "" {
		return filepath.Join(v.dir, v.Web)
	}
	return v.VideoFile()
}

type Options struct {
	// Transcode makes web copies of videos that browsers can't play.
	Transcode bool
}

type Library struct {
	Root string
	opt  Options

	// The index: rebuilt from disk by Scan.
	mu     sync.RWMutex
	videos []*Video // sorted newest first
	byID   map[string]*Video

	// Background work: probing and thumbnails, then web copies.
	work    chan *Video
	pending sync.WaitGroup
	tq      chan string // video IDs waiting for a web copy
	tqMu    sync.Mutex
	tstatus map[string]*TranscodeStatus

	uploading sync.Map // upload IDs with a chunk in flight
}

func Open(root string, opt Options) (*Library, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	l := &Library{Root: abs, opt: opt, byID: map[string]*Video{}, work: make(chan *Video, 4096),
		tq: make(chan string, 4096), tstatus: map[string]*TranscodeStatus{}}
	go l.worker()
	go l.transcoder()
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
	sortVideos(found)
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
		l.enqueue(v)
	}
	log.Printf("library: indexed %d videos in %s", len(unique), time.Since(start).Round(time.Millisecond))
	return nil
}

// sortVideos orders newest first (by filming date), then by folder name.
func sortVideos(vs []*Video) {
	slices.SortStableFunc(vs, func(a, b *Video) int {
		if c := strings.Compare(b.Date, a.Date); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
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
			if !e.IsDir() && e.Name() != WebFile && videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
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
	if m.Web != "" {
		if _, err := os.Stat(filepath.Join(dir, m.Web)); err != nil {
			m.Web = "" // web copy was deleted; it will be re-created if needed
		}
	}
	rel, _ := filepath.Rel(l.Root, dir)
	v := &Video{ID: name, Path: filepath.ToSlash(rel), Meta: m, Size: fi.Size(), dir: dir}
	v.refreshThumb()
	return v, nil
}

func (v *Video) refreshThumb() {
	if fi, err := os.Stat(v.ThumbFile()); err == nil {
		// The version in the URL changes with the file, so browsers can cache it forever.
		v.Thumb = fmt.Sprintf("/media/%s/thumb?v=%d", url.PathEscape(v.ID), fi.ModTime().UnixMilli())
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
	return atomicfile.WriteJSON(filepath.Join(dir, MetaFile), m, 0o644)
}

// enqueue schedules background work (probe, thumbnail, web copy) if needed.
// A video needing a web copy is marked "queued" right away, so the UI never
// offers an unplayable original in the meantime.
func (l *Library) enqueue(v *Video) {
	l.maybeTranscode(v.ID, v.Meta)
	if v.Duration == 0 || v.VideoCodec == "" || v.Thumb == "" {
		l.pending.Add(1)
		l.work <- v
	}
}

// worker fills in probe data and thumbnails in the background, so a large
// import never blocks startup. It only touches the fields it owns (via
// UpdateMeta), so it can't undo an edit or a finished web copy.
func (l *Library) worker() {
	for v := range l.work {
		l.mu.RLock()
		m, thumbMissing := v.Meta, v.Thumb == ""
		l.mu.RUnlock()
		p, err := probe(v.VideoFile())
		if err != nil {
			log.Printf("library: probe %s: %v", v.Path, err)
		} else if m.Duration == 0 || m.VideoCodec == "" {
			updated, err := l.UpdateMeta(v.ID, func(mm *Meta) error {
				mm.Duration, mm.Width, mm.Height = p.Duration, p.Width, p.Height
				mm.VideoCodec, mm.AudioCodec = p.VideoCodec, p.AudioCodec
				return nil
			})
			if err == nil {
				m = updated.Meta
			}
		}
		if thumbMissing {
			if err := frameAt(v.VideoFile(), v.ThumbFile(), m.Duration*0.2, isHDR(p.Transfer)); err != nil {
				log.Printf("library: thumbnail %s: %v", v.Path, err)
			}
			l.refreshed(v.ID)
		}
		l.maybeTranscode(v.ID, m)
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
	c := *v
	c.Transcode = l.transcodeStatus(id)
	return c, true
}

// Wait blocks until background processing is done (used by `mitube scan`).
func (l *Library) Wait() { l.pending.Wait() }
