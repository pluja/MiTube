package suggest

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"mitube/internal/library"
	"mitube/internal/usererr"
)

// Review is a waiting suggestion as the Inbox shows it.
type Review struct {
	ID          string        `json:"id"`
	Video       library.Video `json:"video"`       // as it is now
	Title       string        `json:"title"`       // empty: the title isn't the AI's to change
	Description string        `json:"description"` // empty: nor is the description
	Tags        []string      `json:"tags"`        // to add
	Model       string        `json:"model"`
	At          time.Time     `json:"at"`
	// What of it changed in the video since, by someone or a run that
	// applied its text ("title", "description"): it can't be accepted as the AI wrote it.
	Changed []string `json:"changed"`
}

// Reviews are the suggestions waiting whose videos are in the library,
// oldest first, from offset; total counts them all.
func (s *Service) Reviews(offset, limit int) (reviews []Review, total int) {
	reviews = []Review{}
	for _, p := range s.waiting.list() {
		v, ok := s.lib.Get(p.Video)
		if !ok {
			continue
		}
		if total >= offset && len(reviews) < limit {
			reviews = append(reviews, Review{ID: p.ID, Video: v, Title: p.Title, Description: p.Description,
				Tags: nonNil(p.Tags), Model: p.Model, At: p.At, Changed: nonNil(p.changedIn(v.Meta))})
		}
		total++
	}
	return reviews, total
}

// ReviewCount is how many suggestions wait for review.
func (s *Service) ReviewCount() int {
	_, total := s.Reviews(0, 0)
	return total
}

// WatchReviews has changed called whenever a suggestion comes or goes; it
// must return quickly.
func (s *Service) WatchReviews(changed func()) { s.waiting.Watch(changed) }

// changedIn: what the suggestion would replace that isn't in m as it was
// when the suggestion was made.
func (p Pending) changedIn(m library.Meta) []string {
	var changed []string
	if p.Title != "" && m.Title != p.Was.Title {
		changed = append(changed, "title")
	}
	if p.Description != "" && m.Description != p.Was.Description {
		changed = append(changed, "description")
	}
	return changed
}

// Edits are what a reviewer wrote in place of the AI's suggestion. Nil
// keeps the AI's; an empty title or description leaves the video's as it
// is.
type Edits struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
}

var errGone = usererr.NotFound("This suggestion was dealt with already, or a newer one took its place.")

// Accept puts a waiting suggestion in its video, as by reviewed it: what
// the AI wrote is recorded as the AI's, accepted by them, and what they
// wrote instead as theirs.
func (s *Service) Accept(id string, edits Edits, by library.Author) (library.Video, error) {
	v, err := s.accept(id, edits, by)
	if err != nil {
		return library.Video{}, err
	}
	return v, s.waiting.remove(id)
}

// accept leaves the suggestion waiting, unless its video is gone.
func (s *Service) accept(id string, edits Edits, by library.Author) (library.Video, error) {
	p, ok := s.waiting.get(id)
	if !ok {
		return library.Video{}, errGone
	}
	r, err := p.reviewed(edits)
	if err != nil {
		return library.Video{}, err
	}
	v, err := s.lib.EditMetaAs(p.Video, r.author(library.ByAI(p.Model, p.Runs).AcceptedBy(by), by), r.apply)
	if errors.Is(err, library.ErrNotFound) {
		if dropErr := s.waiting.remove(id); dropErr != nil {
			return library.Video{}, dropErr
		}
	}
	return v, err
}

// Accepted is what accepting many suggestions did.
type Accepted struct {
	Accepted int               `json:"accepted"`
	Skipped  []library.Skipped `json:"skipped"` // the suggestions left waiting, and why
}

// AcceptAll accepts each suggestion as the AI wrote it, but none whose
// video someone changed since.
func (s *Service) AcceptAll(ids []string, by library.Author) (Accepted, error) {
	out := Accepted{Skipped: []library.Skipped{}}
	var accepted []string
	tried := map[string]bool{}
	for _, id := range ids {
		if tried[id] {
			continue
		}
		tried[id] = true
		if _, err := s.accept(id, Edits{}, by); err != nil {
			out.Skipped = append(out.Skipped, s.skipped(id, err))
			continue
		}
		accepted = append(accepted, id)
	}
	out.Accepted = len(accepted)
	return out, s.waiting.remove(accepted...)
}

// skipped says why a suggestion wasn't accepted: what's meant for people
// as it is, anything else only in the log.
func (s *Service) skipped(id string, err error) library.Skipped {
	p, _ := s.waiting.get(id)
	v, _ := s.lib.Get(p.Video)
	reason := err.Error()
	var ue usererr.Error
	var nf usererr.NotFound
	if !errors.As(err, &ue) && !errors.As(err, &nf) {
		log.Printf("suggest: accepting %s: %v", id, err)
		reason = "Something went wrong; the server's log says what."
	}
	return library.Skipped{ID: id, Title: v.Title, Reason: reason}
}

// Reject throws a waiting suggestion away.
func (s *Service) Reject(id string) error {
	if _, ok := s.waiting.get(id); !ok {
		return errGone
	}
	return s.waiting.remove(id)
}

// Forget throws away the suggestion waiting for a video that's gone.
func (s *Service) Forget(video string) error {
	return s.waiting.drop(func(p Pending) bool { return p.Video == video })
}

// reviewed is a suggestion as its reviewer accepts it.
type reviewed struct {
	from               Pending
	title, description string   // empty: left as they are
	tags               []string // to add
	rewritten          map[string]bool
}

func (p Pending) reviewed(e Edits) (reviewed, error) {
	d := library.Details{Title: p.Title, Description: p.Description, Tags: p.Tags}
	if e.Title != nil {
		d.Title = *e.Title
	}
	if e.Description != nil {
		d.Description = *e.Description
	}
	if e.Tags != nil {
		d.Tags = *e.Tags
	}
	if err := d.Clean(); err != nil {
		return reviewed{}, err
	}
	switch {
	case p.Title == "" && d.Title != "":
		return reviewed{}, usererr.Error("The AI may not change this video's title. Change it on its edit page.")
	case p.Description == "" && d.Description != "":
		return reviewed{}, usererr.Error("The AI may not change this video's description. Change it on its edit page.")
	}
	return reviewed{from: p, title: d.Title, description: d.Description, tags: d.Tags, rewritten: map[string]bool{
		"title": d.Title != p.Title, "description": d.Description != p.Description, "tags": !slices.Equal(d.Tags, p.Tags),
	}}, nil
}

// author says who wrote a field: the reviewer, or the AI they accepted it
// from.
func (r reviewed) author(ai, reviewer library.Author) func(field string) library.Author {
	return func(field string) library.Author {
		if r.rewritten[field] {
			return reviewer
		}
		return ai
	}
}

// apply puts the suggestion as reviewed in m. The AI's text never goes
// where someone changed the video since the suggestion.
func (r reviewed) apply(m *library.Meta) error {
	stale := slices.DeleteFunc(r.from.changedIn(*m), func(field string) bool { return r.rewritten[field] })
	if len(stale) > 0 {
		return usererr.Error(fmt.Sprintf("This video's %s changed since the AI suggested this. Edit the suggestion to make it yours, or reject it.",
			strings.Join(stale, " and ")))
	}
	if r.title != "" {
		m.Title, m.AutoTitle, m.TitleModel = r.title, false, ""
		if !r.rewritten["title"] {
			m.AutoTitle, m.TitleModel = true, r.from.Model
		}
	}
	if r.description != "" {
		m.Description, m.DescriptionModel = r.description, ""
		if !r.rewritten["description"] {
			m.DescriptionModel = r.from.Model
		}
	}
	if len(r.tags) == 0 {
		return nil
	}
	tagged := library.Details{Tags: append(slices.Clone(m.Tags), r.tags...)}
	if err := tagged.Clean(); err != nil {
		return err
	}
	m.Tags = tagged.Tags
	return nil
}
