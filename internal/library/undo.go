package library

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"mitube/internal/usererr"
)

// Restore puts back what a field was before the change, as a change by
// by. It's refused if the field changed since.
func (l *Library) Restore(videoID, changeID string, by Author) (Video, error) {
	v, ok := l.Find(videoID)
	if !ok {
		return Video{}, ErrNotFound
	}
	all, err := readHistory(v.dir)
	if err != nil {
		return Video{}, err
	}
	i := slices.IndexFunc(all, func(c Change) bool { return c.ID == changeID })
	if i < 0 {
		return Video{}, usererr.NotFound("That change isn't in this video's history.")
	}
	return l.EditMeta(videoID, by, all[i].restore)
}

// restore puts back c's field as it was before c, if it's still as c left
// it.
func (c Change) restore(m *Meta) error {
	f, ok := fieldNamed(c.Field)
	switch {
	case !ok:
		return usererr.Error(fmt.Sprintf("MiTube doesn't know the field %q.", c.Field))
	case c.Old == nil:
		return usererr.Error("This is how the video was added: there's nothing before it.")
	}
	keys, err := metaKeys(*m)
	if err != nil {
		return err
	}
	if !f.value(keys).equal(c.New) {
		return usererr.Error(f.what + " changed since.")
	}
	for _, k := range f.keys {
		delete(keys, k)
		if raw, ok := c.Old[k]; ok {
			keys[k] = raw
		}
	}
	b, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	var restored Meta
	if err := json.Unmarshal(b, &restored); err != nil {
		return usererr.Error(fmt.Sprintf("The old %s can't be read: %v.", c.Field, err))
	}
	d := Details{Title: restored.Title, Description: restored.Description, Date: restored.Date,
		Tags: restored.Tags, People: restored.People, Authors: restored.Authors}
	if err := d.Clean(); err != nil {
		return err
	}
	if d.Title == "" || d.Date == "" {
		return usererr.Error("A video needs a title and a date.")
	}
	*m = restored
	return nil
}

// isUndone says whether c's field is back as it was before c.
func (c Change) isUndone(m Meta) bool {
	f, known := fieldNamed(c.Field)
	keys, err := metaKeys(m)
	return known && err == nil && c.Old != nil && f.value(keys).equal(c.Old)
}

// Undone is what undoing a task run did.
type Undone struct {
	Restored int       `json:"restored"` // videos with something put back
	Skipped  []Skipped `json:"skipped"`
}

// Skipped is a change left as it is.
type Skipped struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// UndoRun puts back every change made for a task run, newest first, as
// changes by by. A field changed since is left as it is; one put back
// already, by an undo before, is left out.
func (l *Library) UndoRun(run string, by Author) Undone {
	made, undone := l.madeFor(run)
	restored := map[string]int{}
	reasons := map[string][]string{}
	updated, failed := l.EditMetas(slices.Collect(maps.Keys(made)), by, func(id string, m *Meta) error {
		for _, c := range slices.Backward(made[id]) {
			if c.isUndone(*m) {
				continue
			}
			if err := c.restore(m); err != nil {
				reasons[id] = append(reasons[id], err.Error())
				continue
			}
			restored[id]++
		}
		return nil
	})
	for id, v := range updated {
		if restored[id] > 0 {
			undone.Restored++
		}
		for _, reason := range reasons[id] {
			undone.Skipped = append(undone.Skipped, Skipped{ID: id, Title: v.Title, Reason: reason})
		}
	}
	for id, err := range failed {
		v, _ := l.Find(id)
		undone.Skipped = append(undone.Skipped, Skipped{ID: id, Title: v.Title, Reason: reasonFor(id, err)})
	}
	slices.SortFunc(undone.Skipped, func(a, b Skipped) int { return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID)) })
	return undone
}

// madeFor finds the changes made for a task run, by video, oldest first. A
// history.json that doesn't name the run isn't read through; a video whose
// history.json names it but can't be read, or can't be read at all, is
// skipped.
func (l *Library) madeFor(run string) (map[string][]Change, Undone) {
	type videoDir struct{ id, title, dir string }
	l.mu.RLock()
	var videos []videoDir
	for _, v := range l.byID {
		videos = append(videos, videoDir{v.ID, v.Title, v.dir})
	}
	for _, v := range l.held {
		videos = append(videos, videoDir{v.ID, v.Title, v.dir})
	}
	l.mu.RUnlock()
	made := map[string][]Change{}
	undone := Undone{Skipped: []Skipped{}}
	named := []byte(`"` + run + `"`)
	for _, v := range videos {
		b, err := os.ReadFile(filepath.Join(v.dir, HistoryFile))
		if errors.Is(err, os.ErrNotExist) || err == nil && !bytes.Contains(b, named) {
			continue
		}
		var all []Change
		if err == nil {
			all, err = parseHistory(b)
		}
		if err != nil {
			undone.Skipped = append(undone.Skipped, Skipped{ID: v.id, Title: v.title, Reason: reasonFor(v.id, err)})
			continue
		}
		for _, c := range all {
			if slices.Contains(c.By.Runs, run) {
				made[v.id] = append(made[v.id], c)
			}
		}
	}
	return made, undone
}

// reasonFor says why a video's changes weren't put back: what's meant for
// people as it is, anything else only in the log.
func reasonFor(id string, err error) string {
	var ue usererr.Error
	var nf usererr.NotFound
	if errors.As(err, &ue) || errors.As(err, &nf) {
		return err.Error()
	}
	log.Printf("library: undo %s: %v", id, err)
	return "Something went wrong; the server's log says what."
}
