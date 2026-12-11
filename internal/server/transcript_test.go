package server

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// A guest's player gets the subtitles of the videos shared with them, by
// their language, and can load them; nobody else's.
func TestGuestsGetSubtitles(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, withSubtitles("2026-01-01_shared", twoLines),
		withSubtitles("2026-01-02_private", "WEBVTT\n\nNOTE No speech found.\n"))
	admin, _ := adminAndFamilyOn(t, srv, st)
	_, p := admin.do("POST", "/api/playlists", map[string]any{"title": "For Grandma", "visibility": "family",
		"videos": []string{"2026-01-01_shared", "2026-01-02_private"}})
	_, link := admin.do("POST", "/api/admin/guest-links", map[string]any{"playlistId": p["id"], "days": 1})
	guest := newClient(t, srv.URL)
	code, open := guest.do("POST", "/api/guest/open", map[string]string{"token": link["token"].(string)})
	if code != 200 {
		t.Fatalf("open: %d %v", code, open)
	}
	languages := map[string]any{}
	for _, item := range open["videos"].([]any) {
		v := item.(map[string]any)
		languages[v["id"].(string)] = v["subtitlesLanguage"]
		if _, told := v["subtitles"]; told {
			t.Errorf("a guest is told the subtitles' file: %v", v)
		}
	}
	if len(languages) != 2 || languages["2026-01-01_shared"] != "en" || languages["2026-01-02_private"] != nil {
		t.Errorf("subtitles for a guest: %v", languages)
	}
	res, err := guest.c.Get(srv.URL + "/media/2026-01-01_shared/subtitles")
	if err != nil {
		t.Fatal(err)
	}
	vtt, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || string(vtt) != twoLines {
		t.Errorf("a guest's subtitles: %d\n%s", res.StatusCode, vtt)
	}

	shownOne := guestOn(t, srv, admin)
	for id, want := range map[string]int{"2026-01-01_shared": 200, "2026-01-02_private": 404} {
		if code, _ := shownOne.do("GET", "/media/"+id+"/subtitles", nil); code != want {
			t.Errorf("subtitles of %s for a guest shown one video: %d, want %d", id, code, want)
		}
	}
}

// fix is the body that puts text in line n of the transcript tr.
func fix(tr map[string]any, n int, text string) map[string]any {
	return map[string]any{"version": tr["version"], "lines": []map[string]any{{"line": n, "text": text}}}
}

func TestOnlyAdminsFixSubtitles(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, withSubtitles("2026-01-01_shared", twoLines))
	admin, fam := adminAndFamilyOn(t, srv, st)
	guest, anonymous := guestOn(t, srv, admin), newClient(t, srv.URL)
	const id = "2026-01-01_shared"
	_, before := fam.do("GET", "/api/videos/"+id+"/transcript", nil)

	for who, c := range map[string]*client{"family": fam, "guest": guest, "anonymous": anonymous} {
		want := map[string]int{"family": 403, "guest": 401, "anonymous": 401}[who]
		if code, _ := c.do("PATCH", "/api/admin/videos/"+id+"/transcript", fix(before, 1, "Hacked")); code != want {
			t.Errorf("%s fixes subtitles: %d, want %d", who, code, want)
		}
	}
	if _, now := fam.do("GET", "/api/videos/"+id+"/transcript", nil); now["version"] != before["version"] {
		t.Errorf("the subtitles changed: %v", now)
	}

	_, family := stream(t, fam, srv.URL)
	code, got := admin.do("PATCH", "/api/admin/videos/"+id+"/transcript", fix(before, 1, "Wave at the lens"))
	if code != 200 {
		t.Fatalf("admin fixes subtitles: %d %v", code, got)
	}
	expectVideo(t, family, id)
	v, _ := got["video"].(map[string]any)
	lines, _ := got["transcript"].(map[string]any)["lines"].([]any)
	if v["subtitles"] != "video.edit1.en.vtt" || len(lines) != 2 || lines[1].(map[string]any)["text"] != "Wave at the lens" {
		t.Errorf("answer: %v", got)
	}
	res, err := fam.c.Get(srv.URL + "/media/" + id + "/subtitles?f=video.edit1.en.vtt")
	if err != nil {
		t.Fatal(err)
	}
	vtt, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(vtt), "\nWave at the lens\n") || strings.Contains(string(vtt), "camera") {
		t.Errorf("subtitles served after the fix:\n%s", vtt)
	}
	if _, r := fam.do("GET", "/api/videos?q=lens", nil); r["total"] != 1.0 {
		t.Errorf("search finds the fixed words: %v", r["total"])
	}
	_, h := admin.do("GET", "/api/admin/videos/"+id+"/history", nil)
	if changes, _ := h["changes"].([]any); len(changes) != 1 {
		t.Errorf("history: %v", h)
	} else if c := changes[0].(map[string]any); c["field"] != "subtitles" || c["lines"] != 1.0 || c["restorable"] != false ||
		c["by"].(map[string]any)["name"] != "Alex" {
		t.Errorf("the fix in the history: %v", c)
	}

	// Fixes for the subtitles as they were, or for no line, are refused.
	_, now := fam.do("GET", "/api/videos/"+id+"/transcript", nil)
	for what, body := range map[string]map[string]any{
		"old subtitles": fix(before, 0, "Hi there"),
		"no such line":  fix(now, 2, "Hi there"),
		"a long line":   fix(now, 0, strings.Repeat("Hi there. ", 60)),
	} {
		if code, r := admin.do("PATCH", "/api/admin/videos/"+id+"/transcript", body); code != 400 || r["error"] == nil {
			t.Errorf("%s: %d %v", what, code, r)
		}
	}
	// What looks like times in a line stays words, and the times stay.
	code, r := admin.do("PATCH", "/api/admin/videos/"+id+"/transcript", fix(now, 0, "00:01.000 --> 00:02.000"))
	if lines, _ := r["transcript"].(map[string]any)["lines"].([]any); code != 200 || len(lines) != 2 ||
		fmt.Sprint(lines[0]) != "map[end:3 start:1 text:00:01.000 --> 00:02.000]" {
		t.Errorf("a time typed in a line: %d %v", code, r)
	}
}
