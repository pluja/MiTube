package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mitube/internal/atomicfile"
	"mitube/internal/words"
)

// Subtitles are a WebVTT file next to the video, "<video>.<language>.vtt"
// (e.g. "video.es.vtt"), which VLC and most players pick up by themselves.
// Their text is also searchable.

// Cue is one subtitle: from, to (seconds) and what was said.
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

// SetSubtitles saves a video's subtitles in a language (ISO 639-1).
func (l *Library) SetSubtitles(id, lang string, cues []Cue) (Video, error) {
	l.mu.RLock()
	v := l.lookup(id)
	l.mu.RUnlock()
	if v == nil {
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

// SubtitleText is everything said in the video, as written in its subtitles.
func (v *Video) SubtitleText() string {
	b, err := os.ReadFile(v.SubtitleFile())
	if v.Subtitles == "" || err != nil {
		return ""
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
	return strings.Join(lines, " ")
}

// loadTranscript reads the subtitles' text, for search and to know whether
// there's anything to show. Caller holds l.mu (or owns v).
func (v *Video) loadTranscript() {
	if _, err := os.Stat(v.SubtitleFile()); v.Subtitles != "" && err != nil {
		v.Subtitles = "" // deleted by hand
	}
	text := v.SubtitleText()
	v.transcript = words.Fold(text) // folded once, searched often
	v.Captions = text != ""
}
