package library

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type Query struct {
	Q, Tag, Person, Year string
	Offset, Limit        int
}

func (l *Library) List(q Query) (items []Video, total int) {
	terms := strings.Fields(strings.ToLower(q.Q))
	l.mu.RLock()
	defer l.mu.RUnlock()
	var titleHits, otherHits []Video
	for _, v := range l.videos {
		if q.Year != "" && !strings.HasPrefix(v.Date, q.Year) ||
			q.Tag != "" && !containsFold(v.Tags, q.Tag) ||
			q.Person != "" && !containsFold(v.People, q.Person) {
			continue
		}
		if len(terms) == 0 {
			otherHits = append(otherHits, *v)
			continue
		}
		title := strings.ToLower(v.Title)
		hay := strings.ToLower(strings.Join([]string{v.Title, v.Description, strings.Join(v.Tags, " "), strings.Join(v.People, " ")}, " "))
		all, inTitle := true, true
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
	total = len(items)
	items = items[min(q.Offset, total):]
	if q.Limit > 0 && len(items) > q.Limit {
		items = items[:q.Limit]
	}
	return items, total
}

// Related returns videos close in time to v, which for family memories
// works better than any recommendation algorithm.
func (l *Library) Related(v Video, n int) []Video {
	l.mu.RLock()
	defer l.mu.RUnlock()
	t, _ := time.Parse(time.DateOnly, v.Date)
	out := make([]Video, 0, len(l.videos))
	for _, o := range l.videos {
		if o.ID != v.ID {
			out = append(out, *o)
		}
	}
	dist := func(o Video) time.Duration {
		ot, _ := time.Parse(time.DateOnly, o.Date)
		d := ot.Sub(t)
		if d < 0 {
			d = -d
		}
		// Shared people or tags pull a video closer.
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
		return d
	}
	slices.SortStableFunc(out, func(a, b Video) int { return cmp.Compare(dist(a), dist(b)) })
	return out[:min(n, len(out))]
}

type Facet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type Facets struct {
	Years  []Facet `json:"years"`
	Tags   []Facet `json:"tags"`
	People []Facet `json:"people"`
}

func (l *Library) Facets() Facets {
	years, tags, people := map[string]int{}, map[string]int{}, map[string]int{}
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
	return Facets{Years: ys, Tags: byCount(tags), People: byCount(people)}
}

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}
