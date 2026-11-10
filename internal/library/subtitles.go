package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mitube/internal/atomicfile"
	"mitube/internal/words"
)

// Cue times are in seconds.
type Cue struct {
	Start, End float64
	Text       string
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
	if old := v.SubtitleFile(); old != "" && v.Subtitles != name {
		os.Remove(old)
	}
	return l.UpdateMeta(id, func(m *Meta) error { m.Subtitles = name; return nil })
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

// SubtitleText is what's said, without the times.
func (v *Video) SubtitleText() string {
	text, _ := v.readSubtitles()
	return text
}

func (v *Video) readSubtitles() (string, error) {
	if v.Subtitles == "" {
		return "", nil
	}
	b, err := os.ReadFile(v.SubtitleFile())
	if err != nil {
		return "", err
	}
	var lines []string
	for _, block := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n\n") {
		rows := strings.Split(strings.TrimSpace(block), "\n")
		for i, row := range rows {
			if strings.Contains(row, "-->") {
				lines = append(lines, rows[i+1:]...)
				break
			}
		}
	}
	return strings.Join(lines, " "), nil
}

// loadTranscript: caller holds l.mu or owns v.
func (v *Video) loadTranscript() {
	text, err := v.readSubtitles()
	if errors.Is(err, os.ErrNotExist) {
		v.Subtitles = "" // deleted by hand
	}
	v.transcript = words.Fold(text) // folded once, searched often
	v.Captions = text != ""
}
