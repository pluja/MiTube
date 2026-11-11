// Package library treats a plain folder tree as the source of truth; the
// in-memory index is disposable and rebuilt from disk on every start.
//
// Every video lives in its own folder:
//
//	library/2025/2025-07-14_crete-beach/
//	    video.mp4    the original, never modified
//	    meta.json    human-readable metadata (title, description, date, tags…)
//	    thumb.jpg    poster image (generated if missing)
//	    web.mp4      browser-friendly copy, only when the original won't play
//	                 everywhere (e.g. iPhone HEVC); can always be re-created
//	    lite.mp4     720p copy of bigger videos, for slow connections; same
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
	"mitube/internal/jobs"
)

const (
	MetaFile  = "meta.json"
	ThumbFile = "thumb.jpg"
	WebFile   = "web.mp4"
	LiteFile  = "lite.mp4"
	// The faces found in the video, and their pictures side by side.
	FacesFile  = "faces.json"
	FacesImage = "faces.jpg"
)

var videoExts = map[string]bool{".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true,
	".avi": true, ".3gp": true, ".mts": true, ".m2ts": true, ".wmv": true, ".mpg": true, ".mpeg": true}

// Meta is exactly what is stored in meta.json. Keep it boring and stable:
// it must remain readable decades from now without this app.
type Meta struct {
	Title       string   `json:"title"`
	AutoTitle   bool     `json:"autoTitle,omitempty"`  // made up by MiTube, which may still improve it
	TitleModel  string   `json:"titleModel,omitempty"` // the AI model that wrote the title and description
	Description string   `json:"description,omitempty"`
	Date        string   `json:"date"`                  // YYYY-MM-DD, when it was filmed
	DateGuessed bool     `json:"dateGuessed,omitempty"` // Date is only the file's age
	Tags        []string `json:"tags,omitempty"`
	People      []string `json:"people,omitempty"`  // who is in it
	Authors     []string `json:"authors,omitempty"` // who filmed or edited it
	// Downloadable lets family members download the original (admins always can).
	Downloadable bool    `json:"downloadable,omitempty"`
	Video        string  `json:"video"` // file name inside the folder
	Duration     float64 `json:"duration,omitempty"`
	Width        int     `json:"width,omitempty"`
	Height       int     `json:"height,omitempty"`
	VideoCodec   string  `json:"videoCodec,omitempty"`
	AudioCodec   string  `json:"audioCodec,omitempty"`
	Web          string  `json:"web,omitempty"`       // browser-friendly copy, if one was made
	Lite         string  `json:"lite,omitempty"`      // smaller copy for slow connections, if one was made
	Subtitles    string  `json:"subtitles,omitempty"` // WebVTT file, e.g. "video.es.vtt"
	Added        string  `json:"added,omitempty"`     // RFC 3339, when it entered the library
	// Recorded by the camera, if it did.
	Camera   string `json:"camera,omitempty"`   // "Apple iPhone 15 Pro"
	Place    string `json:"place,omitempty"`    // town filmed in: "Chaniá, Greece"
	Location string `json:"location,omitempty"` // GPS position, ISO 6709
	Probed   int    `json:"probed,omitempty"`   // MiTube's file-reading version (re-read when it learns more)
	// Source videos only: the source's name, and the admin's decision:
	// "" (none yet), published, hidden or imported.
	Source   string `json:"source,omitempty"`
	Decision string `json:"decision,omitempty"`
}

type Video struct {
	ID   string `json:"id"`   // folder name, unique across the library
	Path string `json:"path"` // folder path relative to the library root
	Meta
	Size  int64  `json:"size"`
	Thumb string `json:"thumb,omitempty"` // URL, empty if no thumbnail yet
	// Transcode is nil unless a web copy is queued, in progress or failed.
	Transcode  *jobs.Status `json:"transcode,omitempty"`
	Captions   bool         `json:"captions,omitempty"` // the subtitles have words in them
	transcript string       // the subtitles' plain text
	dir        string       // the video's folder; for source videos, its folder in data/sources
	file       string       // source videos: the video file, outside the library
}

func (v *Video) Dir() string { return v.dir }

func (v *Video) VideoFile() string {
	if v.file != "" {
		return v.file
	}
	return filepath.Join(v.dir, v.Video)
}
func (v *Video) ThumbFile() string { return filepath.Join(v.dir, ThumbFile) }

func (v *Video) LiteFile() string { return filepath.Join(v.dir, v.Lite) }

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
	// Language for generated titles and occasion names: one of
	// calendar.Languages, default en.
	Language string
}

type Library struct {
	Root string
	opt  Options

	// The index, rebuilt from disk by Scan.
	mu       sync.RWMutex
	videos   []*Video // sorted newest first
	byID     map[string]*Video
	loose    []Loose
	held     map[string]*Video // source videos not shown: waiting, filtered out or hidden
	sources  []Source
	settings map[string]SourceSettings // by source name
	scanMu   sync.Mutex                // one scan at a time
	touched  map[string]bool           // changed since the running scan began; nil between scans
	scanned  atomic.Bool               // the first scan has finished

	probes    *jobs.Queue // reading each file, and making thumbnails
	webCopies *jobs.Queue
	lites     *jobs.Queue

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
	l := &Library{Root: abs, opt: opt, byID: map[string]*Video{}, held: map[string]*Video{}}
	l.probes = jobs.New("probe", l.probeJob)
	l.webCopies = jobs.New("web copy", l.makeWebCopyJob)
	l.lites = jobs.New("small copy", l.makeLiteJob)
	return l, nil
}

// Scan writes a meta.json into folders that lack one. Until the first scan
// finishes the library looks empty; later scans keep serving the old index
// until the new one is ready.
func (l *Library) Scan() error {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	defer l.scanned.Store(true)
	start := time.Now()
	l.mu.Lock()
	l.touched = map[string]bool{}
	l.mu.Unlock()
	var found scanResult
	if err := l.walk(l.Root, &found); err != nil {
		l.mu.Lock()
		l.touched = nil
		l.mu.Unlock()
		return err
	}
	settings := l.sourceSettings()
	found.sources = l.walkSources(settings, &found)

	l.mu.Lock()
	found.videos = l.keepChanges(found.videos)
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
	l.videos, l.byID, l.held, l.loose, l.sources, l.settings = shown, byID, held, found.loose, found.sources, settings
	l.touched = nil
	l.mu.Unlock()
	for _, v := range found.videos {
		l.enqueue(v)
	}
	log.Printf("library: indexed %d videos (%d more from sources not shown) in %s",
		len(shown), len(held), time.Since(start).Round(time.Millisecond))
	return nil
}

// keepChanges swaps in the live version of videos edited, added or removed
// while the walk was reading the disk: what it read of them is older.
// Caller holds l.mu.
func (l *Library) keepChanges(read []*Video) []*Video {
	if len(l.touched) == 0 {
		return read
	}
	out := slices.DeleteFunc(read, func(v *Video) bool { return l.touched[v.ID] })
	for id := range l.touched {
		if v := l.lookup(id); v != nil {
			out = append(out, v)
		}
	}
	return out
}

func (l *Library) Language() string { return l.opt.Language }

func (l *Library) Loading() bool { return !l.scanned.Load() }

type scanResult struct {
	videos  []*Video
	loose   []Loose
	sources []Source
}

func newestFirst(a, b *Video) int {
	if c := strings.Compare(b.Date, a.Date); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func sortVideos(vs []*Video) { slices.SortStableFunc(vs, newestFirst) }

// show: caller holds l.mu.
func (l *Library) show(v *Video) {
	i, _ := slices.BinarySearchFunc(l.videos, v, newestFirst)
	l.videos = slices.Insert(l.videos, i, v)
	l.byID[v.ID] = v
}

// unshow: caller holds l.mu.
func (l *Library) unshow(v *Video) {
	l.videos = slices.DeleteFunc(l.videos, func(x *Video) bool { return x == v })
	delete(l.byID, v.ID)
}

// touch tells a running scan that the video changed. Caller holds l.mu.
func (l *Library) touch(id string) {
	if l.touched != nil {
		l.touched[id] = true
	}
}

// lookup: caller holds l.mu.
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

func videoFiles(entries []os.DirEntry) []string {
	var out []string
	for _, e := range entries {
		if !e.IsDir() && e.Name() != WebFile && e.Name() != LiteFile && videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
			out = append(out, e.Name())
		}
	}
	return out
}

// hasVideoFolders: dir holds folders of videos already, so its one file left
// is something a split couldn't place, not a video of its own.
func hasVideoFolders(dir string, entries []os.DirEntry) bool {
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			return false
		}
		_, err := os.Stat(filepath.Join(dir, e.Name(), MetaFile))
		return err == nil
	})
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
		case dir == l.Root || !hasMeta && (len(files) > 1 || hasVideoFolders(dir, entries)):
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
		l.nameNew(v, name, fi.ModTime())
		m = v.Meta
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
	v.Meta = m
	v.finishLoad()
	return v, nil
}

// nameNew gives a video found without a meta.json a date and title made up
// from its name and file.
func (l *Library) nameNew(v *Video, name string, modified time.Time) {
	v.Date, v.DateGuessed = nameDate(name, modified)
	names, folder := v.titleNames()
	v.Title, v.AutoTitle = l.title(names, folder, v.filmed(), "")
	v.Added = time.Now().UTC().Format(time.RFC3339)
}

// finishLoad ties up what a folder's files say: a copy that was deleted
// will be made again if needed, and the thumbnail and subtitles are read.
func (v *Video) finishLoad() {
	for _, copy := range []*string{&v.Web, &v.Lite} {
		if *copy == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(v.dir, *copy)); err != nil {
			*copy = ""
		}
	}
	v.refreshThumb()
	v.loadTranscript()
}

func (v *Video) refreshThumb() {
	if fi, err := os.Stat(v.ThumbFile()); err == nil {
		// The version in the URL changes with the file, so browsers can cache it forever.
		v.Thumb = fmt.Sprintf("/media/%s/thumb?v=%d", url.PathEscape(v.ID), fi.ModTime().UnixMilli())
	}
}

// nameDateRe matches dates the way people and phones put them in names:
// "2025-07-14_crete", "VID_20250714_101500", "PXL_20250714…",
// "20250714_101500", "WhatsApp Video 2025-07-14 at 10.15.00".
var nameDateRe = regexp.MustCompile(`(?:^|\D)((?:19|20)\d\d)[-_.]?(0[1-9]|1[0-2])[-_.]?(0[1-9]|[12]\d|3[01])(?:\D|$)`)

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

// enqueue marks a video needing a web copy "queued" right away, so the UI
// never offers an unplayable original in the meantime.
func (l *Library) enqueue(v *Video) {
	l.makeCopies(v.ID, v.Meta)
	if v.Decision == Hidden || v.Decision == Imported {
		return
	}
	if needsProbe(v.Meta) || v.Thumb == "" {
		l.probes.Add(v.ID)
	}
}

// probeJob only touches the fields it owns, through UpdateMeta, so it can't
// undo an edit or a finished web copy made meanwhile.
func (l *Library) probeJob(id string) (any, error) {
	v, ok := l.Find(id)
	if !ok {
		return nil, nil
	}
	p, err := probe(v.VideoFile())
	if err != nil {
		log.Printf("library: probe %s: %v", v.Path, err)
	} else if needsProbe(v.Meta) {
		if updated, err := l.UpdateMeta(id, func(m *Meta) error {
			applyProbe(m, p)
			l.refineTitle(&v, m)
			return nil
		}); err == nil {
			v = updated
		}
	}
	if v.Thumb == "" {
		// 20% in is usually past fade-ins and titles.
		if err := frameAt(v.VideoFile(), v.ThumbFile(), v.Duration*0.2, isHDR(p.Transfer)); err != nil {
			log.Printf("library: thumbnail %s: %v", v.Path, err)
		}
		l.refreshed(id)
	}
	l.makeCopies(id, v.Meta)
	return nil, nil
}

func (m Meta) filmed() string {
	if m.DateGuessed {
		return ""
	}
	return m.Date
}

func needsProbe(m Meta) bool { return m.Duration == 0 || m.VideoCodec == "" || m.Probed < probeVersion }

// applyProbe: the camera's filming date only replaces a guessed one; what
// someone wrote is never overwritten.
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

// Get is a copy of a shown video, safe to read while others edit it.
func (l *Library) Get(id string) (Video, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.copyOf(l.byID[id])
}

// Find is Get for held videos too: source videos waiting in the Inbox.
func (l *Library) Find(id string) (Video, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.copyOf(l.lookup(id))
}

// copyOf: caller holds l.mu.
func (l *Library) copyOf(v *Video) (Video, bool) {
	if v == nil {
		return Video{}, false
	}
	c := *v
	c.Transcode = l.transcodeStatus(v.ID)
	return c, true
}

// Wait covers probing and thumbnails only; web copies may still be pending.
func (l *Library) Wait() {
	l.probes.Wait() // which queue the copies
	l.webCopies.Wait()
	l.lites.Wait()
}
