package library

import (
	"os"
	"path/filepath"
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
