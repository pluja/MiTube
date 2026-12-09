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
