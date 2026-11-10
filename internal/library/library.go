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
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/calendar"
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
	AutoTitle   bool     `json:"autoTitle,omitempty"`  // made up by MiTube (titles.go); it may improve it
	TitleModel  string   `json:"titleModel,omitempty"` // the AI model that wrote the title and description
	Description string   `json:"description,omitempty"`
	Date        string   `json:"date"`                  // YYYY-MM-DD, when it was filmed
	DateGuessed bool     `json:"dateGuessed,omitempty"` // Date is only the file's age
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
	Web          string  `json:"web,omitempty"`       // browser-friendly copy, if one was made
	Subtitles    string  `json:"subtitles,omitempty"` // WebVTT file, e.g. "video.es.vtt" (subtitles.go)
	Added        string  `json:"added,omitempty"`     // RFC 3339, when it entered the library
	// Recorded by the camera, when it did: see metadata.go.
	Camera   string `json:"camera,omitempty"`   // "Apple iPhone 15 Pro"
	Place    string `json:"place,omitempty"`    // nearest town: "Chaniá, Greece"
	Location string `json:"location,omitempty"` // GPS position, ISO 6709
	Probed   int    `json:"probed,omitempty"`   // MiTube's file-reading version (re-read when it learns more)
	// Videos from a source (see sources.go): its name, and the admin's
	// decision: "" (none yet), published, hidden or imported.
	Source   string `json:"source,omitempty"`
	Decision string `json:"decision,omitempty"`
}

type Video struct {
	ID   string `json:"id"`   // folder name, unique across the library
	Path string `json:"path"` // folder path relative to the library root
	Meta
	Size  int64  `json:"size"`
	Thumb string `json:"thumb,omitempty"` // URL, empty if no thumbnail yet
	// Transcode reports progress while a web copy is being made.
	Transcode  *TranscodeStatus `json:"transcode,omitempty"`
	Captions   bool             `json:"captions,omitempty"` // the subtitles have words in them
	transcript string           // the subtitles' text, for search
	dir        string           // the video's folder; for source videos, its folder in data/sources
	file       string           // source videos: the video file, outside the library
}

func (v *Video) Dir() string { return v.dir }

func (v *Video) VideoFile() string {
	if v.file != "" {
		return v.file
	}
	return filepath.Join(v.dir, v.Video)
}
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
	// Sources is the folder whose subfolders are read-only sources, and
	// Data where MiTube keeps its files for their videos. Both optional.
	Sources, Data string
	// Language for generated titles and occasion names: en, es, ca, it,
	// fr, de or pt (see calendar.Languages). Default en.
	Language string
}

type Library struct {
	Root string
	opt  Options

	// The index: rebuilt from disk by Scan.
	mu       sync.RWMutex
	videos   []*Video // sorted newest first
	byID     map[string]*Video
	loose    []Loose
	held     map[string]*Video // source videos not shown: waiting, filtered out or hidden
	sources  []Source
	settings map[string]SourceSettings // per source
	scanMu   sync.Mutex                // one scan at a time
	scanned  atomic.Bool               // the first scan has finished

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
	if !slices.Contains(calendar.Languages, opt.Language) {
		opt.Language = "en"
	}
	l := &Library{Root: abs, opt: opt, byID: map[string]*Video{}, held: map[string]*Video{}, work: make(chan *Video, 4096),
		tq: make(chan string, 4096), tstatus: map[string]*TranscodeStatus{}}
	go l.worker()
	go l.transcoder()
	return l, nil
}

// Scan walks the library and rebuilds the index. Folders without a
// meta.json get one; missing probe data and thumbnails are queued. Until
// the first scan finishes the library looks empty (see Loading); later
// scans keep serving the old index until the new one is ready.
func (l *Library) Scan() error {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	defer l.scanned.Store(true)
	start := time.Now()
	var found scanResult
	if err := l.walk(l.Root, &found); err != nil {
		return err
	}
	settings := l.sourceSettings()
	found.sources = l.walkSources(settings, &found)
	sortVideos(found.videos)
	byID := make(map[string]*Video, len(found.videos))
	held := map[string]*Video{}
	var shown []*Video
	for _, v := range found.videos {
		prev := byID[v.ID]
		if prev == nil {
			prev = held[v.ID]
		}
		if prev != nil {
			log.Printf("library: skipping %s: its name is already used by %s", v.Path, prev.Path)
			continue
		}
		if placeOf(v, settings) == inLibrary {
			byID[v.ID] = v
			shown = append(shown, v)
		} else {
			held[v.ID] = v
		}
	}
	l.mu.Lock()
	l.videos, l.byID, l.held, l.loose, l.sources, l.settings = shown, byID, held, found.loose, found.sources, settings
	l.mu.Unlock()
	for _, v := range found.videos {
		l.enqueue(v)
	}
	log.Printf("library: indexed %d videos (%d more from sources not shown) in %s",
		len(shown), len(held), time.Since(start).Round(time.Millisecond))
	return nil
}

// Language generated titles and occasions are written in (Options.Language).
func (l *Library) Language() string { return l.opt.Language }

// Loading reports that the first scan hasn't finished yet.
func (l *Library) Loading() bool { return !l.scanned.Load() }

type scanResult struct {
	videos  []*Video
	loose   []Loose
	sources []Source
}

// newestFirst orders by filming date, newest first, then by folder name.
func newestFirst(a, b *Video) int {
	if c := strings.Compare(b.Date, a.Date); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func sortVideos(vs []*Video) { slices.SortStableFunc(vs, newestFirst) }

// show adds v to the shown videos, in order. Caller holds l.mu.
func (l *Library) show(v *Video) {
	i, _ := slices.BinarySearchFunc(l.videos, v, newestFirst)
	l.videos = slices.Insert(l.videos, i, v)
	l.byID[v.ID] = v
}

// unshow removes v from the shown videos. Caller holds l.mu.
func (l *Library) unshow(v *Video) {
	l.videos = slices.DeleteFunc(l.videos, func(x *Video) bool { return x == v })
	delete(l.byID, v.ID)
}

// lookup finds a video whether it's shown or held. Caller holds l.mu.
func (l *Library) lookup(id string) *Video {
	if v, ok := l.byID[id]; ok {
		return v
	}
	return l.held[id]
}

func (l *Library) walk(dir string, out *scanResult) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	v, err := l.load(dir, entries)
	switch {
	case errors.Is(err, errLoose):
		rel, _ := filepath.Rel(l.Root, dir)
		out.loose = append(out.loose, Loose{Path: filepath.ToSlash(rel), Videos: len(videoFiles(entries))})
	case err != nil:
		log.Printf("library: %s: %v", dir, err)
	case v != nil:
		out.videos = append(out.videos, v)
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

// videoFiles lists the videos in a folder, leaving out MiTube's web copy.
func videoFiles(entries []os.DirEntry) []string {
	var out []string
	for _, e := range entries {
		if !e.IsDir() && e.Name() != WebFile && videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
			out = append(out, e.Name())
		}
	}
	return out
}

// load returns the video in dir, nil if dir is not a video folder, or
// errLoose if it holds videos that need folders of their own.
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
		files := videoFiles(entries)
		switch {
		case hasMeta && len(files) == 0:
			return nil, fmt.Errorf("%s has no video file", MetaFile)
		case len(files) == 0:
			return nil, nil
		case dir == l.Root || len(files) > 1 && !hasMeta:
			return nil, errLoose
		}
		m.Video = files[0]
	}
	fi, err := os.Stat(filepath.Join(dir, m.Video))
	if err != nil {
		return nil, err
	}

	name := filepath.Base(dir)
	rel, _ := filepath.Rel(l.Root, dir)
	v := &Video{ID: name, Path: filepath.ToSlash(rel), Meta: m, Size: fi.Size(), dir: dir}
	if !hasMeta {
		m.Date, m.DateGuessed = nameDate(name, fi.ModTime())
		names, folder := v.titleNames()
		m.Title, m.AutoTitle = l.title(names, folder, m.filmed(), "")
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
	v.Meta = m
	v.refreshThumb()
	v.loadTranscript()
	return v, nil
}

func (v *Video) refreshThumb() {
	if fi, err := os.Stat(v.ThumbFile()); err == nil {
		// The version in the URL changes with the file, so browsers can cache it forever.
		v.Thumb = fmt.Sprintf("/media/%s/thumb?v=%d", url.PathEscape(v.ID), fi.ModTime().UnixMilli())
	}
}

// nameDateRe finds a date in a name: "2025-07-14_crete", but also what
// phones write: "VID_20250714_101500", "PXL_20250714…", "20250714_101500",
// "WhatsApp Video 2025-07-14 at 10.15.00".
var nameDateRe = regexp.MustCompile(`(?:^|\D)((?:19|20)\d\d)[-_.]?(0[1-9]|1[0-2])[-_.]?(0[1-9]|[12]\d|3[01])(?:\D|$)`)

// nameDate is the date in a name, or else the fallback's, with guessed true.
func nameDate(name string, fallback time.Time) (date string, guessed bool) {
	if m := nameDateRe.FindStringSubmatch(name); m != nil {
		if t, err := time.Parse(time.DateOnly, m[1]+"-"+m[2]+"-"+m[3]); err == nil && plausible(t) != "" {
			return m[1] + "-" + m[2] + "-" + m[3], false
		}
	}
	return fallback.Format(time.DateOnly), true
}

func writeMeta(dir string, m *Meta) error {
	return atomicfile.WriteJSON(filepath.Join(dir, MetaFile), m, 0o644)
}

// enqueue schedules background work (probe, thumbnail, web copy) if needed.
// A video needing a web copy is marked "queued" right away, so the UI never
// offers an unplayable original in the meantime.
func (l *Library) enqueue(v *Video) {
	l.maybeTranscode(v.ID, v.Meta)
	if v.Decision == Hidden || v.Decision == Imported {
		return
	}
	if needsProbe(v.Meta) || v.Thumb == "" {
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
		} else if needsProbe(m) {
			updated, err := l.UpdateMeta(v.ID, func(mm *Meta) error {
				applyProbe(mm, p)
				l.refineTitle(v, mm)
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

func (m Meta) filmed() string {
	if m.DateGuessed {
		return ""
	}
	return m.Date
}

func needsProbe(m Meta) bool { return m.Duration == 0 || m.VideoCodec == "" || m.Probed < probeVersion }

// applyProbe stores what probing found. The camera's filming date only
// replaces a guessed one; what someone wrote is never overwritten.
func applyProbe(m *Meta, p probeResult) {
	if m.DateGuessed && p.Date != "" {
		m.Date, m.DateGuessed = p.Date, false
	}
	m.Duration, m.Width, m.Height = p.Duration, p.Width, p.Height
	m.VideoCodec, m.AudioCodec = p.VideoCodec, p.AudioCodec
	m.Camera, m.Location = cmp.Or(m.Camera, p.Camera), cmp.Or(m.Location, p.Location)
	m.Place = cmp.Or(m.Place, p.Place)
	m.Probed = probeVersion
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
