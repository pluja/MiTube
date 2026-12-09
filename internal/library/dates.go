package library

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A video's date holds as much as is known, so an old film is never given
// a day nobody remembers:
//
//	2009-08-02   a day
//	1997-12      a month
//	1990         a year
//	1985/1992    from one to another of these (ISO 8601 intervals)
//
// Videos sort and are filed under their first possible day. Only a day
// takes part in "on this day" and events.

// The earliest year a name or an edit may give: home movies start in the
// 1890s. Camera clocks have their own, later limit (plausible).
const firstYear = 1850

var (
	dashes  = regexp.MustCompile(`\s*(?:/|–|—|\s-\s)\s*`)
	years   = regexp.MustCompile(`^(\d{4})-(\d{4})$`)
	decade  = regexp.MustCompile(`^(\d{3}0)'?s$`)
	layouts = map[int]string{4: "2006", 7: "2006-01", 10: time.DateOnly}
)

// NormalizeDate turns a date as people write it ("1985-1992", "1990s",
// "1997-12-25") into the stored form, or reports false.
func NormalizeDate(s string) (string, bool) {
	s = dashes.ReplaceAllString(strings.TrimSpace(s), "/")
	s = years.ReplaceAllString(s, "$1/$2")
	if m := decade.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		s = m[1] + "/" + strconv.Itoa(y+9)
	}
	from, to, ok := strings.Cut(s, "/")
	if ok && from == to {
		s = from
	}
	first, _, valid := dateSpan(s)
	if !valid || first.Year() < firstYear || first.After(time.Now().Add(48*time.Hour)) {
		return "", false
	}
	return s, true
}

// dateSpan is the first and last day a stored date can mean.
func dateSpan(date string) (first, last time.Time, ok bool) {
	from, to, isRange := strings.Cut(date, "/")
	first, last, ok = datePoint(from)
	if ok && isRange {
		var end time.Time
		_, end, ok = datePoint(to)
		ok = ok && !end.Before(first)
		last = end
	}
	return first, last, ok
}

func datePoint(s string) (first, last time.Time, ok bool) {
	layout, known := layouts[len(s)]
	t, err := time.Parse(layout, s)
	if !known || err != nil {
		return time.Time{}, time.Time{}, false
	}
	switch len(s) {
	case 4:
		return t, t.AddDate(1, 0, -1), true
	case 7:
		return t, t.AddDate(0, 1, -1), true
	}
	return t, t, true
}

// LastDay is the last day a date can mean, YYYY-MM-DD, or "" for none.
func LastDay(date string) string {
	if _, last, ok := dateSpan(date); ok {
		return last.Format(time.DateOnly)
	}
	return ""
}

// IsDay: the date is one known day, not a month, year or span.
// Age is how old someone born on birthday (YYYY-MM-DD) is on date, which
// may be vague: "6", or "4–5" when it spans a birthday. Empty when either
// isn't known, or before they were born.
func Age(birthday, date string) string {
	born, err := time.Parse(time.DateOnly, birthday)
	first, last, ok := dateSpan(date)
	if err != nil || !ok || last.Before(born) {
		return ""
	}
	youngest, oldest := max(0, yearsBetween(born, first)), yearsBetween(born, last)
	if youngest == oldest {
		return strconv.Itoa(oldest)
	}
	return fmt.Sprintf("%d–%d", youngest, oldest)
}

func yearsBetween(from, to time.Time) int {
	years := to.Year() - from.Year()
	if to.Month() < from.Month() || to.Month() == from.Month() && to.Day() < from.Day() {
		years--
	}
	return years
}

// IsDay: date is one day that exists; a meta.json edited by hand may hold
// "2001-02-29".
func IsDay(date string) bool {
	_, err := time.Parse(time.DateOnly, date)
	return err == nil
}

// yearOf is the year a date is filed under.
func yearOf(date string) string { return date[:min(4, len(date))] }

// dateStart is a date's first possible day, YYYY-MM-DD, to sort and file it by.
func dateStart(date string) string {
	from, _, _ := strings.Cut(date, "/")
	switch len(from) {
	case 4:
		return from + "-01-01"
	case 7:
		return from + "-01"
	}
	return from
}

// within: day (YYYY-MM-DD) falls inside a date that isn't a single day, so
// it may make it exact (a camera's clock in a video filed under "1997").
func within(day, date string) bool {
	first, last, ok := dateSpan(date)
	t, err := time.Parse(time.DateOnly, day)
	return ok && !IsDay(date) && err == nil && !t.Before(first) && !t.After(last)
}

// dayInName matches a full date the way people and phones put it anywhere
// in a name: "2025-07-14_crete", "VID_20250714_101500", "PXL_20250714…",
// "20250714_101500", "WhatsApp Video 2025-07-14 at 10.15.00".
var dayInName = regexp.MustCompile(`(?:^|\D)((?:18|19|20)\d\d)[-_.]?(0[1-9]|1[0-2])[-_.]?(0[1-9]|[12]\d|3[01])(?:\D|$)`)

// A month, year, decade or years, at the start of a name ("1990 Sledging",
// "1985-1992_trip") or as a word of its own ("Christmas 1997"). A number
// inside a word, like IMG_1997, is a camera's counter, not a year.
const vagueDate = `((?:18|19|20)\d\d(?:'?s|\s*[-–]\s*(?:18|19|20)\d\d|[-_.](?:0[1-9]|1[0-2]))?)`

var (
	vagueAtStart = regexp.MustCompile(`^` + vagueDate + `(?:[\s_.-]|$)`)
	vagueWord    = regexp.MustCompile(`(?:^|[\s(\[,])` + vagueDate + `(?:$|[\s)\],])`)
)

// nameDate reads a date from the first of names that has one, else from a
// folder named only a date (a year folder), else it is the file's age, and
// guessed.
func nameDate(names []string, folder string, fallback time.Time) (date string, guessed bool) {
	for _, name := range names {
		if d, ok := dateInName(extension.ReplaceAllString(name, "")); ok {
			return d, false
		}
	}
	if d, ok := NormalizeDate(folder); ok {
		return d, false
	}
	return fallback.Format(time.DateOnly), true
}

func dateInName(name string) (string, bool) {
	if m := dayInName.FindStringSubmatch(name); m != nil {
		if d, ok := NormalizeDate(m[1] + "-" + m[2] + "-" + m[3]); ok {
			return d, true
		}
	}
	for _, re := range []*regexp.Regexp{vagueAtStart, vagueWord} {
		if m := re.FindStringSubmatch(name); m != nil {
			if d, ok := NormalizeDate(strings.NewReplacer("_", "-", ".", "-").Replace(m[1])); ok {
				return d, true
			}
		}
	}
	return "", false
}
