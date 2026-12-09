// Package suggest asks a vision language model for a video's title,
// description and tags, from a few frames and what MiTube already knows:
// when (and which occasion), where, who, and what's said.
//
// Batch runs replace only titles MiTube made up itself.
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

// lang is the language to write in, one of calendar.Languages.
func New(lib *library.Library, api ai.Endpoint, lang string) *Service {
	s := &Service{lib: lib, api: api, lang: lang}
	s.jobs = jobs.New("suggest", func(id string) (any, error) { return s.suggest(id) })
	s.batch = jobs.New("suggest-all", func(id string) (any, error) { return nil, s.apply(id) })
	return s
}

func (s *Service) Enabled() bool { return s.api.Enabled() }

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

func (s *Service) Request(id string) error {
	if err := s.check(id); err != nil {
		return err
	}
	s.jobs.Forget(id) // a new one, not the last answer
	s.jobs.Add(id)
	return nil
}

// When done, Result is a Suggestion.
func (s *Service) Status(id string) *jobs.Status { return s.jobs.Status(id) }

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

func (s *Service) RequestAll() int {
	n := 0
	if !s.Enabled() {
		return 0
	}
	for _, id := range s.Untitled() {
		if s.batch.Add(id) {
			n++
		}
	}
	return n
}

func (s *Service) Pending() int { return s.batch.Pending() }

// Batch is how titling everything is going.
func (s *Service) Batch() jobs.Batch { return s.batch.Batch() }

// Only made-up titles are replaced; a description is only added where
// there's none.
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
  from the facts. Sentence case: capitals only to start and for names. No quotes, emojis or dates
  (an occasion's name is fine).
- description: one or two short sentences, warm and plain, as someone in the family would type a
  caption for the others: what happened, not what the camera shows. Use the names you'd use in the
  title: whoever is called by name in what's said is most likely the one on screen. Prefer everyday
  words (the boys, the kids, everyone) to "a man", "a woman", "a young boy" or "a person", but say
  Mum, Dad or Grandma only when what's said or the facts show it.
  Never "the video", "the footage", "shots", "scenes", "the narrator" or "the audio". Don't invent
  names, places or events that aren't in the facts, in what's said, or clearly visible.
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
	sug.Title = tidyTitle(sug.Title)
	sug.Description = strings.TrimSpace(sug.Description)
	if len(sug.Tags) > 5 {
		sug.Tags = sug.Tags[:5]
	}
	return sug, nil
}

// tidyTitle makes a model's title one line a form would accept.
func tidyTitle(t string) string {
	t = strings.Join(strings.Fields(strings.Trim(strings.TrimSpace(t), `"'«»`)), " ")
	if r := []rune(t); len(r) > library.MaxTitle {
		return string(r[:library.MaxTitle])
	}
	return t
}

func facts(v library.Video, lang string) string {
	var b strings.Builder
	b.WriteString("Facts:\n")
	day, err := time.Parse(time.DateOnly, v.Date)
	switch {
	case v.Date != "" && !library.IsDay(v.Date):
		fmt.Fprintf(&b, "- Filmed %s; the exact day is unknown\n", strings.Replace(v.Date, "/", " to ", 1))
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
	switch {
	case v.TitleModel != "": // an AI's: it would only be repeated
	case v.AutoTitle:
		line("A title MiTube made up from its folder's or file's name, or its date", v.Title)
	default:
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
