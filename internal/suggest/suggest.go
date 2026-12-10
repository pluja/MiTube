// Package suggest asks a vision language model for a video's title,
// description and tags, from frames, the faces of the people in it, what's
// said, and what MiTube already knows: when (and which occasion), where and
// who.
//
// A task run's suggestions wait in the Inbox for review, or are applied
// directly, but only to titles MiTube or an AI made up and to descriptions
// that are missing or an AI's.
package suggest

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"mitube/internal/ai"
	"mitube/internal/calendar"
	"mitube/internal/faces"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/usererr"
	"mitube/internal/words"
)

type Suggestion struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type Service struct {
	lib       *library.Library
	api       ai.Endpoint
	lang      string
	faces     func(id string) []faces.Likeness // who is on screen; nil without faces
	birthdays func() map[string]string         // name → YYYY-MM-DD; nil without
	jobs      *jobs.Queue                      // one video: the suggestion is the result
	applying  *jobs.Queue                      // many videos, from the Tasks page
	waiting   *Waiting                         // task runs' suggestions for review

	mu    sync.Mutex
	modes map[string]Mode // by task run
}

// Its queues' names on the library's scheduler.
const (
	SuggestQueue = "suggest"
	ApplyQueue   = "suggest-all"
)

// lang is the language to write in, one of calendar.Languages.
func New(lib *library.Library, api ai.Endpoint, lang string, faces func(id string) []faces.Likeness, birthdays func() map[string]string, waiting *Waiting) *Service {
	s := &Service{lib: lib, api: api, lang: lang, faces: faces, birthdays: birthdays, waiting: waiting, modes: map[string]Mode{}}
	s.jobs = lib.Jobs().New(SuggestQueue, jobs.Light, func(id string) (any, error) { return s.suggest(id) })
	s.applying = lib.Jobs().New(ApplyQueue, jobs.Light, func(id string) (any, error) { return nil, s.write(id) })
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
	s.jobs.AddAt(id, jobs.PriorityWaiting)
	return nil
}

// When done, Result is a Suggestion.
func (s *Service) Status(id string) *jobs.Status { return s.jobs.Status(id) }

// Untitled are the videos with a title MiTube made up, but for those with
// a suggestion waiting for review.
func (s *Service) Untitled() []string {
	reviewing := s.waiting.videos()
	return s.where(func(v library.Video) bool { return v.AutoTitle && v.TitleModel == "" && !reviewing[v.ID] })
}

// Unwritten are the videos with a title MiTube made up, or no description,
// but for those with a suggestion waiting for review.
func (s *Service) Unwritten() []string {
	reviewing := s.waiting.videos()
	return s.where(func(v library.Video) bool {
		return (v.AutoTitle && v.TitleModel == "" || v.Description == "") && !reviewing[v.ID]
	})
}

// Reviewing: a suggestion for the video waits for review.
func (s *Service) Reviewing(v library.Video) bool { return s.waiting.has(v.ID) }

// AIWritten are the videos whose title or description an AI wrote and
// nobody has changed.
func (s *Service) AIWritten() []string {
	return s.where(func(v library.Video) bool { return v.AutoTitle && v.TitleModel != "" || v.DescriptionModel != "" })
}

func (s *Service) where(keep func(library.Video) bool) []string {
	all, _ := s.lib.List(library.Query{})
	var ids []string
	for _, v := range all {
		if keep(v) {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

// From archivists' advice on naming home movies (a title names a video, it
// doesn't sum it up) and on prompting vision models (facts set the scene
// but don't prove what's on screen; examples over rules).
const instructions = `You name and describe home videos in a family's private archive, so the family can find them and enjoy them again.
You get facts MiTube knows, the faces of the people it recognised with their names, frames from the video in order with their times, and what is said in it with times. Answer with JSON only:
{"title": "...", "description": "...", "tags": ["...", "..."]}

The title names the video; it doesn't sum it up.
- 3 to 8 words, under 50 characters. Sentence case: a capital only to start and for names.
- Say the main action or moment, then where if it helps. The date, the year and the people are shown next to the title, so leave them out.
- Use a name only when the video is about that person: their birthday, first steps, a performance, a wedding, a toast. Then use the possessive, and their age if the facts give it ("Nora's 6th birthday piñata").
- Pick the detail that sets it apart: an archive holds many Christmases and birthdays, so "Christmas morning" alone is too plain.
- If its file or folder name, or its current title, says what it is, keep that meaning. Names like "clip 12" or "chapter 3" say nothing.
- No quotes, emojis, or words like video, footage, clip or scene.

The description is one to three short sentences, as someone in the family would caption it for the others.
- Start with the occasion and the main action, and who does it if you know: "Ana blows out the candles while everyone sings." Then the moments worth remembering.
- Present tense, plain everyday words, and the concrete things someone might search for: cake, sledge, stage, beach.
  Never "the video", "the footage", "the camera" or "the narrator": say what happens.
- Names only from the faces and facts given. Whoever is called by name in what's said is likely the one on screen. Otherwise say the kids, everyone; say Mum, Dad or Grandma only when what's said or the facts show it.
- The facts give the context but don't prove what is on screen: describe a cake only if you see it or hear about it. Leave out what you are unsure of, and never invent names, places or events.

Tags: up to 5 lowercase words for things in it (beach, snow, birthday, cake, bike).

Weak titles, and better ones:
<example>"Family gathering at home" → "Grandpa's 70th birthday toast"</example>
<example>"Christmas 1996" → "Unwrapping the red bike on Christmas morning"</example>
<example>"Ana, Ben, Clara and Dani at the table" → "Sunday paella on the terrace"</example>
<example>"People outdoors in the snow" → "First sledging run down the big hill"</example>
<example>"Baby" → "Mia's first steps"</example>

Write the title, description and tags in %s.`

func (s *Service) suggest(id string) (Suggestion, error) {
	v, ok := s.lib.Get(id)
	if !ok {
		return Suggestion{}, library.ErrNotFound
	}
	question, err := s.question(v)
	if err != nil {
		return Suggestion{}, err
	}
	answer, err := s.api.Ask(context.Background(), fmt.Sprintf(instructions, calendar.LanguageNames[s.lang]), question)
	if err != nil {
		return Suggestion{}, err
	}
	var sug Suggestion
	if err := ai.JSONIn(answer, &sug); err != nil {
		return Suggestion{}, err
	}
	return tidy(sug)
}

// tidy makes a model's suggestion what the edit form would keep of it, so
// that taking it as it is never counts as rewriting it.
func tidy(sug Suggestion) (Suggestion, error) {
	kept := library.Details{Title: tidyTitle(sug.Title), Description: sug.Description, Tags: tidyTags(sug.Tags)}
	if err := kept.Clean(); err != nil {
		return Suggestion{}, err
	}
	return Suggestion{Title: kept.Title, Description: kept.Description, Tags: kept.Tags}, nil
}

const (
	frameCount = 8
	mostFaces  = 8 // the rest are named in the facts
)

func (s *Service) question(v library.Video) ([]ai.Part, error) {
	frames, err := s.lib.Frames(v.ID, frameCount)
	if err != nil {
		return nil, err
	}
	var seen []faces.Likeness
	if s.faces != nil {
		seen = s.faces(v.ID)
	}
	question := []ai.Part{{Text: facts(v, s.lang, s.people(v, seen), s.sameDay(v))}}
	if pictured := slices.DeleteFunc(slices.Clone(seen), func(l faces.Likeness) bool { return l.Picture == nil }); len(pictured) > 0 {
		question = append(question, ai.Part{Text: "The people MiTube recognised in it, each with their clearest face:"})
		for _, l := range pictured[:min(len(pictured), mostFaces)] {
			question = append(question, ai.Part{Text: l.Name + ":"}, ai.Part{Image: l.Picture})
		}
	}
	question = append(question, ai.Part{Text: "Frames from the video, in order:"})
	for _, f := range frames {
		question = append(question, ai.Part{Text: "At " + clock(f.At) + ":"}, ai.Part{Image: f.JPEG})
	}
	if said := transcript(v.SubtitleLines(), maxSaid); said != "" {
		question = append(question, ai.Part{Text: "What's said in it:\n" + said})
	}
	return question, nil
}

// person is someone in a video, as the model hears of them.
type person struct {
	name, age string
	share     float64 // of the video they're on screen; 0 if unknown
}

// people: those the faces found, longest on screen first, then those only
// tagged.
func (s *Service) people(v library.Video, seen []faces.Likeness) []person {
	born := map[string]string{}
	if s.birthdays != nil {
		for name, day := range s.birthdays() {
			born[words.Fold(name)] = day
		}
	}
	var out []person
	listed := map[string]bool{}
	add := func(name string, seconds float64) {
		if listed[words.Fold(name)] {
			return
		}
		listed[words.Fold(name)] = true
		p := person{name: name}
		if !v.DateGuessed {
			p.age = library.Age(born[words.Fold(name)], v.Date)
		}
		if v.Duration > 0 {
			p.share = seconds / v.Duration
		}
		out = append(out, p)
	}
	for _, l := range seen {
		add(l.Name, l.Seconds)
	}
	for _, name := range v.People {
		add(name, 0)
	}
	return out
}

func (p person) String() string {
	parts := []string{p.name}
	if p.age != "" {
		parts = append(parts, p.age+" years old")
	}
	switch {
	case p.share >= 0.5:
		parts = append(parts, "on screen most of the time")
	case p.share >= 0.15:
		parts = append(parts, "on screen for a good part")
	case p.share > 0:
		parts = append(parts, "on screen briefly")
	}
	return strings.Join(parts, ", ")
}

// sameDay: the titles of the other videos filmed that day, which often
// tell the occasion.
func (s *Service) sameDay(v library.Video) []string {
	if !library.IsDay(v.Date) || v.DateGuessed {
		return nil
	}
	all, _ := s.lib.List(library.Query{From: v.Date, To: v.Date, Order: library.Oldest})
	var titles []string
	for _, other := range all {
		if other.ID != v.ID && !other.DateGuessed && len(titles) < 10 {
			titles = append(titles, other.Title)
		}
	}
	return titles
}

// tidyTitle makes a model's title one line a form would accept.
func tidyTitle(t string) string {
	t = strings.Join(strings.Fields(strings.Trim(strings.TrimSpace(t), `"'«»`)), " ")
	if r := []rune(t); len(r) > library.MaxTitle {
		return string(r[:library.MaxTitle])
	}
	return t
}

// mostTags a model may suggest for a video.
const mostTags = 5

// tidyTags makes a model's tags ones the edit form would keep: lowercase,
// without "#", each once, none too long.
func tidyTags(tags []string) []string {
	var out []string
	for _, tag := range tags {
		tag = strings.ToLower(strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(tag), "#")), " "))
		if tag != "" && utf8.RuneCountInString(tag) <= library.MaxListedLength && !slices.Contains(out, tag) && len(out) < mostTags {
			out = append(out, tag)
		}
	}
	return out
}

func facts(v library.Video, lang string, people []person, sameDay []string) string {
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
	file := v.Path
	if v.Source == "" {
		file = path.Join(v.Path, v.Video)
	}
	line("Its file", file)
	switch {
	case v.TitleModel != "": // an AI's: it would only be repeated
	case v.AutoTitle:
		line("A title MiTube made up from its folder's or file's name, or its date", v.Title)
	default:
		line("Its title, written by someone in the family", v.Title)
	}
	if v.DescriptionModel == "" { // an AI's would only be repeated too
		line("Its description", v.Description)
	}
	line("Place", v.Place)
	names := make([]string, len(people))
	for i, p := range people {
		names[i] = p.String()
	}
	line("People in it", strings.Join(names, "; "))
	line("Filmed by", strings.Join(v.Authors, ", "))
	line("Tags", strings.Join(v.Tags, ", "))
	line("Other videos from the same day", strings.Join(sameDay, "; "))
	line("Length", (time.Duration(v.Duration) * time.Second).String())
	return b.String()
}

// maxSaid keeps a long video's talk to what a small model reads well:
// about half an hour of conversation.
const maxSaid = 12000

// transcript is what's said, a line each with when, spread over the whole
// video when it's longer than most.
func transcript(cues []library.Cue, most int) string {
	lines := make([]string, len(cues))
	total := 0
	for i, c := range cues {
		lines[i] = "[" + clock(c.Start) + "] " + c.Text
		total += len(lines[i]) + 1
	}
	if total > most {
		keep := max(1, len(lines)*most/total)
		picked := make([]string, keep)
		for i := range keep {
			picked[i] = lines[i*len(lines)/keep]
		}
		lines = picked
	}
	return strings.Join(lines, "\n")
}

func clock(seconds float64) string {
	s := int(seconds)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
