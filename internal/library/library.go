// Package library treats a plain folder tree as the source of truth; the
// in-memory index is disposable and rebuilt from disk on every start.
//
// Every video lives in its own folder:
//
//	library/2025/2025-07-14_crete-beach/
//	    video.mp4    the original, never modified
//	    meta.json    human-readable metadata (title, description, date, tags…)
//	    history.json who changed the details, when, and from what
//	    thumb.jpg    poster image (generated if missing)
//	    web.mp4      browser-friendly copy, only when the original won't play
//	                 everywhere (e.g. iPhone HEVC); can always be re-created
//	    lite.mp4     720p copy of bigger videos, for slow connections; same
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/calendar"
	"mitube/internal/jobs"
)

const (
	MetaFile       = "meta.json"
	ThumbFile      = "thumb.jpg"
	StoryboardFile = "storyboard.jpg"
	WebFile        = "web.mp4"
	LiteFile       = "lite.mp4"
	// The faces found in the video, and their pictures side by side.
	FacesFile  = "faces.json"
	FacesImage = "faces.jpg"
	// Who changed the video's details, when, and from what.
	HistoryFile = "history.json"
)

// The library's job queues, by name.
const (
	ProbeQueue      = "probe" // reading each file, and making thumbnails
	WebCopyQueue    = "web copy"
	SmallCopyQueue  = "small copy"
	StoryboardQueue = "storyboard"
	ChecksumQueue   = "checksum" // taking the originals' checksums, and checking them
)

var videoExts = map[string]bool{".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true,
	".avi": true, ".3gp": true, ".mts": true, ".m2ts": true, ".wmv": true, ".mpg": true, ".mpeg": true}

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
	metaMu   sync.Mutex                // one UpdateMeta at a time, without holding mu while it writes
	touched  map[string]bool           // changed since the running scan began; nil between scans
	loaded   chan struct{}             // closed once the first scan has finished
	watcher  Watcher                   // guarded by mu

	jobs        *jobs.Scheduler
	probes      *jobs.Queue
	webCopies   *jobs.Queue
	lites       *jobs.Queue
	storyboards *jobs.Queue
	checksums   *jobs.Queue

	foldersMu sync.Mutex
	folders   map[string]folder // as FoldersChanged last saw them

	// One change to a video's subtitles file at a time, from reading it to
	// naming it in meta.json.
	subtitlesMu sync.Mutex

	uploading  sync.Map // upload IDs with a chunk in flight
	uploadSums sync.Map // upload ID → *runningSum
	importing  sync.Map // source video IDs being copied into the library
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
	l := &Library{Root: abs, opt: opt, byID: map[string]*Video{}, held: map[string]*Video{}, jobs: jobs.NewScheduler(),
		loaded: make(chan struct{})}
	l.probes = l.jobs.New(ProbeQueue, jobs.Light, l.probeJob)
	l.webCopies = l.jobs.New(WebCopyQueue, jobs.Heavy, l.makeWebCopyJob)
	l.lites = l.jobs.New(SmallCopyQueue, jobs.Heavy, l.makeLiteJob)
	l.storyboards = l.jobs.New(StoryboardQueue, jobs.Heavy, l.makeStoryboardJob)
	// Reading a file takes little CPU, and is done at a low priority for the
	// disk: in a heavy slot, it would wait for hours of copies, or hold them up.
	l.checksums = l.jobs.New(ChecksumQueue, jobs.Light, l.checksumJob)
	return l, nil
}

// Jobs schedules the library's work, and the work others do on its videos.
func (l *Library) Jobs() *jobs.Scheduler { return l.jobs }

// Watcher hears of changes to the index. It's told under the library's
// lock, so it must return quickly and not call the library.
type Watcher interface {
	LibraryChanged()        // videos added or removed, or the library read again
	VideoChanged(id string) // a video's details or files
}

// Watch: one watcher at a time.
func (l *Library) Watch(w Watcher) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.watcher = w
}

// libraryChanged: caller holds l.mu.
func (l *Library) libraryChanged() {
	if l.watcher != nil {
		l.watcher.LibraryChanged()
	}
}

// videoChanged: caller holds l.mu.
func (l *Library) videoChanged(id string) {
	if l.watcher != nil {
		l.watcher.VideoChanged(id)
	}
}

// Scan writes a meta.json into folders that lack one. Until the first scan
// finishes the library looks empty; later scans keep serving the old index
// until the new one is ready.
func (l *Library) Scan() error {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	defer l.markLoaded()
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
	l.libraryChanged()
	l.mu.Unlock()
	for _, v := range found.videos {
		l.enqueue(v, jobs.PriorityUpkeep)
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

func (l *Library) Loading() bool {
	select {
	case <-l.loaded:
		return false
	default:
		return true
	}
}

// Loaded is closed once the first scan has finished.
func (l *Library) Loaded() <-chan struct{} { return l.loaded }

// markLoaded: caller holds scanMu.
func (l *Library) markLoaded() {
	if l.Loading() {
		close(l.loaded)
	}
}

type scanResult struct {
	videos  []*Video
	loose   []Loose
	sources []Source
}

func newestFirst(a, b *Video) int {
	if c := strings.Compare(dateStart(b.Date), dateStart(a.Date)); c != 0 {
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
		if isVideoFile(e) {
			out = append(out, e.Name())
		}
	}
	return out
}

func isVideoFile(e os.DirEntry) bool {
	return !e.IsDir() && e.Name() != WebFile && e.Name() != LiteFile && videoExts[strings.ToLower(filepath.Ext(e.Name()))]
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
		l.nameNew(v, fi.ModTime())
		m = v.Meta
		if err := writeMeta(dir, &m); err != nil {
			return nil, err
		}
	} else if v.redate() {
		m = v.Meta
		if err := writeMeta(dir, &m); err != nil {
			log.Printf("library: %s: the date read from its name is kept only until a restart: %v", dir, err)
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
func (l *Library) nameNew(v *Video, modified time.Time) {
	names, folder := v.titleNames()
	v.Date, v.DateGuessed = nameDate(names, folder, modified)
	v.Title, v.AutoTitle = l.title(names, folder, v.filmed(), "")
	v.Added = time.Now().UTC().Format(time.RFC3339)
}

// redate gives a video whose date is only its file's age one read from its
// names, for a meta.json written before MiTube read months, years and year
// folders. A date someone set, or the camera's, is never guessed. A name
// with the guess itself is MiTube's: an upload's folder is named after it.
func (v *Video) redate() bool {
	if !v.DateGuessed {
		return false
	}
	names, folder := v.titleNames()
	date, guessed := nameDate(names, folder, time.Time{})
	if guessed || date == v.Date {
		return false
	}
	v.Date, v.DateGuessed = date, false
	return true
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
	v.refreshPictures()
	v.indexDetails()
	v.loadTranscript()
}

func (v *Video) refreshPictures() {
	v.Thumb = v.pictureURL(ThumbFile, "thumb")
	v.Storyboard = v.pictureURL(StoryboardFile, "storyboard")
}

// pictureURL is empty while there's no such file. Its version changes with
// the file, so browsers can cache it forever.
func (v *Video) pictureURL(file, route string) string {
	fi, err := os.Stat(filepath.Join(v.dir, file))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("/media/%s/%s?v=%d", url.PathEscape(v.ID), route, fi.ModTime().UnixMilli())
}

func writeMeta(dir string, m *Meta) error {
	return atomicfile.WriteJSON(filepath.Join(dir, MetaFile), m, 0o644)
}

// enqueue marks a video needing a web copy "queued" right away, so the UI
// never offers an unplayable original in the meantime.
func (l *Library) enqueue(v *Video, p jobs.Priority) {
	l.queueFiles(v.ID, v.Meta, p)
	if v.Decision == Hidden || v.Decision == Imported {
		return
	}
	if needsProbe(v.Meta) || v.Thumb == "" {
		queueUnlessFailed(l.probes, v.ID, p) // which fingerprints a new video once it's read
		return
	}
	l.fingerprintIfNew(v.ID, v.Meta)
}

// forgetFailures: work that failed on a video gone is tried on a new one
// given its name.
func (l *Library) forgetFailures(id string) {
	for _, q := range []*jobs.Queue{l.probes, l.webCopies, l.lites, l.storyboards, l.checksums} {
		q.Forget(id)
	}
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
	l.storyboards.Wait()
	l.checksums.Wait()
}
