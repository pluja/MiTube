package server

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"mitube/internal/library"
)

// withSubtitles gives a video of setupServerWith subtitles in English.
func withSubtitles(id, vtt string) func(*Deps) {
	return func(d *Deps) {
		dir := filepath.Join(d.Library.Root, id)
		os.WriteFile(filepath.Join(dir, "video.en.vtt"), []byte(vtt), 0o644)
		os.WriteFile(filepath.Join(dir, library.MetaFile), []byte(`{"title":"`+id+`","date":"2026-01-01","video":"video.mp4",`+
			`"duration":10,"subtitles":"video.en.vtt"}`), 0o644)
	}
}

const twoLines = "WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nHello there\n\n00:00:04.500 --> 00:00:06.000\nWave at the camera\n"

func TestTranscriptIsForTheFamily(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, withSubtitles("2026-01-01_shared", twoLines))
	admin, fam := adminAndFamilyOn(t, srv, st)
	guest, anonymous := guestOn(t, srv, admin), newClient(t, srv.URL)

	code, got := fam.do("GET", "/api/videos/2026-01-01_shared/transcript", nil)
	if lines, _ := got["lines"].([]any); code != 200 || got["subtitles"] != "video.en.vtt" || len(lines) != 2 ||
		fmt.Sprint(lines[1]) != "map[end:6 start:4.5 text:Wave at the camera]" {
		t.Errorf("the family's transcript: %d %v", code, got)
	}
	if code, _ := fam.do("GET", "/api/videos/2026-01-02_private/transcript", nil); code != 404 {
		t.Errorf("a video with no subtitles: %d", code)
	}
	for who, c := range map[string]*client{"guest": guest, "anonymous": anonymous} {
		if code, _ := c.do("GET", "/api/videos/2026-01-01_shared/transcript", nil); code != 401 {
			t.Errorf("%s reads the transcript: %d", who, code)
		}
	}
}
