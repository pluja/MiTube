package server

import (
	"cmp"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"mitube/internal/auth"
	"mitube/internal/library"
)

const (
	homeRow      = 12
	homeEvents   = 10
	birthdaySoon = 14 * 24 * time.Hour
	justAdded    = 30 * 24 * time.Hour
)

// home is everything the home page shows. The client sends its date, so
// "today" is the viewer's, not the server's.
func (s *Server) home(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	q := r.URL.Query()
	today := q.Get("date")
	t, err := time.Parse(time.DateOnly, today)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Send today's date as YYYY-MM-DD.")
		return
	}
	all, _ := s.lib.List(library.Query{})

	// Picks: random memories for the top of the page, favouring the ones
	// nobody has watched yet.
	var picks, unseen []library.Video
	unwatched := 0
	for _, i := range rand.Perm(len(all)) {
		v := all[i]
		seen := s.social.Views(v.Dir()) > 0
		if !seen {
			unwatched++
		}
		switch {
		case v.Thumb != "" && len(picks) < homeRow && (!seen || rand.IntN(4) == 0):
			picks = append(picks, v)
		case !seen && len(unseen) < homeRow:
			unseen = append(unseen, v)
		}
	}

	// The page sends the random parts it shows, so a refresh keeps them as
	// they are now: less what's gone or, for the unwatched, watched since.
	// One with nothing left is drawn again.
	byID := make(map[string]library.Video, len(all))
	for _, v := range all {
		byID[v.ID] = v
	}
	if shown := stillShown(q["pick"], byID, func(v library.Video) bool { return v.Thumb != "" }); len(shown) > 0 {
		picks = shown
	}
	if shown := stillShown(q["unwatched"], byID, func(v library.Video) bool { return s.social.Views(v.Dir()) == 0 }); len(shown) > 0 {
		unseen = shown
	}

	var added []library.Video
	for _, v := range all {
		if at, err := time.Parse(time.RFC3339, v.Added); err == nil && t.Sub(at) < justAdded {
			added = append(added, v)
		}
	}
	slices.SortStableFunc(added, func(a, b library.Video) int { return strings.Compare(b.Added, a.Added) })

	birthdays := s.people.Birthdays()
	events := s.lib.Events(birthdays)
	if shown := shownEvents(q["event"], events); len(shown) > 0 {
		events = shown
	} else {
		rand.Shuffle(len(events), func(i, j int) { events[i], events[j] = events[j], events[i] })
	}

	onThisDay, exact := s.lib.OnThisDay(today)
	theme, throughTheYears := s.lib.ThroughTheYears(today)
	writeJSON(w, map[string]any{
		"picks":           s.cards(picks),
		"onThisDay":       map[string]any{"items": s.cards(onThisDay), "exact": exact},
		"throughTheYears": map[string]any{"name": theme, "items": s.cards(throughTheYears)},
		"birthday":        s.upcomingBirthday(t, birthdays),
		"unwatched":       map[string]any{"total": unwatched, "items": s.cards(unseen)},
		"events":          nonNil(events[:min(homeEvents, len(events))]),
		"added":           s.cards(added[:min(homeRow, len(added))]),
	})
}

// stillShown is the videos with these ids, in that order, that are still in
// the library and still fit.
func stillShown(ids []string, byID map[string]library.Video, fits func(library.Video) bool) []library.Video {
	var out []library.Video
	for _, id := range ids[:min(len(ids), homeRow)] {
		if v, ok := byID[id]; ok && fits(v) {
			out = append(out, v)
		}
	}
	return out
}

// shownEvents is the events with these ids, in that order, that still are.
func shownEvents(ids []string, events []library.Event) []library.Event {
	var out []library.Event
	for _, id := range ids[:min(len(ids), homeEvents)] {
		if i := slices.IndexFunc(events, func(e library.Event) bool { return e.ID == id }); i >= 0 {
			out = append(out, events[i])
		}
	}
	return out
}

// upcomingBirthday is the first birthday within a fortnight, with a video
// from each year of that person's life; nil if none has enough of them.
func (s *Server) upcomingBirthday(today time.Time, birthdays map[string]string) map[string]any {
	type upcoming struct {
		name  string
		on    time.Time
		turns int
	}
	var soon []upcoming
	for name, date := range birthdays {
		born, err := time.Parse(time.DateOnly, date)
		if err != nil || born.After(today) {
			continue
		}
		on := time.Date(today.Year(), born.Month(), born.Day(), 0, 0, 0, 0, time.UTC)
		if on.Before(today) {
			on = on.AddDate(1, 0, 0)
		}
		if on.Sub(today) <= birthdaySoon {
			soon = append(soon, upcoming{name, on, on.Year() - born.Year()})
		}
	}
	slices.SortFunc(soon, func(a, b upcoming) int { return cmp.Or(a.on.Compare(b.on), strings.Compare(a.name, b.name)) })
	for _, p := range soon {
		if items := s.lib.YearByYear(p.name); len(items) >= 3 {
			return map[string]any{"name": p.name, "on": p.on.Format(time.DateOnly), "turns": p.turns, "items": s.cards(items)}
		}
	}
	return nil
}
