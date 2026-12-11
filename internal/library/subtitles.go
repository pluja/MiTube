package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"mitube/internal/atomicfile"
	"mitube/internal/usererr"
	"mitube/internal/words"
)

// Cue times are in seconds.
type Cue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

func (v *Video) SubtitleFile() string {
	if v.Subtitles == "" {
		return ""
	}
	return filepath.Join(v.dir, v.Subtitles)
}

// ErrSubtitlesFixed refuses to replace subtitles someone fixed by hand.
var ErrSubtitlesFixed = usererr.Error("Its subtitles were fixed by hand, so they were left as they are.")

// SetSubtitles saves "<video>.<lang>.vtt" next to the video (lang is
// ISO 639-1), a name VLC and most players pick up by themselves. Subtitles
// someone fixed by hand stay: it answers ErrSubtitlesFixed.
func (l *Library) SetSubtitles(id, lang string, cues []Cue) (Video, error) {
	return l.ReplaceSubtitles(id, "", lang, cues)
}

// ReplaceSubtitles is SetSubtitles that also replaces the subtitles fixed
// by hand in the file named fixed, which someone agreed to. Fixed again
// since, under another name, they stay.
func (l *Library) ReplaceSubtitles(id, fixed, lang string, cues []Cue) (Video, error) {
	l.subtitlesMu.Lock()
	defer l.subtitlesMu.Unlock()
	v, ok := l.Find(id)
	switch {
	case !ok:
		return Video{}, ErrNotFound
	case v.SubtitlesEdited && v.Subtitles != fixed:
		return Video{}, ErrSubtitlesFixed
	}
	if lang == "" || strings.ContainsAny(lang, `/\.`) {
		lang = "und" // undetermined
	}
	stem := strings.TrimSuffix(filepath.Base(v.VideoFile()), filepath.Ext(v.VideoFile()))
	name := stem + "." + lang + ".vtt"
	if err := atomicfile.Write(filepath.Join(v.dir, name), webVTT(cues), 0o644); err != nil {
		return Video{}, err
	}
	if v.Subtitles == name && !v.SubtitlesEdited { // made again in the same language: meta.json doesn't change
		return l.reread(id)
	}
	updated, err := l.UpdateMeta(id, func(m *Meta) error { m.Subtitles, m.SubtitlesEdited = name, false; return nil })
	if err == nil && v.Subtitles != "" && v.Subtitles != name {
		os.Remove(v.SubtitleFile()) // once meta.json no longer names it
	}
	return updated, err
}

// MaxSubtitleLine is the longest line someone may write in subtitles, in
// letters.
const MaxSubtitleLine = 500

// LineFix is someone's words for a line of a video's subtitles.
type LineFix struct {
	Line int    `json:"line"` // its place among the Transcript's lines, from 0
	Text string `json:"text"` // empty takes the line out
}

var errSubtitlesChanged = usererr.Error("These subtitles changed while you were fixing them. Cancel, then fix them again.")

// FixSubtitles puts someone's words in lines of a video's subtitles,
// keeping their times, and adds to history.json that by fixed them, and
// how many lines. version is the Transcript's the fixes are for: if the
// subtitles changed since, they're refused. The fixed subtitles get a name
// they never had (see fixedName), so browsers that kept the old ones fetch
// them again.
func (l *Library) FixSubtitles(id, version string, fixes []LineFix, by Author) (Video, error) {
	l.subtitlesMu.Lock()
	defer l.subtitlesMu.Unlock()
	v, ok := l.Find(id)
	if !ok {
		return Video{}, ErrNotFound
	}
	t, err := v.Transcript()
	if err != nil {
		return Video{}, err
	}
	if t.Version != version {
		return Video{}, errSubtitlesChanged
	}
	lines, fixed, err := fixLines(t.Lines, fixes)
	if err != nil || fixed == 0 {
		return v, err
	}
	name, err := v.fixedName()
	if err != nil {
		return Video{}, err
	}
	file := filepath.Join(v.dir, name)
	if err := atomicfile.Write(file, webVTT(lines), 0o644); err != nil {
		return Video{}, err
	}
	updated, failed := l.updateMetas([]string{id}, subtitlesFixed(by, fixed), func(_ string, m *Meta) error {
		if m.Subtitles != v.Subtitles {
			return errSubtitlesChanged
		}
		m.Subtitles, m.SubtitlesEdited = name, true
		return nil
	})
	if err := failed[id]; err != nil {
		os.Remove(file)
		return Video{}, err
	}
	if err := os.Remove(v.SubtitleFile()); err != nil {
		log.Printf("library: %s: the subtitles before the fix are still there: %v", id, err)
	}
	return updated[id], nil
}

// fixLines puts fixes in lines, and counts the lines they change.
func fixLines(lines []Cue, fixes []LineFix) (fixed []Cue, changed int, err error) {
	fixed = slices.Clone(lines)
	seen := map[int]bool{}
	for _, f := range fixes {
		if f.Line < 0 || f.Line >= len(lines) || seen[f.Line] {
			return nil, 0, usererr.Error("Those aren't the lines of these subtitles. Cancel, then fix them again.")
		}
		seen[f.Line] = true
		text := strings.Join(strings.Fields(f.Text), " ")
		switch {
		case utf8.RuneCountInString(text) > MaxSubtitleLine:
			return nil, 0, usererr.Error(fmt.Sprintf("Keep each line under %d characters.", MaxSubtitleLine))
		case text == lines[f.Line].Text:
			continue
		}
		fixed[f.Line].Text = text
		changed++
	}
	return slices.DeleteFunc(fixed, func(c Cue) bool { return c.Text == "" }), changed, nil
}

// fixedName is a name the video's subtitles never had, for them fixed by
// hand: "video.edit1.es.vtt", then "video.edit2.es.vtt". Players read its
// language at the end, as in "video.es.vtt", and it stays as the old name
// put it ("video.russian.vtt" becomes "video.edit1.russian.vtt"). Caller
// holds l.subtitlesMu, so nobody takes the name meanwhile.
func (v *Video) fixedName() (string, error) {
	stem := strings.TrimSuffix(filepath.Base(v.VideoFile()), filepath.Ext(v.VideoFile()))
	n, lang := 1, v.SubtitlesLanguage()
	if named, ok := strings.CutPrefix(strings.TrimSuffix(v.Subtitles, ".vtt"), stem+"."); ok {
		lang = named
		if mark, rest, found := strings.Cut(named, "."); found && strings.HasPrefix(mark, "edit") {
			if last, err := strconv.Atoi(strings.TrimPrefix(mark, "edit")); err == nil {
				n, lang = last+1, rest
			}
		}
	}
	for ; ; n++ {
		name := fmt.Sprintf("%s.edit%d.%s.vtt", stem, n, lang)
		_, err := os.Stat(filepath.Join(v.dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// SubtitlesLanguage is the language the subtitles' file name ends in, as
// players read it: "es" of "video.es.vtt", or "und" when it names none.
func (v *Video) SubtitlesLanguage() string {
	name := strings.TrimSuffix(v.Subtitles, ".vtt")
	dot := strings.LastIndex(name, ".")
	if lang := name[dot+1:]; dot >= 0 && len(lang) >= 2 && len(lang) <= 3 && strings.Trim(lang, "abcdefghijklmnopqrstuvwxyz") == "" {
		return lang
	}
	return "und"
}

// reread takes in the video's subtitles, written again under the same name.
func (l *Library) reread(id string) (Video, error) {
	v, ok := l.Find(id)
	if !ok {
		return Video{}, ErrNotFound
	}
	read := v.readSpeech()
	l.mu.Lock()
	if v := l.lookup(id); v != nil && v.Subtitles == read.file {
		v.useSpeech(read)
	}
	l.mu.Unlock()
	if v, ok = l.Find(id); !ok {
		return Video{}, ErrNotFound
	}
	return v, nil
}

func webVTT(cues []Cue) []byte {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	if len(cues) == 0 {
		b.WriteString("\nNOTE No speech found.\n")
	}
	for _, c := range cues {
		fmt.Fprintf(&b, "\n%s --> %s\n%s\n", vttTime(c.Start), vttTime(c.End), cueEscaper.Replace(c.Text))
	}
	return []byte(b.String())
}

// WebVTT reads & < > in a cue as markup; escaped, ">" also keeps a typed
// "-->" from reading as times.
var cueEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

var cueTag = regexp.MustCompile(`<[^>]*>`)

// plainText is what a cue's text says: its tags (<i>, <v Ana>) left out and
// "&amp;" as "&". A lone "<", as in "<3", isn't a tag.
func plainText(cue string) string {
	return strings.Join(strings.Fields(html.UnescapeString(cueTag.ReplaceAllString(cue, ""))), " ")
}

func vttTime(sec float64) string {
	ms := int(sec*1000 + 0.5)
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// SubtitleLines is what's said, line by line, with when.
func (v *Video) SubtitleLines() []Cue {
	cues, _ := v.readCues()
	return cues
}

// SubtitleText is what's said, without the times.
func (v *Video) SubtitleText() string { return said(v.SubtitleLines()) }

// Transcript is a video's subtitles line by line, for people to read and
// fix.
type Transcript struct {
	Subtitles string `json:"subtitles"` // the file
	Version   string `json:"version"`   // of its contents, for fixes to say which they're for
	Lines     []Cue  `json:"lines"`
}

var errNoSubtitles = usererr.NotFound("This video has no subtitles.")

func (v *Video) Transcript() (Transcript, error) {
	if v.Subtitles == "" {
		return Transcript{}, errNoSubtitles
	}
	b, err := os.ReadFile(v.SubtitleFile())
	if errors.Is(err, os.ErrNotExist) {
		return Transcript{}, errNoSubtitles
	}
	if err != nil {
		return Transcript{}, err
	}
	sum := sha256.Sum256(b)
	return Transcript{Subtitles: v.Subtitles, Version: hex.EncodeToString(sum[:8]), Lines: append([]Cue{}, parseCues(b)...)}, nil
}

func said(cues []Cue) string {
	lines := make([]string, len(cues))
	for i, c := range cues {
		lines[i] = c.Text
	}
	return strings.Join(lines, " ")
}

func (v *Video) readCues() ([]Cue, error) {
	if v.Subtitles == "" {
		return nil, nil
	}
	b, err := os.ReadFile(v.SubtitleFile())
	if err != nil {
		return nil, err
	}
	return parseCues(b), nil
}

// parseCues takes WebVTT as MiTube writes it, and as other tools do: hours
// left out, settings after the times, a cue on several lines, markup. A cue
// with no text is left out.
func parseCues(b []byte) []Cue {
	var cues []Cue
	for _, block := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n\n") {
		rows := strings.Split(strings.TrimSpace(block), "\n")
		for i, row := range rows {
			from, to, ok := strings.Cut(row, "-->")
			if !ok {
				continue
			}
			if text := plainText(strings.Join(rows[i+1:], " ")); text != "" {
				cues = append(cues, Cue{Start: vttSeconds(from), End: vttSeconds(to), Text: text})
			}
			break
		}
	}
	return cues
}

// vttSeconds reads "01:02:03.500" or "02:03.500", and ignores what follows.
func vttSeconds(stamp string) float64 {
	fields := strings.Fields(stamp)
	if len(fields) == 0 {
		return 0
	}
	var seconds float64
	for _, part := range strings.Split(strings.Replace(fields[0], ",", ".", 1), ":") {
		n, _ := strconv.ParseFloat(part, 64)
		seconds = seconds*60 + n
	}
	return seconds
}

// loadTranscript: caller holds l.mu or owns v.
func (v *Video) loadTranscript() { v.useSpeech(v.readSpeech()) }

// speech is what a video's subtitles say, read for search.
type speech struct {
	file     string // the subtitles read
	gone     bool   // deleted by hand
	said     words.Text
	spokenAt []float64 // when each line starts
}

// readSpeech reads the subtitles v names. It needs no lock, so it can be
// read before the library is locked to take it in.
func (v *Video) readSpeech() speech {
	cues, err := v.readCues()
	s := speech{file: v.Subtitles, gone: errors.Is(err, os.ErrNotExist), spokenAt: make([]float64, len(cues))}
	lines := make([]string, len(cues))
	for i, c := range cues {
		lines[i], s.spokenAt[i] = c.Text, c.Start
	}
	s.said = words.NewLines(lines)
	return s
}

// useSpeech: caller holds l.mu or owns v.
func (v *Video) useSpeech(s speech) {
	if s.gone {
		v.Subtitles, v.SubtitlesEdited = "", false
	}
	v.search[inSpeech], v.spokenAt = s.said, s.spokenAt
	v.Captions = len(s.spokenAt) > 0 // readCues leaves out empty lines
}
