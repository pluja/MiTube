package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubtitleLinesFromOtherTools(t *testing.T) {
	dir := t.TempDir()
	vtt := "WEBVTT\r\n\r\n1\r\n00:01.500 --> 00:04.000 align:start\r\nHappy birthday,\r\ndear Maya!\r\n\r\n01:02:03,250 --> 01:02:05.000\r\nBlow!\r\n\r\n00:10.000 --> 00:11.000\r\n"
	os.WriteFile(filepath.Join(dir, "video.es.vtt"), []byte(vtt), 0o644)
	v := Video{Meta: Meta{Subtitles: "video.es.vtt"}, dir: dir}
	got := v.SubtitleLines()
	want := []Cue{{1.5, 4, "Happy birthday, dear Maya!"}, {3723.25, 3725, "Blow!"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("lines: %+v", got)
	}
	if text := v.SubtitleText(); text != "Happy birthday, dear Maya! Blow!" {
		t.Errorf("text: %q", text)
	}
}

func TestSubtitlesMadeAgainAreSearched(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Kite", Date: "2010-04-03"}}, map[string]string{"kite": "Higher, higher!"})
	// In the same language, so under the same file name.
	v, err := lib.SetSubtitles("kite", "en", []Cue{{Start: 0, End: 1, Text: "It's stuck in the tree"}})
	if err != nil {
		t.Fatal(err)
	}
	if !v.Captions || v.Subtitles != "video.en.vtt" {
		t.Errorf("subtitles %q, captions %v", v.Subtitles, v.Captions)
	}
	for q, want := range map[string]string{"higher": "", "tree": "kite"} {
		if got := found(lib, Query{Q: q}); got != want {
			t.Errorf("search %q: %q, want %q", q, got, want)
		}
	}
}

func transcriptOf(t *testing.T, lib *Library, id string) Transcript {
	t.Helper()
	v, _ := lib.Get(id)
	tr, err := v.Transcript()
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// Fixed lines keep their times; an emptied one goes. The subtitles get a
// new name, are searched as fixed, and the fix is in the video's history.
func TestFixingSubtitleLines(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Kite", Date: "2010-04-03"}}, nil)
	if _, err := lib.SetSubtitles("kite", "en", []Cue{
		{Start: 0, End: 1, Text: "Hire, hire!"},
		{Start: 1.5, End: 2, Text: "Thanks for watching"},
		{Start: 3, End: 4.25, Text: "It's stuck in the tree"},
	}); err != nil {
		t.Fatal(err)
	}
	before := transcriptOf(t, lib, "kite")
	v, err := lib.FixSubtitles("kite", before.Version, []LineFix{
		{Line: 0, Text: " Higher,\n higher! "},
		{Line: 1, Text: ""},
		{Line: 2, Text: "It's stuck in the tree"}, // as it was
	}, someone)
	if err != nil {
		t.Fatal(err)
	}
	if v.Subtitles != "video.edit1.en.vtt" || !v.Captions {
		t.Errorf("fixed subtitles: %q, captions %v", v.Subtitles, v.Captions)
	}
	b, _ := os.ReadFile(filepath.Join(v.Dir(), v.Subtitles))
	if want := "WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHigher, higher!\n\n00:00:03.000 --> 00:00:04.250\nIt's stuck in the tree\n"; string(b) != want {
		t.Errorf("fixed file:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(v.Dir(), "video.en.vtt")); !os.IsNotExist(err) {
		t.Errorf("the subtitles before the fix are still there: %v", err)
	}
	for q, want := range map[string]string{"higher": "kite", "hire": "", "watching": ""} {
		if got := found(lib, Query{Q: q}); got != want {
			t.Errorf("search %q: %q, want %q", q, got, want)
		}
	}
	h := historyOf(t, lib, "kite")
	if len(h) != 1 || h[0].Field != "subtitles" || h[0].Lines != 2 || h[0].By.Name != someone.Name || h[0].Restorable ||
		value[string](t, h[0].Old, "subtitles") != "video.en.vtt" || value[string](t, h[0].New, "subtitles") != "video.edit1.en.vtt" {
		t.Errorf("history: %+v", h)
	}

	// Fixes for the subtitles as they were are refused.
	if _, err := lib.FixSubtitles("kite", before.Version, []LineFix{{Line: 0, Text: "Up!"}}, someone); err != errSubtitlesChanged {
		t.Errorf("fixing old subtitles: %v", err)
	}
	now := transcriptOf(t, lib, "kite")
	for _, fixes := range [][]LineFix{
		{{Line: 2, Text: "Up"}},
		{{Line: -1, Text: "Up"}},
		{{Line: 0, Text: "Up"}, {Line: 0, Text: "Down"}},
		{{Line: 0, Text: strings.Repeat("a", MaxSubtitleLine+1)}},
		{{Line: 0, Text: "Higher --> higher"}},
	} {
		if _, err := lib.FixSubtitles("kite", now.Version, fixes, someone); err == nil {
			t.Errorf("fixes %v were taken", fixes)
		}
	}
	// Nothing changed: nothing to save.
	if v, err := lib.FixSubtitles("kite", now.Version, []LineFix{{Line: 0, Text: "Higher,  higher!"}}, someone); err != nil || v.Subtitles != "video.edit1.en.vtt" {
		t.Errorf("a fix that changes nothing: %q %v", v.Subtitles, err)
	}
	if v, err := lib.FixSubtitles("kite", now.Version, []LineFix{{Line: 1, Text: "It's stuck in the old tree"}}, someone); err != nil || v.Subtitles != "video.edit2.en.vtt" {
		t.Errorf("fixed again: %q %v", v.Subtitles, err)
	}
	if h := historyOf(t, lib, "kite"); len(h) != 2 || h[0].Lines != 1 {
		t.Errorf("history after two fixes: %+v", h)
	}
}

func TestSubtitlesLanguage(t *testing.T) {
	for name, want := range map[string]string{
		"video.es.vtt": "es", "video.edit3.ca.vtt": "ca", "clip.und.vtt": "und", "video.vtt": "und", "my.video.Spanish.vtt": "und", "": "und",
	} {
		if got := (&Video{Meta: Meta{Subtitles: name}}).SubtitlesLanguage(); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
