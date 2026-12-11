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

	"mitube/internal/atomicfile"
	"mitube/internal/jobs"
	"mitube/internal/usererr"
)

// Sources are folders MiTube reads but never writes (a NAS share, a USB
// disk), so each video file in one is a video whatever the folder layout,
// and MiTube keeps its own files for it in data/sources/<video id>/.

// Decisions an admin makes about a source video.
const (
	Published = "published"
	Hidden    = "hidden"
	Imported  = "imported" // copied into the library; the copy is the video now
)

type SourceSettings struct {
	Auto       bool     `json:"auto,omitempty"`       // show new videos without review
	MinSeconds float64  `json:"minSeconds,omitempty"` // ignore shorter videos
	Folders    []string `json:"folders,omitempty"`    // only these subfolders (empty: all)
}

type Source struct {
	Name string `json:"name"`
	SourceSettings
	Missing bool `json:"missing"` // folder gone or empty: a disk not mounted?
	Shown   int  `json:"shown"`
	Waiting int  `json:"waiting"` // for review in the Inbox
}

const sourcesFile = "sources.json"

func (l *Library) sidecarDir() string { return filepath.Join(l.opt.Data, "sources") }

// sourceSettings is keyed by source name.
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

// place reports whether v ends up shown. Caller holds l.mu and has
// unshown v if it was shown.
func (l *Library) place(v *Video) bool {
	delete(l.held, v.ID)
	if placeOf(v, l.settings) == inLibrary {
		l.show(v)
		return true
	}
	l.held[v.ID] = v
	return false
}

// walkSources also returns sources that are configured but gone.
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
	b, err := os.ReadFile(filepath.Join(dir, MetaFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
		m.Source, m.Video = source, filepath.ToSlash(rel)
		fresh := &Video{Meta: m, file: file}
		l.nameNew(fresh, fi.ModTime())
		m = fresh.Meta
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
	v := &Video{ID: id, Path: source + "/" + filepath.ToSlash(rel), Meta: m, Size: fi.Size(), dir: dir, file: file}
	if v.redate() {
		if err := writeMeta(dir, &v.Meta); err != nil {
			log.Printf("library: %s: the date read from its name is kept only until a restart: %v", dir, err)
		}
	}
	v.finishLoad()
	return v, nil
}

// Decide with "" puts a hidden source video back up for review.
// Decide changes nothing unless every video is a source video.
func (l *Library) Decide(decision string, ids ...string) error {
	if decision != Published && decision != Hidden && decision != "" {
		return usererr.Error("Unknown decision.")
	}
	for _, id := range ids {
		if v, ok := l.Find(id); !ok || v.Source == "" {
			return ErrNotFound
		}
	}
	_, failed := l.UpdateMetas(ids, func(_ string, m *Meta) error { m.Decision = decision; return nil })
	for _, err := range failed { // a full disk fails them all alike
		return err
	}
	return nil
}

// Inbox lists source videos waiting for review or, with hidden, the
// hidden ones.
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

func (l *Library) Held(id string) (Video, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	v, ok := l.held[id]
	if !ok {
		return Video{}, false
	}
	return *v, true
}

// HeldVideos lists the source videos not shown: waiting, filtered out or
// hidden.
func (l *Library) HeldVideos() []Video {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Video, 0, len(l.held))
	for _, v := range l.held {
		out = append(out, *v)
	}
	return out
}

// Import copies a source video into the library, leaving the source file
// where it is. Comments are moved along by the caller.
func (l *Library) Import(id string) (Video, error) {
	if _, busy := l.importing.LoadOrStore(id, true); busy {
		return Video{}, usererr.Error("This video is already being imported.")
	}
	defer l.importing.Delete(id)
	v, err := l.importable(id)
	if err != nil {
		return Video{}, err
	}
	if err := os.MkdirAll(l.uploadDir(), 0o755); err != nil {
		return Video{}, err
	}
	tmp := filepath.Join(l.uploadDir(), "import-"+v.ID+filepath.Ext(v.Video))
	sum, err := copyFile(v.VideoFile(), tmp)
	if err == nil {
		// The copy takes a while, and the video may have been titled or
		// edited meanwhile: its details come along as they are now, as its
		// history.json and faces.json do.
		v, err = l.importable(id)
	}
	if err == nil && v.Checksum.SHA256 != "" && sum.SHA256 != v.Checksum.SHA256 {
		err = changedSince(v.Checksum) // a damaged file isn't one to archive
	}
	if err != nil {
		os.Remove(tmp)
		return Video{}, err
	}
	d := Details{Title: v.Title, Description: v.Description, Date: v.Date, Tags: v.Tags, People: v.People, Authors: v.Authors, Downloadable: v.Downloadable}
	file := filepath.Base(v.Video)
	// Everything the source has made comes along before the video is shown,
	// or the thumbnail and web copy would be made all over again.
	got, err := l.placeVideo(tmp, "", file, file, d, v.DateGuessed, func(dir string, m *Meta) error {
		m.AutoTitle, m.TitleModel, m.Checksum = v.AutoTitle, v.TitleModel, sum
		m.DescriptionModel = v.DescriptionModel
		if b, err := os.ReadFile(v.ThumbFile()); err == nil {
			atomicfile.Write(filepath.Join(dir, ThumbFile), b, 0o644)
		}
		move := func(name string) bool { // keeps the name, so Meta.Web, Lite and Subtitles stay valid
			return name != "" && atomicfile.Move(filepath.Join(v.dir, name), filepath.Join(dir, name)) == nil
		}
		if move(v.Web) {
			m.Web = v.Web
		}
		if move(v.Lite) {
			m.Lite = v.Lite
		}
		// The subtitles as they are now, which no fix changes while they move:
		// one saved meanwhile would stay behind with the source.
		l.subtitlesMu.Lock()
		defer l.subtitlesMu.Unlock()
		if now, _ := l.Find(v.ID); move(now.Subtitles) {
			m.Subtitles, m.SubtitlesEdited = now.Subtitles, now.SubtitlesEdited
		}
		move(FacesFile)
		move(FacesImage)
		move(StoryboardFile)
		move(HistoryFile)
		return nil
	}, jobs.PriorityWaiting)
	if err != nil {
		os.Remove(tmp)
		return Video{}, err
	}
	if _, err := l.UpdateMeta(v.ID, func(m *Meta) error {
		m.Decision, m.Web, m.Lite, m.Subtitles, m.SubtitlesEdited = Imported, "", "", "", false
		return nil
	}); err != nil {
		log.Printf("library: %s is imported, but couldn't be marked so: %v", v.ID, err)
	}
	return got, nil
}

func (l *Library) importable(id string) (Video, error) {
	v, ok := l.Find(id)
	if !ok || v.Source == "" || v.Decision == Imported {
		return Video{}, ErrNotFound
	}
	return v, nil
}

// copyFile takes the checksum of what it copies, so the copy needn't be
// read again for one.
func copyFile(from, to string) (Checksum, error) {
	in, err := os.Open(from)
	if err != nil {
		return Checksum{}, err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return Checksum{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), in)
	if err != nil {
		out.Close()
		return Checksum{}, err
	}
	return checksumFrom(h, n), out.Close()
}
