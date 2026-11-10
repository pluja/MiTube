package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/usererr"
)

// Sources are folders MiTube reads but never writes: a NAS share, a USB
// disk, a video editor's export folder. Every subfolder of the sources
// folder (Options.Sources; /sources in the container) is one source, named
// after it, so adding one is just mounting it there.
//
// Each video file in a source is one video, whatever the folder layout.
// MiTube keeps its own files for it (meta.json, thumbnail, web copy,
// comments) in data/sources/<video id>/. A source either shows its videos
// right away, or (the default) holds new ones in the admin's Inbox until
// they're published, hidden or imported into the library.

// Decisions an admin makes about a source video.
const (
	Published = "published"
	Hidden    = "hidden"
	Imported  = "imported" // copied into the library; the copy is the video now
)

// SourceSettings are what an admin chooses per source.
type SourceSettings struct {
	Auto       bool     `json:"auto,omitempty"`       // show new videos without review
	MinSeconds float64  `json:"minSeconds,omitempty"` // ignore shorter videos
	Folders    []string `json:"folders,omitempty"`    // only these subfolders (empty: all)
}

// Source is a source as the admin sees it.
type Source struct {
	Name string `json:"name"`
	SourceSettings
	Missing bool `json:"missing"` // folder gone or empty: a disk not mounted?
	Shown   int  `json:"shown"`   // videos in the library
	Waiting int  `json:"waiting"` // videos in the Inbox
}

const sourcesFile = "sources.json"

func (l *Library) sidecarDir() string { return filepath.Join(l.opt.Data, "sources") }

// sourceSettings reads data/sources.json (name → settings).
func (l *Library) sourceSettings() map[string]SourceSettings {
	out := map[string]SourceSettings{}
	if l.opt.Data == "" {
		return out
	}
	if b, err := os.ReadFile(filepath.Join(l.opt.Data, sourcesFile)); err == nil {
		if err := json.Unmarshal(b, &out); err != nil {
			log.Printf("library: %s: %v", sourcesFile, err)
		}
	}
	return out
}

// SetSource saves a source's settings and rescans.
func (l *Library) SetSource(name string, s SourceSettings) error {
	if !slices.ContainsFunc(l.Sources(), func(x Source) bool { return x.Name == name }) {
		return usererr.NotFound("No source with that name.")
	}
	s.MinSeconds = max(0, s.MinSeconds)
	for i, f := range s.Folders { // relative, and no way out of the source
		s.Folders[i] = filepath.ToSlash(filepath.Clean("/" + strings.TrimSpace(f)))[1:]
	}
	s.Folders = slices.DeleteFunc(s.Folders, func(f string) bool { return f == "" })
	all := l.sourceSettings()
	all[name] = s
	if err := atomicfile.WriteJSON(filepath.Join(l.opt.Data, sourcesFile), all, 0o644); err != nil {
		return err
	}
	return l.Scan()
}

// Sources lists the sources found by the last scan, with their counts.
func (l *Library) Sources() []Source {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := slices.Clone(l.sources)
	index := map[string]int{}
	for i, s := range out {
		index[s.Name] = i
	}
	for _, v := range l.videos {
		if i, ok := index[v.Source]; ok {
			out[i].Shown++
		}
	}
	for _, v := range l.held {
		if i, ok := index[v.Source]; ok && placeOf(v, l.settings) == inInbox {
			out[i].Waiting++
		}
	}
	return out
}

type place int

const (
	inLibrary place = iota
	inInbox
	aside // not probed yet, too short, hidden or imported
)

func placeOf(v *Video, settings map[string]SourceSettings) place {
	if v.Source == "" {
		return inLibrary
	}
	s := settings[v.Source]
	switch {
	case v.Decision == Published:
		return inLibrary
	case v.Decision != "", v.Duration == 0, v.Duration < s.MinSeconds:
		return aside
	case s.Auto:
		return inLibrary
	}
	return inInbox
}

// place puts v where it belongs, shown or held, and reports whether it's
// shown. Caller holds l.mu and has unshown v if it was shown.
func (l *Library) place(v *Video) bool {
	delete(l.held, v.ID)
	if placeOf(v, l.settings) == inLibrary {
		l.show(v)
		return true
	}
	l.held[v.ID] = v
	return false
}

// walkSources indexes every source's video files into found and returns
// the sources (including ones that are configured but gone).
func (l *Library) walkSources(settings map[string]SourceSettings, found *scanResult) []Source {
	var sources []Source
	if l.opt.Sources != "" && l.opt.Data != "" {
		entries, _ := os.ReadDir(l.opt.Sources)
		for _, e := range entries {
			if !e.IsDir() && e.Type()&os.ModeSymlink == 0 || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			src := Source{Name: e.Name(), SourceSettings: settings[e.Name()]}
			root, err := filepath.EvalSymlinks(filepath.Join(l.opt.Sources, e.Name()))
			if err != nil {
				root = filepath.Join(l.opt.Sources, e.Name())
			}
			folders := src.Folders
			if len(folders) == 0 {
				folders = []string{""}
			}
			n := len(found.videos)
			for _, sub := range folders {
				l.walkSource(src.Name, root, filepath.FromSlash(sub), found)
			}
			if inside, _ := os.ReadDir(root); len(inside) == 0 {
				src.Missing = true
			}
			log.Printf("library: source %q: %d videos", src.Name, len(found.videos)-n)
			sources = append(sources, src)
		}
	}
	for name, s := range settings {
		if !slices.ContainsFunc(sources, func(x Source) bool { return x.Name == name }) {
			sources = append(sources, Source{Name: name, SourceSettings: s, Missing: true})
		}
	}
	slices.SortFunc(sources, func(a, b Source) int { return strings.Compare(a.Name, b.Name) })
	return sources
}

func (l *Library) walkSource(source, root, sub string, found *scanResult) {
	filepath.WalkDir(filepath.Join(root, sub), func(path string, d os.DirEntry, err error) error {
		switch {
		case err != nil:
			log.Printf("library: source %s: %v", source, err)
			return nil
		case strings.HasPrefix(d.Name(), ".") && path != root:
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case d.IsDir() || !videoExts[strings.ToLower(filepath.Ext(d.Name()))]:
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		v, err := l.loadSourceVideo(source, root, rel)
		if err != nil {
			log.Printf("library: source %s: %s: %v", source, rel, err)
			return nil
		}
		found.videos = append(found.videos, v)
		return nil
	})
}

// sourceID names a source video: readable, and stable as long as the
// file keeps its place ("old-nas_img-4821_3fa9c2").
func sourceID(source, rel string) string {
	h := sha256.Sum256([]byte(source + "/" + filepath.ToSlash(rel)))
	stem := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	return Slug(source) + "_" + Slug(stem) + "_" + hex.EncodeToString(h[:3])
}

func (l *Library) loadSourceVideo(source, root, rel string) (*Video, error) {
	file := filepath.Join(root, rel)
	fi, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	id := sourceID(source, rel)
	dir := filepath.Join(l.sidecarDir(), id)
	var m Meta
	guessed := false
	b, err := os.ReadFile(filepath.Join(dir, MetaFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
		m.Source, m.Video = source, filepath.ToSlash(rel)
		m.Date, guessed = nameDate(filepath.Base(rel), fi.ModTime())
		names, folder := (&Video{Meta: m, file: file}).titleNames()
		m.Title, m.AutoTitle = l.title(names, folder, m.Date, "")
		m.Added = time.Now().UTC().Format(time.RFC3339)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		if err := writeMeta(dir, &m); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	m.Source, m.Video = source, filepath.ToSlash(rel)
	if m.Web != "" {
		if _, err := os.Stat(filepath.Join(dir, m.Web)); err != nil {
			m.Web = ""
		}
	}
	v := &Video{ID: id, Path: source + "/" + filepath.ToSlash(rel), Meta: m, Size: fi.Size(), dir: dir, file: file, dateGuessed: guessed}
	v.refreshThumb()
	v.loadTranscript()
	return v, nil
}

// Decide records an admin's decision about a source video: Published,
// Hidden, or "" to put a hidden one back up for review.
func (l *Library) Decide(id, decision string) error {
	if decision != Published && decision != Hidden && decision != "" {
		return usererr.Error("Unknown decision.")
	}
	l.mu.RLock()
	v := l.lookup(id)
	l.mu.RUnlock()
	if v == nil || v.Source == "" {
		return ErrNotFound
	}
	_, err := l.UpdateMeta(id, func(m *Meta) error { m.Decision = decision; return nil })
	return err
}

// Inbox lists source videos waiting for review (or, with hidden, the
// hidden ones), newest first.
func (l *Library) Inbox(hidden bool, offset, limit int) (items []Video, total int) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var all []*Video
	for _, v := range l.held {
		if hidden && v.Decision == Hidden || !hidden && placeOf(v, l.settings) == inInbox {
			all = append(all, v)
		}
	}
	sortVideos(all)
	total = len(all)
	all = all[min(offset, total):]
	for _, v := range all[:min(limit, len(all))] {
		items = append(items, *v)
	}
	return items, total
}

// Held returns a source video that isn't shown (for the admin's preview).
func (l *Library) Held(id string) (Video, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	v, ok := l.held[id]
	if !ok {
		return Video{}, false
	}
	return *v, true
}

// Import copies a source video into the library as an ordinary video
// folder, bringing its details, thumbnail, web copy and subtitles along (comments are
// the caller's to move). The source file stays where it is; MiTube shows
// the copy from now on.
func (l *Library) Import(id string) (Video, error) {
	l.mu.RLock()
	src := l.lookup(id)
	var v Video
	if src != nil {
		v = *src
	}
	l.mu.RUnlock()
	if src == nil || v.Source == "" || v.Decision == Imported {
		return Video{}, ErrNotFound
	}
	if err := os.MkdirAll(l.uploadDir(), 0o755); err != nil {
		return Video{}, err
	}
	tmp := filepath.Join(l.uploadDir(), "import-"+v.ID+filepath.Ext(v.Video))
	if err := copyFile(v.VideoFile(), tmp); err != nil {
		os.Remove(tmp)
		return Video{}, err
	}
	d := Details{Title: v.Title, Description: v.Description, Date: v.Date, Tags: v.Tags, People: v.People, Downloadable: v.Downloadable}
	got, err := l.placeVideo(tmp, "", filepath.Base(v.Video), filepath.Base(v.Video), d, false)
	if err != nil {
		os.Remove(tmp)
		return Video{}, err
	}
	// Bring along what MiTube made for it.
	copyFile(v.ThumbFile(), got.ThumbFile())
	move := func(name string) bool { // the file keeps its name (the video's does too)
		return name != "" && os.Rename(filepath.Join(v.dir, name), filepath.Join(got.Dir(), name)) == nil
	}
	webMoved, subsMoved := move(v.Web), move(v.Subtitles)
	l.UpdateMeta(got.ID, func(m *Meta) error {
		m.AutoTitle = v.AutoTitle
		if webMoved {
			m.Web = v.Web
		}
		if subsMoved {
			m.Subtitles = v.Subtitles
		}
		return nil
	})
	l.UpdateMeta(v.ID, func(m *Meta) error { m.Decision, m.Web, m.Subtitles = Imported, "", ""; return nil })
	return l.refreshed(got.ID)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
