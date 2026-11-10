package library

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mitube/internal/calendar"
)

// Event is a run of videos filmed close together: a trip, a party, a
// Christmas. Events aren't stored; they're worked out from the dates (and
// countries) whenever they're asked for, so they follow every edit.
type Event struct {
	ID     string   `json:"id"` // "2009-08-02_2009-08-09"
	Title  string   `json:"title"`
	From   string   `json:"from"`
	To     string   `json:"to"`
	Count  int      `json:"count"`
	Thumb  string   `json:"thumb,omitempty"`
	People []string `json:"people"` // the most filmed first
}

const (
	eventGap     = 24 * time.Hour // a longer pause ends an event
	eventMaxDays = 21             // daily filming at home isn't one long event
	eventMin     = 3              // fewer videos aren't an event
)

// Events lists the events, newest first.
func (l *Library) Events() []Event {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []Event
	var run []*Video
	flush := func() {
		if len(run) >= eventMin {
			out = append(out, l.event(run))
		}
		run = run[:0]
	}
	for _, v := range l.videos { // newest first
		if len(run) > 0 && !sameEvent(run, v) {
			flush()
		}
		run = append(run, v)
	}
	flush()
	return out
}

// Event finds one event by its ID.
func (l *Library) Event(id string) (Event, bool) {
	events := l.Events()
	i := slices.IndexFunc(events, func(e Event) bool { return e.ID == id })
	if i < 0 {
		return Event{}, false
	}
	return events[i], true
}

// sameEvent: v (older) continues the run (newest first).
func sameEvent(run []*Video, v *Video) bool {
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

// event describes a run of videos (newest first). Caller holds l.mu.
func (l *Library) event(run []*Video) Event {
	from, to := run[len(run)-1].Date, run[0].Date
	e := Event{ID: from + "_" + to, From: from, To: to, Count: len(run)}
	people, towns := map[string]int{}, map[string]int{}
	for _, v := range slices.Backward(run) {
		if e.Thumb == "" {
			e.Thumb = v.Thumb
		}
		for _, p := range v.People {
			people[p]++
		}
		if town, _, _ := strings.Cut(v.Place, ","); town != "" {
			towns[town]++
		}
	}
	e.People = mostFirst(people)
	// Named after an occasion only if it covers the whole event: a week's
	// trip that starts on Halloween isn't "Halloween".
	name, year, ok := calendar.Broad(day(from), l.opt.Language)
	if end, _, _ := calendar.Broad(day(to), l.opt.Language); ok && end == name {
		e.Title = name + " " + strconv.Itoa(year)
	} else {
		e.Title = calendar.DateRange(day(from), day(to), l.opt.Language)
		if t := mostFirst(towns); len(t) > 0 {
			e.Title = t[0] + " · " + e.Title
		}
	}
	return e
}

func mostFirst(counts map[string]int) []string {
	out := make([]string, 0, len(counts))
	for k := range counts {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(counts[b]-counts[a], strings.Compare(a, b)) })
	return out
}
