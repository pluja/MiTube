package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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

// SetSubtitles saves "<video>.<lang>.vtt" next to the video (lang is
// ISO 639-1), a name VLC and most players pick up by themselves.
func (l *Library) SetSubtitles(id, lang string, cues []Cue) (Video, error) {
	v, ok := l.Find(id)
	if !ok {
		return Video{}, ErrNotFound
	}
	if lang == "" || strings.ContainsAny(lang, `/\.`) {
		lang = "und" // undetermined
	}
	stem := strings.TrimSuffix(filepath.Base(v.VideoFile()), filepath.Ext(v.VideoFile()))
	name := stem + "." + lang + ".vtt"
	if err := atomicfile.Write(filepath.Join(v.dir, name), webVTT(cues), 0o644); err != nil {
		return Video{}, err
	}
	if v.Subtitles == name { // made again in the same language: meta.json doesn't change
		return l.reread(id)
	}
	if old := v.SubtitleFile(); old != "" {
		os.Remove(old)
	}
	return l.UpdateMeta(id, func(m *Meta) error { m.Subtitles = name; return nil })
}

func (l *Library) reread(id string) (Video, error) {
	l.mu.Lock()
	if v := l.lookup(id); v != nil {
		v.loadTranscript()
	}
	l.mu.Unlock()
	v, ok := l.Find(id)
	if !ok {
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
		fmt.Fprintf(&b, "\n%s --> %s\n%s\n", vttTime(c.Start), vttTime(c.End), c.Text)
	}
	return []byte(b.String())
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

// Transcript is a video's subtitles line by line, for people to read.
type Transcript struct {
	Subtitles string `json:"subtitles"` // the file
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
	return Transcript{Subtitles: v.Subtitles, Lines: append([]Cue{}, parseCues(b)...)}, nil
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
// left out, settings after the times, a cue on several lines. A cue with
// no text is left out.
func parseCues(b []byte) []Cue {
	var cues []Cue
	for _, block := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n\n") {
		rows := strings.Split(strings.TrimSpace(block), "\n")
		for i, row := range rows {
			from, to, ok := strings.Cut(row, "-->")
			if !ok {
				continue
			}
			if text := strings.Join(rows[i+1:], " "); text != "" {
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
func (v *Video) loadTranscript() {
	cues, err := v.readCues()
	if errors.Is(err, os.ErrNotExist) {
		v.Subtitles = "" // deleted by hand
	}
	lines := make([]string, len(cues))
	v.spokenAt = make([]float64, len(cues))
	for i, c := range cues {
		lines[i], v.spokenAt[i] = c.Text, c.Start
	}
	v.search[inSpeech] = words.NewLines(lines)
	v.Captions = len(cues) > 0 // readCues leaves out empty lines
}
