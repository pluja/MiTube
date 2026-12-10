package suggest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/library"
	"mitube/internal/randid"
)

// Waiting are the suggestions task runs made for review, kept in
// data/suggestions.json until someone accepts or rejects them: one per
// video at most, the newest.
type Waiting struct {
	file     string
	changing sync.Mutex // one change at a time, saved before anyone sees it

	mu       sync.Mutex
	all      []Pending // oldest first
	watchers []func()
}

// Pending is a suggestion waiting for review: what of it the AI may put
// in the video, and the video's text then, to tell if someone changed it
// since.
type Pending struct {
	ID          string    `json:"id"`
	Video       string    `json:"video"`
	Title       string    `json:"title,omitempty"`       // empty: the title isn't the AI's to change
	Description string    `json:"description,omitempty"` // empty: nor is the description
	Tags        []string  `json:"tags,omitempty"`        // to add: those the video hadn't
	Model       string    `json:"model"`
	Runs        []string  `json:"runs,omitempty"` // the task runs it was made for
	At          time.Time `json:"at"`
	Was         Was       `json:"was"`
}

// Was is a video's title and description when the AI made a suggestion.
type Was struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// waitingFile is suggestions.json.
type waitingFile struct {
	Suggestions []Pending `json:"suggestions"`
}

// OpenWaiting reads the file, if there is one.
func OpenWaiting(file string) (*Waiting, error) {
	w := &Waiting{file: file}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return w, nil
	}
	var stored waitingFile
	if err == nil {
		err = json.Unmarshal(b, &stored)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	w.all = stored.Suggestions
	return w, nil
}

// Watch has changed called after each change; it must return quickly.
func (w *Waiting) Watch(changed func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.watchers = append(w.watchers, changed)
}

// Offer keeps what of sug the AI may put in v for review, in place of an
// older suggestion for v. One with nothing new in it isn't kept.
func (w *Waiting) Offer(v library.Video, sug Suggestion, model string, runs []string) error {
	p := Pending{ID: randid.New("s_"), Video: v.ID, Model: model, Runs: runs, At: time.Now().UTC().Truncate(time.Second),
		Was: Was{Title: v.Title, Description: v.Description}}
	if mayRetitle(v.Meta) && sug.Title != v.Title {
		p.Title = sug.Title
	}
	if mayDescribe(v.Meta) && sug.Description != v.Description {
		p.Description = sug.Description
	}
	for _, tag := range sug.Tags {
		if !library.ContainsFold(v.Tags, tag) {
			p.Tags = append(p.Tags, tag)
		}
	}
	if p.Title == "" && p.Description == "" && len(p.Tags) == 0 {
		return nil
	}
	return w.change(func(all []Pending) []Pending {
		return append(slices.DeleteFunc(all, func(old Pending) bool { return old.Video == v.ID }), p)
	})
}

func (w *Waiting) get(id string) (Pending, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	i := slices.IndexFunc(w.all, func(p Pending) bool { return p.ID == id })
	if i < 0 {
		return Pending{}, false
	}
	return w.all[i], true
}

func (w *Waiting) has(video string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.ContainsFunc(w.all, func(p Pending) bool { return p.Video == video })
}

// videos are those with a suggestion waiting.
func (w *Waiting) videos() map[string]bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	videos := make(map[string]bool, len(w.all))
	for _, p := range w.all {
		videos[p.Video] = true
	}
	return videos
}

// list is every suggestion waiting, oldest first.
func (w *Waiting) list() []Pending {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.all)
}

// remove takes away the suggestions with these IDs.
func (w *Waiting) remove(ids ...string) error {
	return w.drop(func(p Pending) bool { return slices.Contains(ids, p.ID) })
}

// drop takes away the suggestions gone says to, if there are any.
func (w *Waiting) drop(gone func(Pending) bool) error {
	w.mu.Lock()
	found := slices.ContainsFunc(w.all, gone)
	w.mu.Unlock()
	if !found {
		return nil
	}
	return w.change(func(all []Pending) []Pending { return slices.DeleteFunc(all, gone) })
}

// change saves what edit makes of the suggestions, and only then shows it.
func (w *Waiting) change(edit func([]Pending) []Pending) error {
	w.changing.Lock()
	defer w.changing.Unlock()
	w.mu.Lock()
	next := edit(slices.Clone(w.all))
	w.mu.Unlock()
	if err := atomicfile.WriteJSON(w.file, waitingFile{Suggestions: nonNil(next)}, 0o600); err != nil {
		return err
	}
	w.mu.Lock()
	w.all = next
	watchers := slices.Clone(w.watchers)
	w.mu.Unlock()
	for _, changed := range watchers {
		changed()
	}
	return nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
