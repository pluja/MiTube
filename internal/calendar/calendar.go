// Package calendar knows the occasions families film (Christmas, Semana
// Santa, Sant Joan, summer…) in seven languages: it turns "Christmas 2002"
// into dates and names a date ("Navidad 2002") when nothing better is known.
package calendar

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mitube/internal/words"
)

var Languages = []string{"en", "es", "ca", "it", "fr", "de", "pt"}

// LanguageNames are the Languages' names in English.
var LanguageNames = map[string]string{"en": "English", "es": "Spanish", "ca": "Catalan", "it": "Italian",
	"fr": "French", "de": "German", "pt": "Portuguese"}

// Southern flips the seasons (summer is December to March).
var Southern = false

type span struct{ from, to time.Time } // inclusive days

func (s span) has(t time.Time) bool { return !t.Before(s.from) && !t.After(s.to) }

type occasion struct {
	names map[string][]string // per language; the first one names it in titles
	// local: languages whose titles use it; nil means every language with a
	// name. Search always understands every name.
	local []string
	// rank: smaller is more specific (a day beats a week), for titles.
	// Months and seasons (rank 3) are only for search.
	rank  int
	spans func(year int) []span
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// An end month before the start month falls in the next year.
func days(m1 time.Month, d1 int, m2 time.Month, d2 int) func(int) []span {
	return func(y int) []span {
		end := y
		if m2 < m1 {
			end++
		}
		return []span{{date(y, m1, d1), date(end, m2, d2)}}
	}
}

func day(m time.Month, d int) func(int) []span { return days(m, d, m, d) }

// easter: days around Easter Sunday, e.g. easter(-7, 1) is Palm Sunday to Easter Monday.
func easter(from, to int) func(int) []span {
	return func(y int) []span {
		e := easterSunday(y)
		return []span{{e.AddDate(0, 0, from), e.AddDate(0, 0, to)}}
	}
}

// easterSunday: the Anonymous Gregorian algorithm.
func easterSunday(y int) time.Time {
	a, b, c := y%19, y/100, y%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	return date(y, time.Month(month), (h+l-7*m+114)%31+1)
}

func nthWeekday(n int, wd time.Weekday, m time.Month) func(int) []span {
	return func(y int) []span {
		t := date(y, m, 1)
		t = t.AddDate(0, 0, (int(wd)-int(t.Weekday())+7)%7+7*(n-1))
		return []span{{t, t}}
	}
}

// oktoberfest starts on the first Saturday from 16 September and ends on
// the first Sunday of October, or on 3 October if that's later.
func oktoberfest(y int) []span {
	start := date(y, time.September, 16)
	start = start.AddDate(0, 0, (int(time.Saturday)-int(start.Weekday())+7)%7)
	end := date(y, time.October, 1)
	end = end.AddDate(0, 0, (7-int(end.Weekday()))%7)
	if end.Day() < 3 {
		end = date(y, time.October, 3)
	}
	return []span{{start, end}}
}

// season: northern dates; Southern shifts them by half a year. Winter is
// the start and the end of its year.
func season(northFrom, northTo [2]int) func(int) []span {
	return func(y int) []span {
		from, to := northFrom, northTo
		if Southern {
			from, to = [2]int{(from[0]+5)%12 + 1, from[1]}, [2]int{(to[0]+5)%12 + 1, to[1]}
		}
		if to[0] < from[0] { // crosses New Year
			return []span{{date(y, 1, 1), date(y, time.Month(to[0]), to[1])}, {date(y, time.Month(from[0]), from[1]), date(y, 12, 31)}}
		}
		return []span{{date(y, time.Month(from[0]), from[1]), date(y, time.Month(to[0]), to[1])}}
	}
}

func month(m time.Month) func(int) []span {
	return func(y int) []span { return []span{{date(y, m, 1), date(y, m+1, 0)}} }
}

func Year(word string) (int, bool) {
	y, err := strconv.Atoi(word)
	return y, err == nil && len(word) == 4 && y >= 1900 && y <= 2100
}

// Match expects a folded query (words.Fold). rest is the query without the
// occasions and year it names, phrases are those names (for videos whose text
// says them instead), and when is nil if the query names no time.
func Match(query string) (rest string, phrases []string, when func(time.Time) bool) {
	rest = " " + query + " "
	var found []*occasion
	for _, n := range allNames { // longest first: "nit de nadal" before "nadal"
		if strings.Contains(rest, " "+n.name+" ") {
			rest = strings.Replace(rest, " "+n.name+" ", " ", 1)
			found = append(found, n.o)
			phrases = append(phrases, n.name)
		}
	}
	year := 0
	var others []string
	for _, w := range strings.Fields(rest) {
		if y, ok := Year(w); ok && year == 0 {
			year = y
			phrases = append(phrases, w)
		} else {
			others = append(others, w)
		}
	}
	rest = strings.Join(others, " ")
	switch {
	case len(found) == 0 && year == 0:
		return rest, nil, nil
	case len(found) == 0:
		return rest, phrases, func(t time.Time) bool { return t.Year() == year }
	}
	return rest, phrases, func(t time.Time) bool {
		for _, o := range found {
			// An occasion "of" a year can end in the next (Christmas runs into January).
			for _, y := range []int{t.Year(), t.Year() - 1} {
				if year != 0 && y != year {
					continue
				}
				for _, s := range o.spans(y) {
					if s.has(t) {
						return true
					}
				}
			}
		}
		return false
	}
}

// Mentioned finds the occasion a folded text names ("dinar de nadal") that
// was on between from and to, and a day of it to name it by (see Broad).
// Months and seasons say too little, and a span holding more than one
// (1975–1982) can't say which.
func Mentioned(text string, from, to time.Time) (day time.Time, ok bool) {
	for _, n := range allNames { // longest first
		if n.o.rank >= 3 || !words.Has(text, n.name) {
			continue
		}
		var starting, overlapping []time.Time
		for y := from.Year() - 1; y <= to.Year(); y++ {
			for _, s := range n.o.spans(y) {
				if s.to.Before(from) || s.from.After(to) {
					continue
				}
				first := s.from
				if first.Before(from) {
					first = from
				}
				overlapping = append(overlapping, first)
				if !s.from.Before(from) {
					starting = append(starting, first)
				}
			}
		}
		switch {
		case len(starting) == 1:
			return starting[0], true
		case len(starting) == 0 && len(overlapping) == 1:
			return overlapping[0], true
		}
	}
	return time.Time{}, false
}

// Name picks the most specific occasion ("Christmas Eve") and the year it
// belongs to (2002 for 3 January 2003). Months and seasons don't count.
func Name(t time.Time, lang string) (name string, year int, ok bool) {
	return pick(t, lang, func(rank, best int) bool { return rank < best })
}

// Broad is like Name but picks the broadest occasion ("Christmas" rather
// than "Christmas Eve").
func Broad(t time.Time, lang string) (name string, year int, ok bool) {
	return pick(t, lang, func(rank, best int) bool { return rank > best })
}

func pick(t time.Time, lang string, better func(rank, best int) bool) (name string, year int, ok bool) {
	best := -1
	for _, o := range occasions {
		names := o.names[lang]
		if o.rank >= 3 || ok && !better(o.rank, best) || len(names) == 0 || o.local != nil && !slices.Contains(o.local, lang) {
			continue
		}
		for _, y := range []int{t.Year(), t.Year() - 1} {
			for _, s := range o.spans(y) {
				if s.has(t) {
					name, year, best, ok = names[0], y, o.rank, true
				}
			}
		}
	}
	return name, year, ok
}

// Themes: what a day is about, most telling first: an occasion on it or in
// the week after, the summer, then the month. Capitalized, for titles.
func Themes(t time.Time, lang string) (out []string) {
	for d := range 8 {
		if name, _, ok := Broad(t.AddDate(0, 0, d), lang); ok && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if _, ok := monthNames[lang]; !ok {
		lang = "en"
	}
	if slices.ContainsFunc(summer.spans(t.Year()), func(s span) bool { return s.has(t) }) {
		out = append(out, capitalized(summer.names[lang][0]))
	}
	return append(out, capitalized(monthNames[lang][t.Month()-1][0]))
}

func capitalized(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// LongDate writes a date out: "14 July 2009", "14 de julio de 2009",
// "14 d'agost de 2009", "14. Juli 2009".
func LongDate(t time.Time, lang string) string {
	m, ok := monthNames[lang]
	if !ok {
		lang, m = "en", monthNames["en"]
	}
	name, d, y := m[t.Month()-1][0], strconv.Itoa(t.Day()), strconv.Itoa(t.Year())
	switch lang {
	case "es", "pt":
		return d + " de " + name + " de " + y
	case "ca":
		if strings.ContainsRune("ao", rune(name[0])) { // d'agost, d'abril, d'octubre
			return d + " d'" + name + " de " + y
		}
		return d + " de " + name + " de " + y
	case "de":
		return d + ". " + name + " " + y
	}
	return d + " " + name + " " + y
}

// DateRange writes two dates out briefly: "2–9 August 2009",
// "2.–9. August 2009", or "28 July 2009 – 3 August 2009".
func DateRange(from, to time.Time, lang string) string {
	switch {
	case from.Equal(to):
		return LongDate(to, lang)
	case from.Year() == to.Year() && from.Month() == to.Month():
		d := strconv.Itoa(from.Day())
		if lang == "de" {
			d += "."
		}
		return d + "–" + LongDate(to, lang)
	}
	return LongDate(from, lang) + " – " + LongDate(to, lang)
}

// Folded, longest first.
type namedOccasion struct {
	name string
	o    *occasion
}

var allNames = func() []namedOccasion {
	var out []namedOccasion
	for i := range occasions {
		for _, names := range occasions[i].names {
			for _, n := range names {
				out = append(out, namedOccasion{words.Fold(n), &occasions[i]})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b namedOccasion) int { return len(b.name) - len(a.name) })
	return out
}()
