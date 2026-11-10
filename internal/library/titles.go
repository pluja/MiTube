package library

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"mitube/internal/calendar"
	"mitube/internal/words"
)

// title: names come best first; date is "" if unknown. auto marks a made-up
// title, which MiTube improves once it knows the camera's date or the
// place, until someone edits it.
func (l *Library) title(names []string, folder, date, place string) (title string, auto bool) {
	for _, n := range names {
		if t := meaningful(n); t != "" {
			return t, false
		}
	}
	if t := meaningful(folder); t != "" {
		return t, true
	}
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return cleanName(names[0]), true
	}
	if name, year, ok := calendar.Name(day, l.opt.Language); ok {
		title = name + " " + strconv.Itoa(year)
	} else {
		title = calendar.LongDate(day, l.opt.Language)
	}
	if town, _, _ := strings.Cut(place, ","); town != "" {
		title += " · " + town
	}
	return title, true
}

func (l *Library) refineTitle(v *Video, m *Meta) {
	names, folder := v.titleNames()
	if m.TitleModel == "" && (m.AutoTitle || m.Title == cleanName(names[0])) { // an AI's title is better than a date
		m.Title, m.AutoTitle = l.title(names, folder, m.filmed(), m.Place)
	}
}

func (v *Video) titleNames() (names []string, folder string) {
	if v.file != "" { // source video: the file, and the folder it's in (not the source itself)
		if strings.Contains(v.Video, "/") {
			folder = filepath.Base(filepath.Dir(v.file))
		}
		return []string{filepath.Base(v.file)}, folder
	}
	if strings.Contains(v.Path, "/") { // not the library folder itself
		folder = filepath.Base(filepath.Dir(v.dir))
	}
	return []string{filepath.Base(v.dir), v.Video}, folder
}

var (
	extension  = regexp.MustCompile(`(?i)\.[a-z0-9]{2,4}$`)
	leadingDay = regexp.MustCompile(`^\d{4}(?:[-_. ]?\d{2}){0,2}(?:[ _.-]+|$)`)
	wordRun    = regexp.MustCompile(`\pL+`)
)

// cleanName: "2025-07-14_crete-beach-day" → "Crete beach day".
func cleanName(name string) string {
	s := extension.ReplaceAllString(name, "")
	if rest := leadingDay.ReplaceAllString(s, ""); rest != "" {
		s = rest
	}
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }), " ")
	if s == "" {
		return name
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func meaningful(name string) string {
	clean := cleanName(name)
	for _, w := range wordRun.FindAllString(words.Fold(clean), -1) {
		if len(w) >= 3 && strings.ContainsAny(w, "aeiouy") && !jargon[w] {
			return clean
		}
	}
	return ""
}

var jargon = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`img vid mvi mov mpg mts avi dsc dscn dscf dji gopr gopro pxl mah sam imag pict cimg hpim sdc
		rec cap trim pana apple media dcim camera cam roll video videos movie movies clip clips film films untitled new copy
		final export exports edit edits render output recording recordings capture phone mobile backup backups dump import
		imports misc files card library sources source download downloads private shared folder album screen record reel reels tape tapes whatsapp telegram signal
		digitized digitised scan scans box`) {
		m[w] = true
	}
	return m
}()
