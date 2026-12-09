package library

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mitube/internal/calendar"
	"mitube/internal/words"
)

// Event is a set of videos of one occasion. Events aren't stored; they're
// worked out from dates, titles and birthdays on every request, so they
// follow every edit.
type Event struct {
	ID     string   `json:"id"` // "2009-08-02_2009-08-09", "christmas-2009", "ana-turns-6"
	Title  string   `json:"title"`
	From   string   `json:"from"` // the first and last day its videos may have been filmed
	To     string   `json:"to"`
	Count  int      `json:"count"`
	Thumb  string   `json:"thumb,omitempty"`
	People []string `json:"people"` // the most filmed first
	Videos []string `json:"-"`      // IDs, oldest first
}

const (
	eventGap     = 24 * time.Hour // a longer pause ends a trip
	eventMaxDays = 21             // daily filming at home isn't one long trip
	tripMin      = 3              // fewer videos aren't a trip
	occasionMin  = 2
	// Filmed this close to someone's birthday, it's their birthday; a
	// title saying so may be further off (the party was on Saturday).
	birthdayNear  = 3 * 24 * time.Hour
	birthdayNamed = 30 * 24 * time.Hour
)

type group struct {
	id, title string
	videos    []*Video // newest first
}

// Events come in three kinds: birthdays ("Ana turns 6"), occasions
// ("Christmas 2009", from the day filmed, or from the title when the date
// is vague) and trips or outings (videos filmed a day apart at most).
// birthdays are by name.
func (l *Library) Events(birthdays map[string]string) []Event {
	l.mu.RLock()
	defer l.mu.RUnlock()
	groups := merge(l.birthdays(birthdays), l.occasions(), l.trips())
	out := make([]Event, len(groups))
	taken := map[string]int{}
	for i, g := range groups {
		if taken[g.id]++; taken[g.id] > 1 { // two trips on the same days, in two countries
			g.id += "-" + strconv.Itoa(taken[g.id])
		}
		out[i] = event(g)
	}
	slices.SortStableFunc(out, func(a, b Event) int {
		return cmp.Or(cmp.Compare(b.To, a.To), cmp.Compare(b.From, a.From), cmp.Compare(a.Title, b.Title))
	})
	return out
}

func (l *Library) Event(id string, birthdays map[string]string) (Event, bool) {
	events := l.Events(birthdays)
	i := slices.IndexFunc(events, func(e Event) bool { return e.ID == id })
	if i < 0 {
		return Event{}, false
	}
	return events[i], true
}

// merge keeps the same videos from showing twice: a trip named after an
// occasion joins it, an occasion within one trip is left to the trip, and
// a trip or occasion that is exactly a birthday is left to the birthday.
func merge(birthdays, occasions, trips []group) []group {
	isBirthday := func(g group) bool {
		return slices.ContainsFunc(birthdays, func(b group) bool { return len(b.videos) == len(g.videos) && allIn(b.videos, g.videos) })
	}
	var kept []group
	for _, t := range trips {
		if i := slices.IndexFunc(occasions, func(o group) bool { return o.title == t.title }); i >= 0 {
			occasions[i].videos = union(occasions[i].videos, t.videos)
		} else if !isBirthday(t) {
			kept = append(kept, t)
		}
	}
	occasions = slices.DeleteFunc(occasions, func(o group) bool {
		return isBirthday(o) || slices.ContainsFunc(kept, func(t group) bool { return allIn(o.videos, t.videos) })
	})
	return slices.Concat(birthdays, occasions, kept)
}

func allIn(inner, outer []*Video) bool {
	return !slices.ContainsFunc(inner, func(v *Video) bool { return !slices.Contains(outer, v) })
}

func union(a, b []*Video) []*Video {
	out := slices.Clone(a)
	for _, v := range b {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, newestFirst)
	return out
}

// trips: runs of videos filmed on known days close together, in one
// country. Caller holds l.mu.
func (l *Library) trips() []group {
	var out []group
	var run []*Video
	flush := func() {
		if len(run) >= tripMin {
			out = append(out, group{run[len(run)-1].Date + "_" + run[0].Date, l.tripTitle(run), slices.Clone(run)})
		}
		run = run[:0]
	}
	for _, v := range l.videos { // newest first
		if !IsDay(v.Date) { // a month or a year can't say which outing it was
			continue
		}
		if len(run) > 0 && !sameTrip(run, v) {
			flush()
		}
		run = append(run, v)
	}
	flush()
	return out
}

// sameTrip: run is newest first and v is older than all of it.
func sameTrip(run []*Video, v *Video) bool {
	prev, first := day(run[len(run)-1].Date), day(run[0].Date)
	if prev.Sub(day(v.Date)) > eventGap || first.Sub(day(v.Date)) > eventMaxDays*24*time.Hour {
		return false
	}
	a, b := country(run[len(run)-1].Place), country(v.Place)
	return a == "" || b == "" || a == b
}

func day(date string) time.Time { t, _ := time.Parse(time.DateOnly, date); return t }

func country(place string) string {
	_, c, _ := strings.Cut(place, ", ")
	return c
}

// tripTitle is named after an occasion only if it covers the whole trip: a
// week's trip that starts on Halloween isn't "Halloween". run is newest
// first.
func (l *Library) tripTitle(run []*Video) string {
	from, to := day(run[len(run)-1].Date), day(run[0].Date)
	name, year, ok := calendar.Broad(from, l.opt.Language)
	if end, _, _ := calendar.Broad(to, l.opt.Language); ok && end == name {
		return name + " " + strconv.Itoa(year)
	}
	towns := map[string]int{}
	for _, v := range run {
		if town, _, _ := strings.Cut(v.Place, ","); town != "" {
			towns[town]++
		}
	}
	title := calendar.DateRange(from, to, l.opt.Language)
	if t := mostFirst(towns); len(t) > 0 {
		title = t[0] + " · " + title
	}
	return title
}

// occasions: videos of the same occasion in the same year. Caller holds l.mu.
func (l *Library) occasions() []group {
	return grouped(l.videos, occasionMin, func(v *Video) []string {
		if title, ok := l.occasion(v); ok {
			return []string{title}
		}
		return nil
	})
}

// occasion names the occasion v was filmed at, from its day, or from its
// title when its date is vague.
func (l *Library) occasion(v *Video) (title string, ok bool) {
	date := v.filmed()
	when, last, ok := dateSpan(date)
	if ok && !IsDay(date) {
		when, ok = calendar.Mentioned(naming(v), when, last)
	}
	if !ok {
		return "", false
	}
	name, year, ok := calendar.Broad(when, l.opt.Language)
	return name + " " + strconv.Itoa(year), ok
}

// naming is what v is called, folded: its title, folder and tags.
func naming(v *Video) string {
	return words.Fold(strings.Join([]string{v.Title, v.Path, strings.Join(v.Tags, " ")}, " "))
}

type birthday struct {
	name string
	born time.Time
}

// birthdays: the videos of each birthday, one is enough. Caller holds l.mu.
func (l *Library) birthdays(dates map[string]string) []group {
	var people []birthday
	for name, date := range dates {
		if born, err := time.Parse(time.DateOnly, date); err == nil {
			people = append(people, birthday{name, born})
		}
	}
	slices.SortFunc(people, func(a, b birthday) int { return strings.Compare(a.name, b.name) })
	return grouped(l.videos, 1, func(v *Video) (titles []string) {
		for _, p := range celebrated(v, people, l.opt.Language) {
			titles = append(titles, calendar.Birthday(p.name, p.age, l.opt.Language))
		}
		return titles
	})
}

type turning struct {
	name string
	age  int
}

// celebrated: whose birthday v is. Someone in it, filmed within a few days
// of theirs; or someone its title names, if it says it's a birthday and its
// date leaves only one of theirs.
func celebrated(v *Video, people []birthday, lang string) (out []turning) {
	first, last, ok := dateSpan(v.filmed())
	if !ok {
		return nil
	}
	text := naming(v)
	var named []birthday
	if calendar.SaysBirthday(text, lang) {
		for _, p := range people {
			if words.Has(text, words.Fold(p.name)) || ContainsFold(v.People, p.name) && words.Has(text, words.Fold(firstName(p.name))) {
				named = append(named, p)
			}
		}
	}
	exact := first.Equal(last)
	if len(named) > 1 && last.Sub(first) > 31*24*time.Hour {
		named = nil // "Ana's birthday, with Biel", some time in 1996: whose?
	}
	for _, p := range people {
		from, to := first, last
		switch {
		case slices.Contains(named, p) && exact:
			from, to = first.Add(-birthdayNamed), last.Add(birthdayNamed)
		case slices.Contains(named, p):
		case exact && ContainsFold(v.People, p.name):
			from, to = first.Add(-birthdayNear), last.Add(birthdayNear)
		default:
			continue
		}
		if age, ok := turns(p.born, from, to); ok {
			out = append(out, turning{p.name, age})
		}
	}
	return out
}

func firstName(name string) string {
	first, _, _ := strings.Cut(name, " ")
	return first
}

// turns: the age someone born on born turns between from and to, if they
// have exactly one birthday then.
func turns(born, from, to time.Time) (age int, ok bool) {
	found := 0
	for y := max(from.Year(), born.Year()); y <= to.Year(); y++ {
		if b := time.Date(y, born.Month(), born.Day(), 0, 0, 0, 0, time.UTC); !b.Before(from) && !b.After(to) {
			age, found = y-born.Year(), found+1
		}
	}
	return age, found == 1
}

// grouped puts videos under the titles titlesOf gives them, keeping groups
// of at least atLeast videos, in the order first seen.
func grouped(videos []*Video, atLeast int, titlesOf func(*Video) []string) []group {
	var out []group
	at := map[string]int{}
	for _, v := range videos {
		for _, title := range titlesOf(v) {
			i, ok := at[title]
			if !ok {
				i = len(out)
				at[title] = i
				out = append(out, group{id: Slug(title), title: title})
			}
			out[i].videos = append(out[i].videos, v)
		}
	}
	return slices.DeleteFunc(out, func(g group) bool { return len(g.videos) < atLeast })
}

// event: g.videos is newest first.
func event(g group) Event {
	e := Event{ID: g.id, Title: g.title, Count: len(g.videos)}
	people := map[string]int{}
	for _, v := range slices.Backward(g.videos) {
		if e.Thumb == "" {
			e.Thumb = v.Thumb
		}
		for _, p := range v.People {
			people[p]++
		}
		if from := dateStart(v.Date); e.From == "" || from < e.From {
			e.From = from
		}
		e.To = max(e.To, LastDay(v.Date))
		e.Videos = append(e.Videos, v.ID)
	}
	e.People = mostFirst(people)
	return e
}

func mostFirst(counts map[string]int) []string {
	facets := byCount(counts)
	out := make([]string, len(facets))
	for i, f := range facets {
		out[i] = f.Value
	}
	return out
}
