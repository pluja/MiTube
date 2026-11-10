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

// Titles for videos nobody has named. A camera's file name ("DS9100A0",
// "IMG_4821", "VID_20250714_101500") says nothing, so a video is titled,
// in order of preference, by:
//
//  1. its own folder or file name, if that's made of real words;
//  2. the folder it's in ("2009 Crete holidays" → "Crete holidays");
//  3. when and where it was filmed: "Christmas 2002 · Sitges",
//     "14 July 2009", in the library's language;
//  4. if that's unknown too, its file name after all ("Reel 07").
//
// Titles from 2 and 3 are marked Meta.AutoTitle: MiTube improves them once
// it knows more (the camera's date, the place), until someone edits them.

// title picks a title from a video's names (best first), its folder's
// name, and when ("" if unknown) and where it was filmed. auto reports
// that it isn't the video's own name.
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

// refineTitle re-titles a video whose title MiTube made up (or that is
// still just its file name) now that probing knows more. Caller holds the
// meta being updated.
func (l *Library) refineTitle(v *Video, m *Meta) {
	names, folder := v.titleNames()
	if m.TitleModel == "" && (m.AutoTitle || m.Title == cleanName(names[0])) { // an AI's title is better than a date
		m.Title, m.AutoTitle = l.title(names, folder, m.filmed(), m.Place)
	}
}

// titleNames: the names a video's title can come from, and its folder's.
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

// cleanName turns a file or folder name into words: no extension, no
// leading date, separators as spaces, a capital first letter.
// "2025-07-14_crete-beach-day" → "Crete beach day".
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

// meaningful returns cleanName(name) if it has a real word in it, else "".
// A real word has three or more letters, a vowel, and isn't camera or
// folder jargon.
func meaningful(name string) string {
	clean := cleanName(name)
	for _, w := range wordRun.FindAllString(words.Fold(clean), -1) {
		if len(w) >= 3 && strings.ContainsAny(w, "aeiouy") && !jargon[w] {
			return clean
		}
	}
	return ""
}

// jargon: words in camera file names and folder names that say nothing
// about the video.
var jargon = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`img vid mvi mov mpg mts avi dsc dscn dscf dji gopr gopro pxl mah sam imag pict cimg hpim sdc
		rec cap trim pana apple media dcim camera cam roll video videos movie movies clip clips film films untitled new copy
		final export exports edit edits render output recording recordings capture phone mobile backup backups dump import
		imports misc files card library sources source download downloads private shared folder album screen record reel reels tape tapes
		digitized digitised scan scans box`) {
		m[w] = true
	}
	return m
}()
