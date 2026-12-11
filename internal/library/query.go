package library

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"mitube/internal/calendar"
	"mitube/internal/words"
)

type Query struct {
	Q, Tag, Person, Author, Year, Source, Place, Camera string
	From, To                                            string   // filming dates, inclusive
	IDs                                                 []string // only these videos, unless nil
	// Pictures are the videos whose frames show what Q asks for (see
	// PictureWords). They follow the videos Q's words find, if the other
	// filters let them.
	Pictures      map[string]Sighting
	Order         Order
	Offset, Limit int
}

// Sighting is the frame of a video most like what a search asks for.
type Sighting struct {
	At    float64 // seconds into the video
	Score float32 // how alike they are: the higher, the more
}

// Order of a list. Any other than these is the best match first, and
// newest first among equals: all of them, when there's nothing to search.
type Order string

const (
	Newest Order = "newest"
	Oldest Order = "oldest"
)

// Filters a video can fail, as bits; facets count each one without its own.
const (
	byYear = 1 << iota
	byTag
	byPerson
	byAuthor
	byPlace
	byCamera
	bySource
	byID
)

func (q Query) misses(v *Video) int {
	m := 0
	fail := func(bit int, failed bool) {
		if failed {
			m |= bit
		}
	}
	fail(byYear, q.Year != "" && !strings.HasPrefix(v.Date, q.Year))
	fail(byTag, q.Tag != "" && !ContainsFold(v.Tags, q.Tag))
	fail(byPerson, q.Person != "" && !ContainsFold(v.People, q.Person))
	fail(byAuthor, q.Author != "" && !ContainsFold(v.Authors, q.Author))
	fail(byPlace, q.Place != "" && v.Place != q.Place)
	fail(byCamera, q.Camera != "" && v.Camera != q.Camera)
	fail(bySource, q.Source != "" && v.Source != q.Source)
	fail(byID, q.IDs != nil && !slices.Contains(q.IDs, v.ID))
	return m
}

// A search matches the words of a video's text, or their start, and
// needs every word somewhere. It may name a time ("Christmas 2002",
// "Semana Santa", "agosto 2015"): then a video must be filmed then, or say
// so in its text. The score says how well it matches (see tierPoints).
// A word with an apostrophe is found without the part it elides too
// ("Maya's" as "Maya", see words.Elided).
// A video the words miss matches by its pictures, if they show what was
// asked for.
func (q Query) matcher() func(v *Video) (match, bool) {
	terms, phrases, when := parse(q.Q)
	elided := words.Elided(q.Q)
	return func(v *Video) (match, bool) {
		if start := dateStart(v.Date); q.From != "" && start < q.From || q.To != "" && start > q.To {
			return match{}, false
		}
		if when != nil && !fits(v.Date, when) && !v.search.hasAll(phrases) {
			return match{}, false
		}
		score := v.search.titleScore(phrases)
		for _, t := range terms {
			points := v.search.score(t)
			if part, ok := elided[t]; ok {
				points = max(points, v.search.score(part))
			}
			if points == 0 {
				seen, ok := q.Pictures[v.ID]
				return match{seen: &seen}, ok
			}
			score += points
		}
		return match{score: score}, true
	}
}

// saidAt is when a video that matches a search by its words says what its
// own text doesn't have (a search word, or a time it names, see parse):
// the start of the first line of its subtitles that says the most of
// that. ok is false when its own text has it all.
func (q Query) saidAt() func(v *Video) (at float64, ok bool) {
	terms, phrases, when := parse(q.Q)
	elided := words.Elided(q.Q)
	return func(v *Video) (float64, bool) {
		var said [][]int // for each word or time only said, the lines saying it
		for _, t := range terms {
			forms := []string{t}
			if part, ok := elided[t]; ok {
				forms = append(forms, part)
			}
			if v.search.written(forms...) {
				continue
			}
			var lines []int
			for _, form := range forms {
				lines = append(lines, v.search[inSpeech].LinesWith(form)...)
			}
			said = append(said, lines)
		}
		if when != nil && !fits(v.Date, when) {
			for _, p := range phrases {
				if !v.search.writtenPhrase(p) {
					said = append(said, v.search[inSpeech].LinesHaving(p))
				}
			}
		}
		line, ok := mostSaid(said)
		if !ok {
			return 0, false
		}
		return v.spokenAt[line], true
	}
}

// mostSaid is the first line in the most of the lists, which may list a
// line twice.
func mostSaid(lists [][]int) (line int, ok bool) {
	count := map[int]int{}
	for _, lines := range lists {
		for _, line := range slices.Compact(slices.Sorted(slices.Values(lines))) {
			count[line]++
		}
	}
	most := 0
	for l, n := range count {
		if n > most || n == most && l < line {
			line, most = l, n
		}
	}
	return line, most > 0
}

// match is how a video matches a search: by its words, with their score,
// or else by its pictures.
type match struct {
	score int
	seen  *Sighting
}

// parse splits a search into the words to find and the time it names, if
// any: the phrases naming it, and whether a day is in it.
func parse(search string) (terms, phrases []string, when func(time.Time) bool) {
	rest, phrases, when := calendar.Match(strings.Join(words.Split(words.Fold(search)), " "))
	return strings.Fields(rest), phrases, when
}

// PictureWords are what a search asks to see in the videos' pictures: its
// words, less those naming a time ("the sea" of "the sea 2015").
func PictureWords(search string) string {
	terms, _, _ := parse(search)
	return strings.Join(terms, " ")
}

// List: videos found by their pictures come after those found by their
// words, in the same order among themselves. Each says when it shows what
// was searched for (SeenAt) or, found by what's said in it, says it
// (SaidAt).
func (l *Library) List(q Query) (items []Video, total int) {
	type hit struct {
		video *Video
		match
	}
	matches, said := q.matcher(), q.saidAt()
	l.mu.RLock()
	defer l.mu.RUnlock()
	var byWords, byPictures []hit
	for _, v := range l.videos { // newest first
		if q.misses(v) != 0 {
			continue
		}
		m, ok := matches(v)
		switch {
		case !ok:
		case m.seen != nil:
			byPictures = append(byPictures, hit{v, m})
		default:
			byWords = append(byWords, hit{v, m})
		}
	}
	switch q.Order {
	case Newest:
	case Oldest:
		slices.Reverse(byWords)
		slices.Reverse(byPictures)
	default:
		slices.SortStableFunc(byWords, func(a, b hit) int { return cmp.Compare(b.score, a.score) })
		slices.SortStableFunc(byPictures, func(a, b hit) int { return cmp.Compare(b.seen.Score, a.seen.Score) })
	}
	hits := append(byWords, byPictures...)
	total = len(hits)
	hits = hits[min(q.Offset, total):]
	if q.Limit > 0 && len(hits) > q.Limit {
		hits = hits[:q.Limit]
	}
	items = make([]Video, len(hits))
	for i, h := range hits {
		items[i] = *h.video
		if h.seen != nil {
			items[i].SeenAt = &h.seen.At
		} else if at, ok := said(h.video); ok {
			items[i].SaidAt = &at
		}
	}
	return items, total
}

// Related ranks by closeness in time, which suits family memories better
// than any recommendation algorithm; shared people or tags pull closer.
func (l *Library) Related(v Video, n int) []Video {
	type scored struct {
		v    *Video
		dist time.Duration
	}
	t := day(dateStart(v.Date))
	l.mu.RLock()
	defer l.mu.RUnlock()
	all := make([]scored, 0, len(l.videos))
	for _, o := range l.videos {
		if o.ID == v.ID {
			continue
		}
		d := day(dateStart(o.Date)).Sub(t).Abs()
		for _, p := range o.People {
			if ContainsFold(v.People, p) {
				d /= 2
			}
		}
		for _, tg := range o.Tags {
			if ContainsFold(v.Tags, tg) {
				d /= 2
			}
		}
		all = append(all, scored{o, d})
	}
	slices.SortStableFunc(all, func(a, b scored) int { return cmp.Compare(a.dist, b.dist) })
	out := make([]Video, 0, min(n, len(all)))
	for _, s := range all[:min(n, len(all))] {
		out = append(out, *s.v)
	}
	return out
}

type Facet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type Facets struct {
	Years   []Facet `json:"years"`
	Tags    []Facet `json:"tags"`
	People  []Facet `json:"people"`
	Authors []Facet `json:"authors"`
	Places  []Facet `json:"places"`
	Cameras []Facet `json:"cameras"`
	Sources []Facet `json:"sources"`
	Loading bool    `json:"loading,omitempty"` // the first scan is still running
}

// Facets counts what each filter could be set to, among the videos that
// match the rest of q, so choosing one never leads to an empty list.
func (l *Library) Facets(q Query) Facets {
	count := func() map[string]int { return map[string]int{} }
	years, tags, people, authors, places, cameras, sources := count(), count(), count(), count(), count(), count(), count()
	matches := q.matcher()
	l.mu.RLock()
	for _, v := range l.videos {
		miss := q.misses(v)
		if miss&(miss-1) != 0 { // fails two filters: every count excludes it
			continue
		}
		if _, ok := matches(v); !ok {
			continue
		}
		add := func(bit int, m map[string]int, values ...string) {
			if miss&^bit != 0 {
				return
			}
			for _, x := range values {
				if x != "" {
					m[x]++
				}
			}
		}
		add(byYear, years, v.Date[:min(4, len(v.Date))])
		add(byTag, tags, v.Tags...)
		add(byPerson, people, v.People...)
		add(byAuthor, authors, v.Authors...)
		add(byPlace, places, v.Place)
		add(byCamera, cameras, v.Camera)
		add(bySource, sources, v.Source)
	}
	l.mu.RUnlock()
	ys := byCount(years)
	slices.SortFunc(ys, func(a, b Facet) int { return strings.Compare(b.Value, a.Value) })
	return Facets{Years: ys, Tags: byCount(tags), People: byCount(people), Authors: byCount(authors), Places: byCount(places),
		Cameras: byCount(cameras), Sources: byCount(sources), Loading: l.Loading()}
}

func byCount(m map[string]int) []Facet {
	out := make([]Facet, 0, len(m))
	for k, c := range m {
		out = append(out, Facet{k, c})
	}
	slices.SortFunc(out, func(a, b Facet) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Value, b.Value))
	})
	return out
}

// OnThisDay takes today as YYYY-MM-DD in the viewer's time zone. With no
// video on that day in earlier years, it widens to a week either side and
// reports exact=false.
func (l *Library) OnThisDay(today string) (items []Video, exact bool) {
	t, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return nil, false
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	var near []Video
	for _, v := range l.videos { // already newest first
		d, err := time.Parse(time.DateOnly, v.Date)
		if err != nil || d.Year() >= t.Year() {
			continue
		}
		// Same calendar day, moved into this year, to compare across years.
		days := t.Sub(d.AddDate(t.Year()-d.Year(), 0, 0)).Hours() / 24
		switch {
		case days == 0:
			items = append(items, *v)
		case days >= -7 && days <= 7:
			near = append(near, *v)
		}
	}
	if len(items) > 0 {
		return items, true
	}
	return near, false
}

// ThroughTheYears takes today as the viewer's YYYY-MM-DD and returns what
// today is about (see calendar.Themes) with its videos from earlier years:
// the first theme filmed in at least two of them.
func (l *Library) ThroughTheYears(today string) (name string, items []Video) {
	t, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return "", nil
	}
	for _, theme := range calendar.Themes(t, l.opt.Language) {
		all, _ := l.List(Query{Q: theme})
		var earlier []Video
		years := map[string]bool{}
		for _, v := range all {
			// Not this year's: a video that may have been filmed lately ("2026-12") is.
			if lastDay, _ := time.Parse(time.DateOnly, LastDay(v.Date)); t.Sub(lastDay) > 60*24*time.Hour {
				earlier = append(earlier, v)
				years[yearOf(v.Date)] = true
			}
		}
		if len(years) >= 2 {
			return theme, earlier
		}
	}
	return "", nil
}

// YearByYear: a video of someone from each year they were filmed, oldest
// first. Of each year's, the one with the fewest people, as it's the most
// about them.
func (l *Library) YearByYear(person string) []Video {
	all, _ := l.List(Query{Person: person, Order: Oldest})
	var out []Video
	for _, v := range all {
		if last := len(out) - 1; last >= 0 && yearOf(out[last].Date) == yearOf(v.Date) {
			if len(v.People) < len(out[last].People) {
				out[last] = v
			}
			continue
		}
		out = append(out, v)
	}
	return out
}

// fits: every day a date can mean is in the time a search names. A video
// from "1997" isn't from New Year's Day, though 1 January 1997 is in it.
// Most dates fail on their first day, so the walk stays short.
func fits(date string, when func(time.Time) bool) bool {
	first, last, ok := dateSpan(date)
	for d := first; ok && !d.After(last); d = d.AddDate(0, 0, 1) {
		ok = when(d)
	}
	return ok
}

// ContainsFold: tags and names match whatever their case.
func ContainsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}
