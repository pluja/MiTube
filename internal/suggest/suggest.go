// Package suggest asks a vision language model (see ai.Endpoint.Ask) for a
// video's title, description and tags, from a few frames and what MiTube
// already knows: when (and which occasion), where, who, and what's said.
//
// For one video, it's a suggestion the admin may use on the edit page.
// For all of them, it replaces only titles MiTube made up itself.
package suggest

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mitube/internal/ai"
	"mitube/internal/calendar"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// Suggestion is what the model proposes.
type Suggestion struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type Service struct {
	lib   *library.Library
	api   ai.Endpoint
	lang  string
	jobs  *jobs.Queue // one video: the suggestion is the result
	batch *jobs.Queue // all videos: applied to made-up titles
}

// New starts the service; lang is the language to write in (calendar.Languages).
func New(lib *library.Library, api ai.Endpoint, lang string) *Service {
	s := &Service{lib: lib, api: api, lang: lang}
	s.jobs = jobs.New("suggest", func(id string) (any, error) { return s.suggest(id) })
	s.batch = jobs.New("suggest-all", func(id string) (any, error) { return nil, s.apply(id) })
	return s
}

func (s *Service) Enabled() bool { return s.api.Enabled() }

// Host is where frames are sent, for the UI to say so.
func (s *Service) Host() string { return s.api.Host() }

func (s *Service) check(id string) error {
	if !s.Enabled() {
		return usererr.Error("No AI model is set up (MITUBE_LLM_ENDPOINT).")
	}
	if _, ok := s.lib.Get(id); !ok {
		return library.ErrNotFound
	}
	return nil
}

// Request asks for a suggestion for one video; see Status for the answer.
func (s *Service) Request(id string) error {
	if err := s.check(id); err != nil {
		return err
	}
	s.jobs.Forget(id) // a new one, not the last answer
	s.jobs.Add(id)
	return nil
}

// Status of a requested suggestion; when done, Result is a Suggestion.
func (s *Service) Status(id string) *jobs.Status { return s.jobs.Status(id) }

// Untitled lists videos whose title MiTube made up and no model improved.
func (s *Service) Untitled() []string {
	all, _ := s.lib.List(library.Query{})
	var ids []string
	for _, v := range all {
		if v.AutoTitle && v.TitleModel == "" {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

// RequestAll titles every video in Untitled, in the background.
func (s *Service) RequestAll() int {
	n := 0
	for _, id := range s.Untitled() {
		if s.check(id) == nil && s.batch.Add(id) {
			n++
		}
	}
	return n
}

// Pending counts videos waiting to be titled in the background.
func (s *Service) Pending() int { return s.batch.Pending() }

// apply writes a suggestion into a video whose title is still made up;
// a description is only added where there's none.
func (s *Service) apply(id string) error {
	sug, err := s.suggest(id)
	if err != nil {
		return err
	}
	_, err = s.lib.UpdateMeta(id, func(m *library.Meta) error {
		if !m.AutoTitle || sug.Title == "" { // someone named it meanwhile
			return nil
		}
		m.Title, m.TitleModel = sug.Title, s.api.Model
		if m.Description == "" {
			m.Description = sug.Description
		}
		return nil
	})
	return err
}

var languageNames = map[string]string{"en": "English", "es": "Spanish", "ca": "Catalan", "it": "Italian",
	"fr": "French", "de": "German", "pt": "Portuguese"}

const instructions = `You title home videos in a family's private video library.
Look at the frames (in order, from start to end) and read the facts. Answer with JSON only:
{"title": "...", "description": "...", "tags": ["...", "..."]}
- title: at most 8 words, specific and warm: what happens, and who or where if known. Names only
  from the facts. No quotes, emojis or dates (an occasion's name is fine).
- description: one or two short sentences about what can be seen and heard. Don't invent names,
  places or events that aren't in the facts or clearly visible.
- tags: up to 5 lowercase words for what's in it (beach, snow, birthday, cake, bike…).
Write in %s.`

func (s *Service) suggest(id string) (Suggestion, error) {
	v, ok := s.lib.Get(id)
	if !ok {
		return Suggestion{}, library.ErrNotFound
	}
	frames, err := s.lib.Frames(id, 4)
	if err != nil {
		return Suggestion{}, err
	}
	answer, err := s.api.Ask(context.Background(), fmt.Sprintf(instructions, languageNames[s.lang]), facts(v, s.lang), frames)
	if err != nil {
		return Suggestion{}, err
	}
	var sug Suggestion
	if err := ai.JSONIn(answer, &sug); err != nil {
		return Suggestion{}, err
	}
	sug.Title = strings.Trim(strings.TrimSpace(sug.Title), `"'«»`)
	sug.Description = strings.TrimSpace(sug.Description)
	if len(sug.Tags) > 5 {
		sug.Tags = sug.Tags[:5]
	}
	return sug, nil
}

// facts is what MiTube knows about a video, written for the model.
func facts(v library.Video, lang string) string {
	var b strings.Builder
	b.WriteString("Facts:\n")
	day, err := time.Parse(time.DateOnly, v.Date)
	switch {
	case err != nil:
	case v.DateGuessed:
		fmt.Fprintf(&b, "- When it was filmed is unknown: the file is from %s, which may be much later\n", calendar.LongDate(day, "en"))
	default:
		fmt.Fprintf(&b, "- Filmed on %s", calendar.LongDate(day, "en"))
		if name, year, ok := calendar.Name(day, lang); ok {
			fmt.Fprintf(&b, " (%s %d)", name, year)
		}
		b.WriteString("\n")
	}
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "- %s: %s\n", label, value)
		}
	}
	line("Place", v.Place)
	line("People in it", strings.Join(v.People, ", "))
	line("Tags", strings.Join(v.Tags, ", "))
	if !v.AutoTitle && v.TitleModel == "" {
		line("Its current title", v.Title)
	}
	line("Its description", v.Description)
	line("Length", (time.Duration(v.Duration) * time.Second).String())
	if said := v.SubtitleText(); said != "" {
		if r := []rune(said); len(r) > 800 {
			said = string(r[:800]) + "…"
		}
		line("What's said in it", said)
	}
	return b.String()
}
