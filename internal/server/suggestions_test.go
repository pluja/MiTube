package server

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mitube/internal/ai"
	"mitube/internal/library"
	"mitube/internal/suggest"
)

// clipsIn makes a two-second clip filmed on 5 May 2025 in each folder.
func clipsIn(t *testing.T, root string, folders ...string) {
	t.Helper()
	for _, dir := range folders {
		os.MkdirAll(filepath.Join(root, dir), 0o755)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p",
			"-metadata", "creation_time=2025-05-05T12:00:00Z", filepath.Join(root, dir, "video.mp4")).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
	}
}

// fakeModel is an OpenAI-compatible service that always answers answer.
func fakeModel(t *testing.T, answer string) *httptest.Server {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	t.Cleanup(fake.Close)
	return fake
}

// inboxCountsOn are the Inbox's counts as admins are told them, as they come.
func inboxCountsOn(t *testing.T, c *client, url string) <-chan map[string]any {
	t.Helper()
	req, _ := http.NewRequest("GET", url+"/api/live", nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	res, err := c.c.Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	counts := make(chan map[string]any, 100)
	go func() {
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		event := ""
		for sc.Scan() {
			if name, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				event = name
			} else if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok && event == "inbox" {
				var c map[string]any
				json.Unmarshal([]byte(data), &c)
				counts <- c
			}
		}
	}()
	return counts
}

func expectSuggestions(t *testing.T, counts <-chan map[string]any, want int) {
	t.Helper()
	for timeout := time.After(10 * time.Second); ; {
		select {
		case c := <-counts:
			if c["suggestions"] == float64(want) {
				return
			}
		case <-timeout:
			t.Fatalf("the Inbox never counted %d suggestions", want)
		}
	}
}

func TestReviewingSuggestions(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	fake := fakeModel(t, `{"title": "Kite flying in the park", "description": "The kite climbs, then dives.", "tags": ["kite", "#Park"]}`)
	data := t.TempDir()
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		clipsIn(t, d.Library.Root, "2025/IMG_0001", "2025/IMG_0002", "2025/IMG_0003", "2025/2025-05-05_maya-turns-five")
		d.Suggest = suggest.New(d.Library, ai.Endpoint{URL: fake.URL + "/v1", Model: "qwen2.5vl:7b"}, "en", nil, nil, waitingIn(t, data))
	})
	admin, fam := adminAndFamilyOn(t, srv, st)
	counts := inboxCountsOn(t, admin, srv.URL)
	_, before := fam.do("GET", "/api/videos/IMG_0001", nil)
	madeUp := before["video"].(map[string]any)["title"]

	run := runTask(t, admin, map[string]any{"kind": "titles.untitled", "scope": map[string]string{"type": "year", "value": "2025"}})
	if run["done"] != 4.0 || !strings.HasSuffix(run["title"].(string), "· for review") {
		t.Fatalf("the run: %v", run)
	}
	expectSuggestions(t, counts, 4)
	if _, v := fam.do("GET", "/api/videos/IMG_0001", nil); v["video"].(map[string]any)["title"] != madeUp {
		t.Errorf("a suggestion for review was applied: %v", v["video"])
	}

	_, list := admin.do("GET", "/api/admin/inbox/suggestions", nil)
	byVideo := map[string]map[string]any{}
	for _, s := range list["suggestions"].([]any) {
		s := s.(map[string]any)
		byVideo[s["video"].(map[string]any)["id"].(string)] = s
	}
	if first := byVideo["IMG_0001"]; list["total"] != 4.0 || first["title"] != "Kite flying in the park" || first["description"] != "The kite climbs, then dives." ||
		fmt.Sprint(first["tags"]) != "[kite park]" || first["model"] != "qwen2.5vl:7b" || first["video"].(map[string]any)["title"] != madeUp {
		t.Fatalf("waiting: %v", list)
	}
	if named := byVideo["2025-05-05_maya-turns-five"]; named["title"] != "" || named["description"] != "The kite climbs, then dives." {
		t.Errorf("a title someone wrote is never offered: %v", named)
	}
	idOf := func(video string) string { return byVideo[video]["id"].(string) }

	// As the AI wrote it: the AI's, accepted by Alex.
	accept := func(video string, edits any) (int, map[string]any) {
		return admin.do("POST", "/api/admin/inbox/suggestions/"+idOf(video)+"/accept", edits)
	}
	if code, v := accept("IMG_0001", nil); code != 200 || v["title"] != "Kite flying in the park" || v["titleModel"] != "qwen2.5vl:7b" ||
		v["descriptionModel"] != "qwen2.5vl:7b" || fmt.Sprint(v["tags"]) != "[kite park]" {
		t.Errorf("accepted: %d %v", code, v)
	}
	_, h := admin.do("GET", "/api/admin/videos/IMG_0001/history", nil)
	for _, c := range h["changes"].([]any) {
		if by := c.(map[string]any)["by"].(map[string]any); by["kind"] != "ai" || by["model"] != "qwen2.5vl:7b" || by["name"] != "Alex" ||
			fmt.Sprint(by["runs"]) != fmt.Sprint([]any{run["id"]}) {
			t.Errorf("accepted as it was: %v", c)
		}
	}

	// With a title of the reviewer's own: theirs, and the description the AI's.
	if code, v := accept("IMG_0002", map[string]any{"title": "Our kite"}); code != 200 || v["title"] != "Our kite" || v["titleModel"] != nil ||
		v["autoTitle"] != nil || v["descriptionModel"] != "qwen2.5vl:7b" {
		t.Errorf("accepted, edited: %d %v", code, v)
	}
	_, h = admin.do("GET", "/api/admin/videos/IMG_0002/history", nil)
	authors := map[string]string{}
	for _, c := range h["changes"].([]any) {
		c := c.(map[string]any)
		authors[c["field"].(string)] = c["by"].(map[string]any)["kind"].(string)
	}
	if fmt.Sprint(authors) != "map[description:ai tags:ai title:person]" {
		t.Errorf("who wrote what: %v", authors)
	}

	// Someone named one since: their title isn't replaced by the AI's.
	admin.do("PATCH", "/api/admin/videos/IMG_0003", map[string]any{"title": "Beach kites", "date": "2025-05-05"})
	_, list = admin.do("GET", "/api/admin/inbox/suggestions", nil)
	for _, s := range list["suggestions"].([]any) {
		s := s.(map[string]any)
		if want := map[string]string{"IMG_0003": "[title]"}[s["video"].(map[string]any)["id"].(string)]; fmt.Sprint(s["changed"]) != cmp.Or(want, "[]") {
			t.Errorf("changed since: %v", s)
		}
	}
	if code, e := accept("IMG_0003", nil); code != 400 || !strings.HasPrefix(e["error"].(string), "Someone changed this video's title since") {
		t.Errorf("accepting over a change: %d %v", code, e)
	}
	code, all := admin.do("POST", "/api/admin/inbox/suggestions/accept", map[string]any{"ids": []string{idOf("IMG_0003"), idOf("2025-05-05_maya-turns-five")}})
	if skipped := all["skipped"].([]any); code != 200 || all["accepted"] != 1.0 || len(skipped) != 1 || skipped[0].(map[string]any)["title"] != "Beach kites" {
		t.Errorf("accept all: %d %v", code, all)
	}
	if _, v := fam.do("GET", "/api/videos/IMG_0003", nil); v["video"].(map[string]any)["title"] != "Beach kites" {
		t.Errorf("accept all replaced a title someone wrote: %v", v["video"])
	}
	if code, _ := admin.do("POST", "/api/admin/inbox/suggestions/"+idOf("IMG_0003")+"/reject", nil); code != 204 {
		t.Errorf("reject: %d", code)
	}
	if code, _ := admin.do("POST", "/api/admin/inbox/suggestions/"+idOf("IMG_0003")+"/reject", nil); code != 404 {
		t.Errorf("reject again: %d", code)
	}
	expectSuggestions(t, counts, 0)

	// A video moved to the trash takes its suggestion with it.
	runTask(t, admin, map[string]any{"kind": "titles.untitled", "scope": map[string]string{"type": "year", "value": "2025"}})
	expectSuggestions(t, counts, 1) // IMG_0003 still has no description
	if code, _ := admin.do("DELETE", "/api/admin/videos/IMG_0003", nil); code != 204 {
		t.Fatalf("trash: %d", code)
	}
	expectSuggestions(t, counts, 0)
	if b, err := os.ReadFile(filepath.Join(data, "suggestions.json")); err != nil || strings.Contains(string(b), "IMG_0003") {
		t.Errorf("the trashed video's suggestion is kept: %v %s", err, b)
	}
}
