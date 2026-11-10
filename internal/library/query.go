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
	Q, Tag, Person, Year, Source, Place, Camera string
	From, To                                    string // filming dates, inclusive (an event)
	Oldest                                      bool   // oldest first, to watch in order
	Offset, Limit                               int
}

// List filters and searches the shown videos, newest first; videos whose
// title matches the search come before the rest. A search may name a time
// ("Christmas 2002", "Semana Santa", "agosto 2015"): then a video must be
// filmed then, or say so in its text.
func (l *Library) List(q Query) (items []Video, total int) {
	rest, phrases, when := calendar.Match(words.Fold(q.Q))
	terms := strings.Fields(rest)
	l.mu.RLock()
	defer l.mu.RUnlock()
	var titleHits, otherHits []Video
	for _, v := range l.videos {
		if q.Year != "" && !strings.HasPrefix(v.Date, q.Year) ||
			q.Tag != "" && !containsFold(v.Tags, q.Tag) ||
			q.Person != "" && !containsFold(v.People, q.Person) ||
			q.Source != "" && v.Source != q.Source ||
			q.Place != "" && v.Place != q.Place ||
			q.Camera != "" && v.Camera != q.Camera ||
			q.From != "" && v.Date < q.From || q.To != "" && v.Date > q.To {
			continue
		}
		if len(terms) == 0 && when == nil {
			otherHits = append(otherHits, *v)
			continue
		}
		title := words.Fold(v.Title)
		hay := words.Fold(strings.Join([]string{v.Title, v.Description, strings.Join(v.Tags, " "), strings.Join(v.People, " "), v.Place, v.Camera}, " ")) + " " + v.transcript
		if when != nil {
			filmed, _ := time.Parse(time.DateOnly, v.Date)
			if !when(filmed) && !hasAll(hay, phrases) {
				continue
			}
		}
		all, inTitle := true, len(terms) > 0 || hasAll(title, phrases)
		for _, t := range terms {
			all = all && strings.Contains(hay, t)
			inTitle = inTitle && strings.Contains(title, t)
		}
		switch {
		case all && inTitle:
			titleHits = append(titleHits, *v)
		case all:
			otherHits = append(otherHits, *v)
		}
	}
	items = append(titleHits, otherHits...)
	if q.Oldest {
		slices.Reverse(items)
	}
	total = len(items)
	items = items[min(q.Offset, total):]
	if q.Limit > 0 && len(items) > q.Limit {
		items = items[:q.Limit]
	}
	return items, total
}

// Related returns videos close in time to v, which for family memories
// works better than any recommendation algorithm. Shared people or tags
// pull a video closer.
func (l *Library) Related(v Video, n int) []Video {
	type scored struct {
		v    *Video
		dist time.Duration
	}
	day := func(date string) time.Time { t, _ := time.Parse(time.DateOnly, date); return t }
	t := day(v.Date)
	l.mu.RLock()
	defer l.mu.RUnlock()
	all := make([]scored, 0, len(l.videos))
	for _, o := range l.videos {
		if o.ID == v.ID {
			continue
		}
		d := day(o.Date).Sub(t).Abs()
		for _, p := range o.People {
			if containsFold(v.People, p) {
				d /= 2
			}
		}
		for _, tg := range o.Tags {
			if containsFold(v.Tags, tg) {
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
	Sources []Facet `json:"sources"`
	Loading bool    `json:"loading,omitempty"` // the first scan is still running
}

func (l *Library) Facets() Facets {
	years, tags, people, sources := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	l.mu.RLock()
	for _, v := range l.videos {
		if len(v.Date) >= 4 {
			years[v.Date[:4]]++
		}
		for _, t := range v.Tags {
			tags[t]++
		}
		for _, p := range v.People {
			people[p]++
		}
		if v.Source != "" {
			sources[v.Source]++
		}
	}
	l.mu.RUnlock()
	byCount := func(m map[string]int) []Facet {
		out := make([]Facet, 0, len(m))
		for k, c := range m {
			out = append(out, Facet{k, c})
		}
		slices.SortFunc(out, func(a, b Facet) int {
			if a.Count != b.Count {
				return b.Count - a.Count
			}
			return strings.Compare(a.Value, b.Value)
		})
		return out
	}
	ys := byCount(years)
	slices.SortFunc(ys, func(a, b Facet) int { return strings.Compare(b.Value, a.Value) })
	return Facets{Years: ys, Tags: byCount(tags), People: byCount(people), Sources: byCount(sources), Loading: l.Loading()}
}

// OnThisDay returns videos filmed on the same day of the year as today (a
// YYYY-MM-DD date in the viewer's timezone), in earlier years, newest
// first. With none on the exact day, it widens to a week either side and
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

// Occasion returns the occasion today (the viewer's YYYY-MM-DD) falls in,
// named in the library's language, and the videos of that occasion in
// earlier years: "Christmas through the years".
func (l *Library) Occasion(today string) (name string, items []Video) {
	t, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return "", nil
	}
	name, _, ok := calendar.Broad(t, l.opt.Language)
	if !ok {
		return "", nil
	}
	all, _ := l.List(Query{Q: name})
	for _, v := range all {
		if filmed, _ := time.Parse(time.DateOnly, v.Date); t.Sub(filmed) > 60*24*time.Hour { // not this year's
			items = append(items, v)
		}
	}
	return name, items
}

func hasAll(text string, phrases []string) bool {
	for _, p := range phrases {
		if !words.Has(text, p) {
			return false
		}
	}
	return true
}

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}
