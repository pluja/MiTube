package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// Subtitles say what was typed, also what WebVTT reads as markup, and are
// read as text: tags left out, "&amp;" as "&". Files MiTube wrote before it
// escaped anything read as they were written.
func TestSubtitlesSayWhatWasTyped(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Kite", Date: "2010-04-03"}}, nil)
	typed := []string{"Love you <3", "a <b> c", "Fish &amp; chips", "Tom & Jerry", "Higher --> higher"}
	cues := make([]Cue, len(typed))
	for i, text := range typed {
		cues[i] = Cue{Start: float64(i), End: float64(i) + 0.5, Text: text}
	}
	v, err := lib.SetSubtitles("kite", "en", cues)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(v.SubtitleFile())
	for _, escaped := range []string{"\nLove you &lt;3\n", "\na &lt;b&gt; c\n", "\nFish &amp;amp; chips\n", "\nTom &amp; Jerry\n", "\nHigher --&gt; higher\n"} {
		if !strings.Contains(string(b), escaped) {
			t.Errorf("the file has no %q:\n%s", escaped, b)
		}
	}
	before := transcriptOf(t, lib, "kite")
	for i, line := range before.Lines {
		if line.Text != typed[i] {
			t.Errorf("line %d: %q, want %q", i, line.Text, typed[i])
		}
	}
	if _, err := lib.FixSubtitles("kite", before.Version, []LineFix{{Line: 0, Text: "Love you <3 & so does Leo"}}, someone); err != nil {
		t.Fatal(err)
	}
	if got := transcriptOf(t, lib, "kite").Lines; len(got) != len(typed) || got[0].Text != "Love you <3 & so does Leo" || got[4].Text != typed[4] {
		t.Errorf("fixed: %+v", got)
	}

	dir := t.TempDir()
	written := "WEBVTT\n\n00:01.000 --> 00:02.000\nI <3 you & Tom\n\n00:03.000 --> 00:04.000\n<i>Hello</i> &amp; <v Ana>bye</v>\n"
	os.WriteFile(filepath.Join(dir, "video.en.vtt"), []byte(written), 0o644)
	older := Video{Meta: Meta{Subtitles: "video.en.vtt"}, dir: dir}
	if got := older.SubtitleLines(); len(got) != 2 || got[0].Text != "I <3 you & Tom" || got[1].Text != "Hello & bye" {
		t.Errorf("an older file and another tool's: %+v", got)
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
	v, _ := lib.Find(id)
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

func TestSubtitlesFixedByHandStayUnlessReplaced(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Kite", Date: "2010-04-03"}}, map[string]string{"kite": "Hire, hire!"})
	v, err := lib.FixSubtitles("kite", transcriptOf(t, lib, "kite").Version, []LineFix{{Line: 0, Text: "Higher, higher!"}}, someone)
	if err != nil || !v.SubtitlesEdited {
		t.Fatalf("fixed: %v %v", v.SubtitlesEdited, err)
	}
	if h := historyOf(t, lib, "kite"); len(h) != 1 || !value[bool](t, h[0].New, "subtitlesEdited") {
		t.Errorf("history: %+v", h)
	}

	if _, err := lib.SetSubtitles("kite", "en", []Cue{{Start: 0, End: 1, Text: "Hire, hire!"}}); err != ErrSubtitlesFixed {
		t.Errorf("made again over the fixes: %v", err)
	}
	if got := transcriptOf(t, lib, "kite"); got.Subtitles != v.Subtitles || got.Lines[0].Text != "Higher, higher!" {
		t.Errorf("after making them again: %+v", got)
	}

	if _, err := lib.ReplaceSubtitles("kite", "video.en.vtt", "en", []Cue{{Start: 0, End: 1, Text: "Hire, hire!"}}); err != ErrSubtitlesFixed {
		t.Errorf("replaced fixes nobody agreed to replace: %v", err)
	}
	v, err = lib.ReplaceSubtitles("kite", "video.edit1.en.vtt", "en", []Cue{{Start: 0, End: 1, Text: "Hire, hire!"}})
	if err != nil || v.Subtitles != "video.en.vtt" || v.SubtitlesEdited {
		t.Fatalf("replaced: %q, fixed by hand %v, %v", v.Subtitles, v.SubtitlesEdited, err)
	}
	if _, err := os.Stat(filepath.Join(v.Dir(), "video.edit1.en.vtt")); !os.IsNotExist(err) {
		t.Errorf("the fixed subtitles are still there: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(v.Dir(), MetaFile)); strings.Contains(string(b), "subtitlesEdited") {
		t.Errorf("meta.json: %s", b)
	}
}

// Subtitles fixed by hand and then deleted by hand leave nothing to protect.
func TestSubtitlesFixedThenDeleted(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Kite", Date: "2010-04-03"}}, map[string]string{"kite": "Hire, hire!"})
	v, err := lib.FixSubtitles("kite", transcriptOf(t, lib, "kite").Version, []LineFix{{Line: 0, Text: "Higher, higher!"}}, someone)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(v.SubtitleFile())
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	if v, err := lib.SetSubtitles("kite", "en", []Cue{{Start: 0, End: 1, Text: "Higher!"}}); err != nil || v.Subtitles != "video.en.vtt" || v.SubtitlesEdited {
		t.Errorf("made again: %q, fixed by hand %v, %v", v.Subtitles, v.SubtitlesEdited, err)
	}
}

func TestImportKeepsSubtitlesFixedByHand(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(sources, "NAS"), 0o755)
	makeClip(t, filepath.Join(sources, "NAS", "kites.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	lib.Wait()
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 1 {
		t.Fatalf("waiting: %d", len(waiting))
	}
	src := waiting[0].ID
	if _, err := lib.SetSubtitles(src, "en", []Cue{{Start: 0, End: 1, Text: "Hire, hire!"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.FixSubtitles(src, transcriptOf(t, lib, src).Version, []LineFix{{Line: 0, Text: "Higher, higher!"}}, someone); err != nil {
		t.Fatal(err)
	}
	got, err := lib.Import(src)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subtitles != "kites.edit1.en.vtt" || !got.SubtitlesEdited {
		t.Errorf("imported subtitles: %q, fixed by hand %v", got.Subtitles, got.SubtitlesEdited)
	}
	if _, err := lib.SetSubtitles(got.ID, "en", []Cue{{Start: 0, End: 1, Text: "Hire, hire!"}}); err != ErrSubtitlesFixed {
		t.Errorf("made again over the imported fixes: %v", err)
	}
}

// Importing waits for subtitles being fixed, and takes them as fixed: a fix
// saved meanwhile would stay behind with the source.
func TestImportWaitsForSubtitlesBeingFixed(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(sources, "NAS"), 0o755)
	makeClip(t, filepath.Join(sources, "NAS", "kites.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	lib.Wait()
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 1 {
		t.Fatalf("waiting: %d", len(waiting))
	}
	src := waiting[0].ID
	if _, err := lib.SetSubtitles(src, "en", []Cue{{Start: 0, End: 1, Text: "Hire, hire!"}}); err != nil {
		t.Fatal(err)
	}

	lib.subtitlesMu.Lock() // as a fix being saved does
	imported := make(chan Video, 1)
	go func() {
		v, err := lib.Import(src)
		if err != nil {
			t.Error(err)
		}
		imported <- v
	}()
	var v Video
	select {
	case v = <-imported:
		t.Error("imported while subtitles were being fixed")
		lib.subtitlesMu.Unlock()
	case <-time.After(500 * time.Millisecond):
		lib.subtitlesMu.Unlock()
		v = <-imported
	}
	if v.Subtitles != "kites.en.vtt" {
		t.Errorf("imported subtitles: %q", v.Subtitles)
	}
}

// Fixed subtitles keep their language as the file named it, even one
// players don't read, rather than become "und".
func TestFixedSubtitlesKeepTheirLanguagesName(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Kite", Date: "2010-04-03"}}, nil)
	v, _ := lib.Find("kite")
	os.WriteFile(filepath.Join(v.Dir(), "video.russian.vtt"), webVTT([]Cue{{Start: 0, End: 1, Text: "Vyshe!"}}), 0o644)
	if _, err := lib.UpdateMeta("kite", func(m *Meta) error { m.Subtitles = "video.russian.vtt"; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"video.edit1.russian.vtt", "video.edit2.russian.vtt"} {
		fixes := []LineFix{{Line: 0, Text: "Vyshe, " + want}}
		if v, err := lib.FixSubtitles("kite", transcriptOf(t, lib, "kite").Version, fixes, someone); err != nil || v.Subtitles != want {
			t.Errorf("fixed: %q %v, want %q", v.Subtitles, err, want)
		}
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
