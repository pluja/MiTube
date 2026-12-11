package library

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"mitube/internal/atomicfile"
	"mitube/internal/jobs"
	"mitube/internal/usererr"
)

var ErrNotFound = usererr.NotFound("Video not found.")

// MaxTitle is the longest title, in letters.
const MaxTitle = 200

// MaxListed is how many tags, or people, a video may have.
const MaxListed = 30

// MaxListedLength is the longest tag or name, in letters.
const MaxListedLength = 40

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
			return usererr.Error("Write the date like 2009-08-02, or 1997-12, 1990 or 1985-1992 when unsure.")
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
		if utf8.RuneCountInString(s) > MaxListedLength {
			return nil, usererr.Error(fmt.Sprintf("Keep each %s under %d characters.", what, MaxListedLength))
		}
		out = append(out, s)
	}
	if len(out) > MaxListed {
		return nil, usererr.Error(fmt.Sprintf("That's a lot of %ss. Keep it to %d.", what, MaxListed))
	}
	return out, nil
}

// AddFolder: p is how urgent the work on the new video is.
func (l *Library) AddFolder(dir string, p jobs.Priority) (Video, error) {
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
	l.libraryChanged()
	l.mu.Unlock()
	l.forgetFailures(v.ID)
	l.enqueue(v, p)
	got, _ := l.Get(v.ID)
	return got, nil
}

// UpdateMeta changes what MiTube keeps about a video without adding it to
// history.json: what it read from the file, the copies it made, a new
// video's first details. Changes to the details go through EditMeta. It
// never renames the folder, so links, comments and guest links keep
// working.
func (l *Library) UpdateMeta(id string, fn func(*Meta) error) (Video, error) {
	updated, failed := l.UpdateMetas([]string{id}, func(_ string, m *Meta) error { return fn(m) })
	return updated[id], failed[id]
}

// UpdateMetas is UpdateMeta for many videos, whose meta.json files are
// saved together (atomicfile.WriteGroups): one at a time, a large batch
// waits minutes on some disks. A video whose fn fails, or whose files
// can't be written, is left as it was, with its error in failed; one
// whose meta comes out the same isn't written.
// Updates run one at a time, so none undoes another; the library stays
// readable while they're saved.
func (l *Library) UpdateMetas(ids []string, fn func(id string, m *Meta) error) (updated map[string]Video, failed map[string]error) {
	return l.updateMetas(ids, nil, fn)
}

// EditMeta is UpdateMeta for a video's details: what changes in them is
// added to its history.json, as made by by.
func (l *Library) EditMeta(id string, by Author, fn func(*Meta) error) (Video, error) {
	updated, failed := l.EditMetas([]string{id}, by, func(_ string, m *Meta) error { return fn(m) })
	return updated[id], failed[id]
}

// EditMetas is UpdateMetas for videos' details, recorded as EditMeta does.
func (l *Library) EditMetas(ids []string, by Author, fn func(id string, m *Meta) error) (updated map[string]Video, failed map[string]error) {
	return l.updateMetas(ids, detailsBy(by.everyField), fn)
}

// EditMetaAs is EditMeta where who made a change depends on its field:
// "title", "description", "tags"…
func (l *Library) EditMetaAs(id string, by func(field string) Author, fn func(*Meta) error) (Video, error) {
	updated, failed := l.updateMetas([]string{id}, detailsBy(by), func(_ string, m *Meta) error { return fn(m) })
	return updated[id], failed[id]
}

// recorder is what of a change to a video's meta.json goes in its
// history.json.
type recorder func(was, now Meta) ([]Change, error)

// detailsBy records what changes in the details, as made by who by says.
func detailsBy(by func(field string) Author) recorder {
	return func(was, now Meta) ([]Change, error) { return changesBetween(was, now, by) }
}

// updateMetas adds to history.json what record says of each change, unless
// record is nil. The history.json files are saved with the meta.json
// files, after them.
func (l *Library) updateMetas(ids []string, record recorder, fn func(id string, m *Meta) error) (updated map[string]Video, failed map[string]error) {
	l.metaMu.Lock()
	defer l.metaMu.Unlock()
	updated, failed = map[string]Video{}, map[string]error{}
	type change struct {
		id     string
		m      Meta
		speech *speech // of the subtitles m names, when it names others
	}
	type edit struct {
		change
		dir      string
		after    []byte // meta.json
		recorded []Change
		renamed  bool // the subtitles
	}
	var edits []edit
	var same []change
	for _, id := range slices.Compact(slices.Sorted(slices.Values(ids))) {
		l.mu.RLock()
		v := l.lookup(id)
		var was Meta
		var dir string
		if v != nil {
			was, dir = v.Meta, v.dir
		}
		l.mu.RUnlock()
		if v == nil {
			failed[id] = ErrNotFound
			continue
		}
		m := was
		m.Tags, m.People, m.Authors = slices.Clone(m.Tags), slices.Clone(m.People), slices.Clone(m.Authors)
		before, err := atomicfile.JSON(&m)
		if err == nil {
			err = fn(id, &m)
		}
		var after []byte
		if err == nil {
			after, err = atomicfile.JSON(&m)
		}
		var recorded []Change
		if err == nil && record != nil {
			recorded, err = record(was, m)
		}
		switch {
		case err != nil:
			failed[id] = err
		case bytes.Equal(before, after):
			same = append(same, change{id, m, nil})
		default:
			edits = append(edits, edit{change{id, m, nil}, dir, after, recorded, m.Subtitles != was.Subtitles})
		}
	}
	// The history.json files are read under metaMu, so no edit comes between
	// a read and its write, and side by side: one after another, a large
	// batch waits seconds on a cold or network disk.
	histories := make([]atomicfile.File, len(edits))
	historyErrs := make([]error, len(edits))
	inParallel(len(edits), func(i int) {
		if e := edits[i]; len(e.recorded) > 0 {
			histories[i], historyErrs[i] = historyWith(e.dir, e.recorded)
		}
	})
	var changes []change
	var groups [][]atomicfile.File // by change: its meta.json, then its history.json
	for i, e := range edits {
		if err := historyErrs[i]; err != nil {
			failed[e.id] = err
			continue
		}
		if e.renamed { // read now, not with the library locked
			read := (&Video{Meta: e.m, dir: e.dir}).readSpeech()
			e.speech = &read
		}
		changes = append(changes, e.change)
		group := []atomicfile.File{{Path: filepath.Join(e.dir, MetaFile), Data: e.after, Perm: 0o644}}
		if len(e.recorded) > 0 {
			group = append(group, histories[i])
		}
		groups = append(groups, group)
	}
	written, errs := atomicfile.WriteGroups(groups)
	var saved []change
	for i, c := range changes {
		if written[i] == 0 {
			failed[c.id] = errs[i]
			continue
		}
		if errs[i] != nil {
			log.Printf("library: %s: details saved, but not their history: %v", c.id, errs[i])
		}
		saved = append(saved, c)
	}

	var shown []change
	l.mu.Lock()
	for _, c := range saved {
		if l.applyMeta(c.id, c.m, c.speech) {
			shown = append(shown, c)
		} else if l.lookup(c.id) == nil {
			failed[c.id] = ErrNotFound // trashed meanwhile
		}
	}
	l.mu.Unlock()
	for _, c := range shown {
		l.queueFiles(c.id, c.m, jobs.PriorityUpkeep)
	}
	for _, c := range append(saved, same...) {
		if _, gone := failed[c.id]; gone {
			continue
		}
		if v, ok := l.Find(c.id); ok {
			updated[c.id] = v
		} else {
			failed[c.id] = ErrNotFound // trashed meanwhile
		}
	}
	return updated, failed
}

// diskReaders: enough reads at once for a disk to order them as it likes.
const diskReaders = 16

// inParallel runs do for each i below n, diskReaders at a time.
func inParallel(n int, do func(i int)) {
	slots := make(chan struct{}, diskReaders)
	var wg sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			do(i)
			<-slots
		}()
	}
	wg.Wait()
}

// applyMeta puts meta just saved on the video, and says whether that put
// it in the library. A scan that finished meanwhile may have read the old
// meta.json: the new one goes on whatever it put in the index. read is
// what the subtitles m names say, when they were read already. Caller
// holds l.mu.
func (l *Library) applyMeta(id string, m Meta, read *speech) (nowShown bool) {
	v := l.lookup(id)
	if v == nil {
		return false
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
	v.indexDetails()
	switch {
	case !subtitlesChanged:
	case read != nil:
		v.useSpeech(*read)
	default:
		v.loadTranscript()
	}
	isShown := l.place(v)
	l.videoChanged(id)
	if isShown != wasShown {
		l.libraryChanged()
	}
	return isShown && !wasShown
}

func (l *Library) SetDetails(id string, d Details, by Author) (Video, error) {
	if err := d.Clean(); err != nil {
		return Video{}, err
	}
	if d.Title == "" {
		return Video{}, usererr.Error("Give the video a title.")
	}
	if d.Date == "" {
		return Video{}, usererr.Error("Pick the date it was filmed.")
	}
	return l.EditMeta(id, by, func(m *Meta) error {
		if d.Title != m.Title {
			m.AutoTitle, m.TitleModel = false, "" // someone named it: MiTube leaves it alone now
		}
		if d.Description != m.Description {
			m.DescriptionModel = ""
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
		return l.Decide(Hidden, id)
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
	l.libraryChanged()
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
		v.refreshPictures()
		l.videoChanged(id)
	}
	l.mu.Unlock()
	v, _ := l.Find(id)
	return v, nil
}
