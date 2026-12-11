package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"mitube/internal/ai"
	"mitube/internal/auth"
	"mitube/internal/faces"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/playlists"
	"mitube/internal/progress"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
	"mitube/internal/tasks"
)

type client struct {
	t    *testing.T
	base string
	c    *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t, base, &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	b, _ := io.ReadAll(res.Body)
	json.Unmarshal(b, &out)
	return res.StatusCode, out
}

func setupServer(t *testing.T) (*httptest.Server, *auth.Store) {
	return setupServerWith(t, library.Options{})
}

func setupServerWith(t *testing.T, opt library.Options, configure ...func(*Deps)) (*httptest.Server, *auth.Store) {
	t.Helper()
	root, data := t.TempDir(), t.TempDir()
	opt.Data = data
	for _, name := range []string{"2026-01-01_shared", "2026-01-02_private"} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
		os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"title":"`+name+`","date":"2026-01-01","video":"video.mp4","duration":10,"people":["Maya"]}`), 0o644)
	}
	lib, _ := library.Open(root, opt)
	st, err := auth.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	prog, _ := progress.Open(data)
	web := fstest.MapFS{"index.html": {Data: []byte("<html>")}}
	pls, _ := playlists.Open(root)
	ppl, _ := people.Open(root)
	runs, err := tasks.Open(filepath.Join(data, "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	d := Deps{Library: lib, Auth: st, Progress: prog, Playlists: pls, People: ppl, Tasks: runs, Web: web}
	for _, f := range configure {
		f(&d)
	}
	if d.Suggest == nil {
		d.Suggest = suggest.New(lib, ai.Endpoint{}, "en", nil, nil, waitingIn(t, data))
	}
	h := New(d, Options{})
	h.Scan()
	lib.Wait()
	srv := httptest.NewServer(h)
	t.Cleanup(func() {
		h.CloseStreams()
		srv.Close()
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return srv, st
}

// waitingIn is the suggestions waiting for review in the data folder dir.
func waitingIn(t *testing.T, dir string) *suggest.Waiting {
	t.Helper()
	w, err := suggest.OpenWaiting(filepath.Join(dir, "suggestions.json"))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestGuestLinkSecurity(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		for _, id := range []string{"2026-01-01_shared", "2026-01-02_private"} {
			os.WriteFile(filepath.Join(d.Library.Root, id, library.StoryboardFile), []byte("frames"), 0o644)
		}
	})
	admin := newClient(t, srv.URL)

	if code, _ := admin.do("GET", "/api/videos", nil); code != 401 {
		t.Fatalf("anonymous list: got %d, want 401", code)
	}
	if code, _ := admin.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Fatalf("anonymous media: got %d, want 404", code)
	}

	if code, _ := admin.do("POST", "/api/auth/setup", map[string]string{"token": "guess", "name": "Mallory", "password": "password123"}); code != 400 {
		t.Fatalf("setup with wrong token: got %d", code)
	}
	if code, _ := admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"}); code != 200 {
		t.Fatalf("setup: got %d", code)
	}

	code, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "label": "Aunt Sue", "pin": "4321", "days": 7})
	if code != 200 {
		t.Fatalf("create link: %d %v", code, res)
	}
	token := res["token"].(string)
	linkID := res["link"].(map[string]any)["id"].(string)

	guest := newClient(t, srv.URL)
	code, res = guest.do("POST", "/api/guest/open", map[string]string{"token": token})
	if code != 401 || res["pinRequired"] != true || res["videos"] != nil {
		t.Fatalf("open without pin: %d %v", code, res)
	}
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Fatalf("media before pin: %d", code)
	}
	code, res = guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "4321"})
	if code != 200 {
		t.Fatalf("open with pin: %d %v", code, res)
	}
	v := res["videos"].([]any)[0].(map[string]any)
	for _, leak := range []string{"people", "path", "tags"} {
		if _, ok := v[leak]; ok {
			t.Errorf("guest response leaks %q", leak)
		}
	}
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 200 {
		t.Fatalf("guest media: %d", code)
	}
	if code, _ := guest.do("GET", "/media/2026-01-02_private/video", nil); code != 404 {
		t.Fatalf("guest other video: %d", code)
	}
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/storyboard", nil); code != 200 {
		t.Fatalf("guest seek previews: %d", code)
	}
	if code, _ := guest.do("GET", "/media/2026-01-02_private/storyboard", nil); code != 404 {
		t.Fatalf("guest other video's seek previews: %d", code)
	}
	for _, p := range []string{"/api/videos", "/api/videos/2026-01-01_shared", "/api/videos/2026-01-01_shared/comments", "/api/facets"} {
		if code, _ := guest.do("GET", p, nil); code != 401 {
			t.Fatalf("guest %s: %d", p, code)
		}
	}

	// Revoking cuts off a guest who is already watching.
	admin.do("DELETE", "/api/admin/guest-links/"+linkID, nil)
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Fatalf("media after revoke: %d", code)
	}
	if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "4321"}); code != 404 {
		t.Fatalf("open after revoke: %d", code)
	}

	// Expiry is mandatory and capped.
	for _, days := range []float64{0, 400} {
		if code, _ := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "days": days}); code != 400 {
			t.Fatalf("link with %v days: got %d", days, code)
		}
	}
}

func TestPinLockout(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})
	_, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "pin": "1111", "days": 1})
	token := res["token"].(string)

	guest := newClient(t, srv.URL)
	for i := 0; i < 4; i++ {
		if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "0000"}); code != 401 {
			t.Fatalf("wrong pin %d: %d", i, code)
		}
	}
	if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "0000"}); code != 429 {
		t.Fatalf("5th wrong pin should lock: %d", code)
	}
	if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "1111"}); code != 429 {
		t.Fatalf("right pin while locked: %d", code)
	}
}

// burst sends n copies of a JSON POST at once and counts the status codes.
func burst(t *testing.T, url string, n int, body any) map[int]int {
	b, _ := json.Marshal(body)
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := http.Post(url, "application/json", bytes.NewReader(b))
			if err != nil {
				t.Error(err)
				return
			}
			res.Body.Close()
			codes <- res.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	return counts
}

// Wrong guesses sent all at once must not get more tries than one by one.
func TestPinLockoutBurst(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})
	_, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "pin": "1111", "days": 1})

	codes := burst(t, srv.URL+"/api/guest/open", 40, map[string]string{"token": res["token"].(string), "pin": "0000"})
	if codes[401] >= 5 {
		t.Fatalf("%d wrong PINs were checked, want at most 4 before the lock: %v", codes[401], codes)
	}
}

func TestLoginLimitBurst(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})

	codes := burst(t, srv.URL+"/api/auth/login", 40, map[string]string{"name": "Alex", "password": "wrong"})
	if codes[401] > 10 {
		t.Fatalf("%d wrong passwords were checked, want at most 10: %v", codes[401], codes)
	}
}

// Each sign-in counts as a try while its password is checked; a right one
// gives it back, so a family member signing in often is never locked out.
func TestRightPasswordsAreNotCounted(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})
	for i := range 15 {
		if code, _ := newClient(t, srv.URL).do("POST", "/api/auth/login", map[string]string{"name": "Alex", "password": "correct horse"}); code != 200 {
			t.Fatalf("right password, try %d: %d", i, code)
		}
	}
}

func TestCrossSiteBlocked(t *testing.T) {
	srv, _ := setupServer(t)
	req, _ := http.NewRequest("POST", srv.URL+"/api/auth/login", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 403 {
		t.Fatalf("cross-site POST: %d", res.StatusCode)
	}
	if res.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("missing Referrer-Policy")
	}
}

func TestSecretsNotStoredInPlaintext(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})
	_, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "pin": "98765", "days": 1})
	token := res["token"].(string)
	_, inv := admin.do("POST", "/api/admin/invites", map[string]any{"role": "family"})

	b, _ := os.ReadFile(st.Path())
	for _, secret := range []string{"correct horse", "98765", token, inv["token"].(string)} {
		if bytes.Contains(b, []byte(secret)) {
			t.Errorf("auth.json contains a plaintext secret: %q", secret)
		}
	}
	if fi, _ := os.Stat(st.Path()); fi.Mode().Perm() != 0o600 {
		t.Errorf("auth.json mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestAuthoringIsAdminOnly(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})
	_, inv := admin.do("POST", "/api/admin/invites", map[string]any{"role": "family"})
	fam := newClient(t, srv.URL)
	if code, _ := fam.do("POST", "/api/auth/join", map[string]string{"token": inv["token"].(string), "name": "Leo", "password": "dinosaurs"}); code != 200 {
		t.Fatalf("join: %d", code)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/admin/uploads"},
		{"PATCH", "/api/admin/videos/2026-01-01_shared"},
		{"DELETE", "/api/admin/videos/2026-01-01_shared"},
		{"POST", "/api/admin/videos/2026-01-01_shared/thumbnail"},
		{"GET", "/api/admin/inbox"},
		{"POST", "/api/admin/inbox/split"},
	} {
		if code, _ := fam.do(c.method, c.path, map[string]any{"name": "x.mp4", "size": 1}); code != 403 {
			t.Errorf("family %s %s: %d, want 403", c.method, c.path, code)
		}
	}
	if code, _ := admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Renamed", "date": "2026-02-02"}); code != 200 {
		t.Errorf("admin edit: %d", code)
	}
}

func TestHistoryIsAdminOnly(t *testing.T) {
	srv, st := setupServer(t)
	admin, fam := adminAndFamilyOn(t, srv, st)
	guest, anonymous := guestOn(t, srv, admin), newClient(t, srv.URL)
	admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Renamed", "date": "2026-01-01"})
	_, h := admin.do("GET", "/api/admin/videos/2026-01-01_shared/history", nil)
	change := h["changes"].([]any)[0].(map[string]any)["id"].(string)
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/admin/videos/2026-01-01_shared/history"},
		{"POST", "/api/admin/videos/2026-01-01_shared/history/" + change + "/restore"},
		{"POST", "/api/admin/tasks/runs/run_1/undo"},
	} {
		for _, c := range []struct {
			who  string
			c    *client
			want int
		}{{"family", fam, 403}, {"guest", guest, 401}, {"anonymous", anonymous, 401}} {
			if code, _ := c.c.do(r.method, r.path, nil); code != c.want {
				t.Errorf("%s %s %s: %d, want %d", c.who, r.method, r.path, code, c.want)
			}
		}
	}
	if _, v := admin.do("GET", "/api/videos/2026-01-01_shared", nil); v["video"].(map[string]any)["title"] != "Renamed" {
		t.Errorf("a refused restore changed the title: %v", v["video"].(map[string]any)["title"])
	}
}

func TestEditHistory(t *testing.T) {
	admin, _ := adminAndFamily(t)
	const video = "/api/admin/videos/2026-01-01_shared"
	admin.do("PATCH", video, map[string]any{"title": "Snow day", "date": "2026-01-01", "people": []string{"Maya"}})
	_, me := admin.do("GET", "/api/auth/me", nil)
	code, h := admin.do("GET", video+"/history", nil)
	changes := h["changes"].([]any)
	if code != 200 || len(changes) != 1 {
		t.Fatalf("history: %d %v", code, h)
	}
	change := changes[0].(map[string]any)
	by := change["by"].(map[string]any)
	if change["field"] != "title" || change["restorable"] != true || by["name"] != "Alex" || by["account"] != me["user"].(map[string]any)["id"] ||
		change["old"].(map[string]any)["title"] != "2026-01-01_shared" || change["new"].(map[string]any)["title"] != "Snow day" {
		t.Errorf("change: %v", change)
	}

	restore := video + "/history/" + change["id"].(string) + "/restore"
	if code, v := admin.do("POST", restore, nil); code != 200 || v["title"] != "2026-01-01_shared" {
		t.Errorf("restore: %d %v", code, v)
	}
	if code, res := admin.do("POST", restore, nil); code != 400 || res["error"] != "The title changed since." {
		t.Errorf("restoring it again: %d %v", code, res)
	}
	if code, _ := admin.do("POST", video+"/history/h_nonsense/restore", nil); code != 404 {
		t.Errorf("restoring a change that isn't there: %d", code)
	}
	if _, h := admin.do("GET", video+"/history", nil); len(h["changes"].([]any)) != 2 {
		t.Errorf("the restore isn't in the history: %v", h)
	}
	if code, _ := admin.do("GET", "/api/admin/videos/nonsense/history", nil); code != 404 {
		t.Errorf("history of a video that isn't there: %d", code)
	}
}

func TestGuestDownloadNeedsPermission(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})
	for _, allow := range []bool{false, true} {
		_, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "days": 1, "allowDownload": allow})
		guest := newClient(t, srv.URL)
		guest.do("POST", "/api/guest/open", map[string]string{"token": res["token"].(string)})
		want := map[bool]int{false: 404, true: 200}[allow]
		if code, _ := guest.do("GET", "/media/2026-01-01_shared/original", nil); code != want {
			t.Errorf("allowDownload=%v: original → %d, want %d", allow, code, want)
		}
		if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 200 {
			t.Errorf("allowDownload=%v: streaming → %d", allow, code)
		}
	}
}

func TestConsoleRecovery(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Alex", "password": "correct horse"})

	tok, err := auth.CreateRecovery(filepath.Dir(st.Path()), "alex")
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, srv.URL)
	if code, res := c.do("POST", "/api/auth/join", map[string]string{"token": tok, "password": "a brand new one"}); code != 200 {
		t.Fatalf("recovery join: %d %v", code, res)
	}
	if code, _ := c.do("POST", "/api/auth/join", map[string]string{"token": tok, "password": "another one!"}); code != 400 {
		t.Fatalf("recovery reused: %d", code)
	}
	if code, _ := newClient(t, srv.URL).do("POST", "/api/auth/login", map[string]string{"name": "Alex", "password": "a brand new one"}); code != 200 {
		t.Fatalf("login with new password: %d", code)
	}
	if code, _ := admin.do("GET", "/api/videos", nil); code != 401 {
		t.Fatalf("old session still valid: %d", code)
	}
}

func adminAndFamily(t *testing.T) (admin, fam *client) {
	t.Helper()
	srv, st := setupServer(t)
	return adminAndFamilyOn(t, srv, st)
}

func adminAndFamilyOn(t *testing.T, srv *httptest.Server, st *auth.Store) (admin, fam *client) {
	t.Helper()
	admin = newClient(t, srv.URL)
	if tok := st.SetupToken(); tok != "" {
		admin.do("POST", "/api/auth/setup", map[string]string{"token": tok, "name": "Alex", "password": "correct horse"})
	} else {
		admin.do("POST", "/api/auth/login", map[string]string{"name": "Alex", "password": "correct horse"})
	}
	return admin, joinAs(t, srv, admin, "Leo")
}

func joinAs(t *testing.T, srv *httptest.Server, admin *client, name string) *client {
	t.Helper()
	_, inv := admin.do("POST", "/api/admin/invites", map[string]any{"role": "family"})
	c := newClient(t, srv.URL)
	if code, _ := c.do("POST", "/api/auth/join", map[string]string{"token": inv["token"].(string), "name": name, "password": "dinosaurs"}); code != 200 {
		t.Fatalf("join %s: %d", name, code)
	}
	return c
}

// Someone's liked videos are theirs to see, and the other filters narrow
// them.
func TestLikedVideos(t *testing.T) {
	admin, leo := adminAndFamily(t)
	list := func(c *client, query string) []string {
		t.Helper()
		code, r := c.do("GET", "/api/videos?"+query, nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", query, code, r)
		}
		ids := []string{}
		for _, v := range r["items"].([]any) {
			ids = append(ids, v.(map[string]any)["id"].(string))
		}
		return ids
	}
	like := func(id string, liked bool) {
		t.Helper()
		if code, r := leo.do("PUT", "/api/videos/"+id+"/like", map[string]bool{"liked": liked}); code != 200 {
			t.Fatalf("like %s: %d %v", id, code, r)
		}
	}
	like("2026-01-01_shared", true)
	like("2026-01-02_private", true)
	if got := list(leo, "liked=1"); len(got) != 2 {
		t.Errorf("Leo's liked videos: %v", got)
	}
	if got := list(leo, "liked=1&q=private"); !slices.Equal(got, []string{"2026-01-02_private"}) {
		t.Errorf("searched among them: %v", got)
	}
	like("2026-01-02_private", false)
	if got := list(leo, "liked=1"); !slices.Equal(got, []string{"2026-01-01_shared"}) {
		t.Errorf("after an unlike: %v", got)
	}
	if got := list(admin, "liked=1"); len(got) != 0 {
		t.Errorf("Alex liked nothing, yet sees %v", got)
	}
	if got := list(admin, ""); len(got) != 2 {
		t.Errorf("all videos: %v", got)
	}
}

func TestDownloadIsAdminChoice(t *testing.T) {
	admin, fam := adminAndFamily(t)
	const original = "/media/2026-01-01_shared/original"
	if code, _ := fam.do("GET", original, nil); code != 404 {
		t.Fatalf("family download by default: %d, want 404", code)
	}
	if code, _ := admin.do("GET", original, nil); code != 200 {
		t.Fatalf("admin download: %d", code)
	}
	admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Shared", "date": "2026-01-01", "downloadable": true})
	if code, _ := fam.do("GET", original, nil); code != 200 {
		t.Fatalf("family download after admin allowed it: %d", code)
	}
	if code, _ := fam.do("GET", "/media/2026-01-02_private/original", nil); code != 404 {
		t.Fatalf("other video still not downloadable: %d", code)
	}
}

func TestPlaylistOwnershipAndVisibility(t *testing.T) {
	srv, st := setupServer(t)
	admin, leo := adminAndFamilyOn(t, srv, st)
	maya := joinAs(t, srv, admin, "Maya")

	_, priv := leo.do("POST", "/api/playlists", map[string]any{"title": "Dinosaurs", "visibility": "private", "videos": []string{"2026-01-01_shared"}})
	_, fam := leo.do("POST", "/api/playlists", map[string]any{"title": "Holidays", "visibility": "family"})
	privID, famID := priv["id"].(string), fam["id"].(string)

	// Not even an admin sees someone's private playlist.
	for name, c := range map[string]*client{"maya": maya, "admin": admin} {
		if code, _ := c.do("GET", "/api/playlists/"+privID, nil); code != 404 {
			t.Errorf("%s sees Leo's private playlist: %d", name, code)
		}
	}
	if code, _ := leo.do("GET", "/api/playlists/"+privID, nil); code != 200 {
		t.Errorf("owner can't see own private playlist: %d", code)
	}

	edit := map[string]any{"title": "Holidays!", "visibility": "family", "videos": []string{}}
	if code, _ := maya.do("PUT", "/api/playlists/"+famID, edit); code != 403 {
		t.Errorf("maya edits Leo's playlist: %d", code)
	}
	if code, _ := maya.do("DELETE", "/api/playlists/"+famID, nil); code != 403 {
		t.Errorf("maya deletes Leo's playlist: %d", code)
	}
	// An admin may tidy a family playlist but not make it private.
	edit["visibility"] = "private"
	if code, res := admin.do("PUT", "/api/playlists/"+famID, edit); code != 200 || res["visibility"] != "family" {
		t.Errorf("admin edit of family playlist: %d %v", code, res)
	}

	countFor := func(c *client) int {
		c.t.Helper()
		req, _ := http.NewRequest("GET", c.base+"/api/playlists", nil)
		res, err := c.c.Do(req)
		if err != nil {
			c.t.Fatal(err)
		}
		defer res.Body.Close()
		var list []any
		json.NewDecoder(res.Body).Decode(&list)
		return len(list)
	}
	if n := countFor(leo); n != 2 {
		t.Errorf("leo sees %d playlists, want 2", n)
	}
	if n := countFor(maya); n != 1 {
		t.Errorf("maya sees %d playlists, want 1", n)
	}
}

func TestGuestPlaylistLink(t *testing.T) {
	srv, st := setupServer(t)
	admin, leo := adminAndFamilyOn(t, srv, st)
	_, p := admin.do("POST", "/api/playlists", map[string]any{"title": "For Grandma", "visibility": "family", "videos": []string{"2026-01-01_shared"}})
	plID := p["id"].(string)
	_, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"playlistId": plID, "days": 1})
	guest := newClient(t, srv.URL)
	code, open := guest.do("POST", "/api/guest/open", map[string]string{"token": res["token"].(string)})
	if code != 200 || open["title"] != "For Grandma" || len(open["videos"].([]any)) != 1 {
		t.Fatalf("open playlist link: %d %v", code, open)
	}
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 200 {
		t.Fatalf("video in playlist: %d", code)
	}
	if code, _ := guest.do("GET", "/media/2026-01-02_private/video", nil); code != 404 {
		t.Fatalf("video not in playlist: %d", code)
	}
	// Access follows the playlist: adding a video grants it, removing revokes it.
	admin.do("PUT", "/api/playlists/"+plID, map[string]any{"title": "For Grandma", "visibility": "family", "videos": []string{"2026-01-02_private"}})
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Fatalf("removed video still visible: %d", code)
	}
	if code, _ := guest.do("GET", "/media/2026-01-02_private/video", nil); code != 200 {
		t.Fatalf("added video not visible: %d", code)
	}
	admin.do("DELETE", "/api/playlists/"+plID, nil)
	if code, _ := guest.do("GET", "/media/2026-01-02_private/video", nil); code != 404 {
		t.Fatalf("deleted playlist still grants access: %d", code)
	}
	// 404: admins can't see someone's private playlist, so they can't share it.
	_, priv := leo.do("POST", "/api/playlists", map[string]any{"title": "Mine", "visibility": "private"})
	if code, _ := admin.do("POST", "/api/admin/guest-links", map[string]any{"playlistId": priv["id"], "days": 1}); code != 404 {
		t.Fatalf("admin shared a private playlist: %d", code)
	}
}

func TestPeopleProfiles(t *testing.T) {
	srv, st := setupServer(t)
	admin, leo := adminAndFamilyOn(t, srv, st)
	maya := joinAs(t, srv, admin, "Maya Account")

	// Whoever filmed a video is listed even if they never appear in one.
	admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Shared", "date": "2026-01-01", "people": []string{"Maya"}, "authors": []string{"Dad"}})
	_, listed := leo.do("GET", "/api/people/Dad", nil)
	if listed["videos"] != float64(0) || listed["filmed"] != float64(1) {
		t.Errorf("Dad filmed one video: %v", listed)
	}

	code, _ := leo.do("GET", "/api/people/Maya", nil)
	if code != 200 {
		t.Fatalf("get person: %d", code)
	}

	profile := map[string]any{"bio": "Loves dinosaurs", "birthday": "2021-05-05"}
	if code, _ := leo.do("PUT", "/api/people/Maya", profile); code != 403 {
		t.Errorf("leo edits Maya: %d", code)
	}
	if code, res := admin.do("PUT", "/api/people/Maya", profile); code != 200 || res["bio"] != "Loves dinosaurs" {
		t.Errorf("admin edits Maya: %d %v", code, res)
	}
	if code, _ := admin.do("PUT", "/api/people/Maya", map[string]any{"birthday": "2999-01-01"}); code != 400 {
		t.Errorf("future birthday accepted: %d", code)
	}

	mayaID := accountID(t, admin, "Maya Account")
	if code, _ := leo.do("PUT", "/api/admin/people/Maya/account", map[string]any{"accountId": mayaID}); code != 403 {
		t.Errorf("leo links accounts: %d", code)
	}
	if code, res := admin.do("PUT", "/api/admin/people/Maya/account", map[string]any{"accountId": mayaID}); code != 200 || res["accountName"] != "Maya Account" {
		t.Fatalf("link: %d %v", code, res)
	}
	if code, _ := maya.do("PUT", "/api/people/Maya", map[string]any{"bio": "Hi, it's me"}); code != 200 {
		t.Errorf("maya edits her own profile: %d", code)
	}

	// Also after a rescan, which reads comments back from disk.
	maya.do("POST", "/api/videos/2026-01-01_shared/comments", map[string]any{"text": "Me at the beach!"})
	personComments := func() []map[string]any {
		res, err := leo.c.Get(srv.URL + "/api/people/Maya/comments")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var comments []map[string]any
		json.NewDecoder(res.Body).Decode(&comments)
		return comments
	}
	if c := personComments(); len(c) != 1 || c[0]["videoId"] != "2026-01-01_shared" {
		t.Errorf("person comments: %v", c)
	}
	runTask(t, admin, map[string]any{"kind": "library.rescan"})
	for deadline := time.Now().Add(5 * time.Second); len(personComments()) != 1; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("comments not re-indexed after rescan")
		}
	}
}

func TestBirthdayEvents(t *testing.T) {
	srv, st := setupServer(t)
	admin, fam := adminAndFamilyOn(t, srv, st)
	if code, _ := fam.do("GET", "/api/events/maya-turns-5", nil); code != 404 {
		t.Errorf("no birthday yet: %d", code)
	}
	admin.do("PUT", "/api/people/Maya", map[string]any{"birthday": "2020-12-30"}) // both videos are from 1 January 2026
	if code, e := fam.do("GET", "/api/events/maya-turns-5", nil); code != 200 || e["count"] != float64(2) {
		t.Errorf("Maya's birthday: %d %v", code, e)
	}
	if code, r := fam.do("GET", "/api/videos?event=maya-turns-5", nil); code != 200 || r["total"] != float64(2) {
		t.Errorf("videos of Maya's birthday: %d %v", code, r)
	}
	if code, _ := fam.do("GET", "/api/videos?event=nobody-turns-9", nil); code != 404 {
		t.Errorf("videos of an event that isn't: %d", code)
	}
}

func TestHome(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		for _, name := range []string{"2023-12-28_lights", "2024-12-24_carols"} {
			dir := filepath.Join(d.Library.Root, name)
			os.MkdirAll(dir, 0o755)
			os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
			os.WriteFile(filepath.Join(dir, "thumb.jpg"), []byte("not really a picture"), 0o644)
			os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"title":"`+name+`","date":"`+name[:10]+`","video":"video.mp4","duration":10,"people":["Maya"],"added":"2026-12-20T10:00:00Z"}`), 0o644)
		}
	})
	admin, fam := adminAndFamilyOn(t, srv, st)
	if code, _ := fam.do("GET", "/api/home", nil); code != 400 {
		t.Errorf("home without a date: %d", code)
	}
	admin.do("PUT", "/api/people/Maya", map[string]any{"birthday": "2020-12-30"})
	fam.do("POST", "/api/videos/2023-12-28_lights/view", nil)

	_, home := fam.do("GET", "/api/home?date=2026-12-25", nil)
	count := func(v any) int { return len(v.(map[string]any)["items"].([]any)) }
	if picks := home["picks"].([]any); len(picks) == 0 || len(picks) > 2 {
		t.Errorf("picks: %d, want the videos with thumbnails", len(picks))
	}
	if u := home["unwatched"].(map[string]any); u["total"] != float64(3) {
		t.Errorf("unwatched: %v", u["total"])
	}
	if ty := home["throughTheYears"].(map[string]any); ty["name"] != "Christmas" || count(ty) != 4 {
		t.Errorf("through the years: %v with %d", ty["name"], count(ty))
	}
	b, _ := home["birthday"].(map[string]any)
	if b == nil || b["name"] != "Maya" || b["on"] != "2026-12-30" || b["turns"] != float64(6) || count(b) != 3 {
		t.Errorf("upcoming birthday: %v", b)
	}
	if n := len(home["events"].([]any)); n != 2 { // Maya turns 3, and turns 5 (which is all of Christmas 2025)
		t.Errorf("events: %d", n)
	}
	if n := len(home["added"].([]any)); n != 2 {
		t.Errorf("just added: %d, want the two added five days ago", n)
	}
	if _, later := fam.do("GET", "/api/home?date=2027-02-01", nil); later["birthday"] != nil {
		t.Errorf("no birthday is near in February: %v", later["birthday"])
	}

	// The random parts the page shows come back as they are now, in the same
	// order, less what's gone or, for the unwatched, watched since.
	admin.do("PATCH", "/api/admin/videos/2024-12-24_carols", map[string]any{"title": "Carols, renamed", "date": "2024-12-24"})
	event := home["events"].([]any)[1].(map[string]any)["id"].(string)
	_, kept := fam.do("GET", "/api/home?date=2026-12-25&pick=2024-12-24_carols&pick=gone&pick=2023-12-28_lights"+
		"&unwatched=2023-12-28_lights&unwatched=2024-12-24_carols&event="+url.QueryEscape(event), nil)
	ids := func(cards any) (out []string) {
		for _, c := range cards.([]any) {
			out = append(out, c.(map[string]any)["id"].(string))
		}
		return out
	}
	if got := ids(kept["picks"]); !slices.Equal(got, []string{"2024-12-24_carols", "2023-12-28_lights"}) {
		t.Errorf("picks kept: %v", got)
	} else if title := kept["picks"].([]any)[0].(map[string]any)["title"]; title != "Carols, renamed" {
		t.Errorf("a kept pick as it was: %v", title)
	}
	if got := ids(kept["unwatched"].(map[string]any)["items"]); !slices.Equal(got, []string{"2024-12-24_carols"}) {
		t.Errorf("unwatched kept: %v, want only the one nobody watched", got)
	}
	if got := ids(kept["events"]); !slices.Equal(got, []string{event}) {
		t.Errorf("events kept: %v", got)
	}
	if _, drawn := fam.do("GET", "/api/home?date=2026-12-25&pick=gone&unwatched=2023-12-28_lights", nil); len(drawn["picks"].([]any)) == 0 ||
		len(drawn["unwatched"].(map[string]any)["items"].([]any)) == 0 {
		t.Errorf("none of those shown is left: want new ones, got %v and %v", drawn["picks"], drawn["unwatched"])
	}
}

func TestSmallCopyIsServedOnlyWhenAsked(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		dir := filepath.Join(d.Library.Root, "2026-01-01_shared")
		os.WriteFile(filepath.Join(dir, "lite.mp4"), []byte("small"), 0o644)
		os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"title":"t","date":"2026-01-01","video":"video.mp4","duration":10,"lite":"lite.mp4"}`), 0o644)
	})
	admin, _ := adminAndFamilyOn(t, srv, st)
	body := func(path string) string {
		res, err := admin.c.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if got := body("/media/2026-01-01_shared/video?quality=lite"); got != "small" {
		t.Errorf("small copy: %q", got)
	}
	if got := body("/media/2026-01-01_shared/video"); got != "not really a video" {
		t.Errorf("the original is the default: %q", got)
	}
	if got := body("/media/2026-01-02_private/video?quality=lite"); got != "not really a video" {
		t.Errorf("a video without a small copy plays as it is: %q", got)
	}
}

func TestPersonPhoto(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	srv, st := setupServer(t)
	admin, _ := adminAndFamilyOn(t, srv, st)
	png := filepath.Join(t.TempDir(), "maya.png")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=800x600", "-frames:v", "1", png).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	img, _ := os.ReadFile(png)
	req, _ := http.NewRequest("PUT", srv.URL+"/api/people/Maya/photo", bytes.NewReader(img))
	res, err := admin.c.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("upload photo: %v %v", err, res.StatusCode)
	}
	var p map[string]any
	json.NewDecoder(res.Body).Decode(&p)
	res.Body.Close()
	photo := p["photo"].(string)
	if code, _ := admin.do("GET", photo, nil); code != 200 {
		t.Errorf("family sees photo: %d", code)
	}
	if code, _ := newClient(t, srv.URL).do("GET", photo, nil); code != 404 {
		t.Errorf("anonymous sees photo: %d", code)
	}
	req, _ = http.NewRequest("PUT", srv.URL+"/api/people/Maya/photo", strings.NewReader("not an image"))
	if res, _ := admin.c.Do(req); res.StatusCode == 200 {
		t.Error("accepted a non-image as photo")
	}
}

func accountID(t *testing.T, admin *client, name string) string {
	t.Helper()
	req, _ := http.NewRequest("GET", admin.base+"/api/admin/users", nil)
	res, err := admin.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var users []map[string]any
	json.NewDecoder(res.Body).Decode(&users)
	for _, u := range users {
		if u["name"] == name {
			return u["id"].(string)
		}
	}
	t.Fatalf("no account %q", name)
	return ""
}

func TestSourceVideosNeedReview(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	sources := t.TempDir()
	os.MkdirAll(filepath.Join(sources, "Camera"), 0o755)
	clip := filepath.Join(sources, "Camera", "2024-01-01 snow.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", clip).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	srv, st := setupServerWith(t, library.Options{Sources: sources})
	admin, fam := adminAndFamilyOn(t, srv, st)

	code, inbox := admin.do("GET", "/api/admin/inbox", nil)
	if code != 200 || inbox["total"] != 1.0 {
		t.Fatalf("inbox: %d %v", code, inbox)
	}
	item := inbox["items"].([]any)[0].(map[string]any)
	id, thumb := item["id"].(string), item["thumb"].(string)
	if !strings.HasPrefix(thumb, "/media/inbox/") {
		t.Errorf("waiting video's thumbnail should go through the inbox route: %s", thumb)
	}

	for _, p := range []string{"/api/videos/" + id, "/media/" + id + "/video", "/media/inbox/" + id + "/video", thumb} {
		if code, _ := fam.do("GET", p, nil); code != 404 {
			t.Errorf("family GET %s: %d, want 404", p, code)
		}
	}
	if code, _ := admin.do("GET", "/media/inbox/"+id+"/video", nil); code != 200 {
		t.Errorf("admin preview: %d", code)
	}
	if code, _ := fam.do("POST", "/api/admin/inbox/decide", map[string]any{"ids": []string{id}, "decision": "published"}); code != 403 {
		t.Errorf("family publishes: %d", code)
	}

	// Publishing all answers which, so an undo puts back exactly those.
	code, decided := admin.do("POST", "/api/admin/inbox/decide", map[string]any{"all": true, "decision": "published"})
	if ids, _ := decided["ids"].([]any); code != 200 || decided["videos"] != 1.0 || len(ids) != 1 || ids[0] != id {
		t.Fatalf("publish all: %d %v", code, decided)
	}
	if code, _ := admin.do("POST", "/api/admin/inbox/decide", map[string]any{"ids": decided["ids"], "decision": ""}); code != 200 {
		t.Fatalf("undo: %d", code)
	}
	if _, inbox := admin.do("GET", "/api/admin/inbox", nil); inbox["total"] != 1.0 {
		t.Fatalf("after the undo, the Inbox: %v", inbox)
	}
	if code, _ := admin.do("POST", "/api/admin/inbox/decide", map[string]any{"ids": []string{id}, "decision": "published"}); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	if code, _ := fam.do("GET", "/media/"+id+"/video", nil); code != 200 {
		t.Errorf("family watches published video: %d", code)
	}
	fam.do("POST", "/api/videos/"+id+"/comments", map[string]any{"text": "So much snow"})
	_, pl := fam.do("POST", "/api/playlists", map[string]any{"title": "Winter", "visibility": "family", "videos": []string{id}})

	code, got := admin.do("POST", "/api/admin/videos/"+id+"/import", nil)
	if code != 200 || got["id"] == id {
		t.Fatalf("import: %d %v", code, got)
	}
	newID := got["id"].(string)
	if code, _ := fam.do("GET", "/api/videos/"+id, nil); code != 404 {
		t.Errorf("source copy still shown after import: %d", code)
	}
	if _, v := fam.do("GET", "/api/videos/"+newID, nil); v["social"].(map[string]any)["comments"] != 1.0 {
		t.Errorf("comments didn't follow the import: %v", v["social"])
	}
	if _, p := fam.do("GET", "/api/playlists/"+pl["id"].(string), nil); p["playlist"].(map[string]any)["videos"].([]any)[0] != newID {
		t.Errorf("playlist still points at the source copy: %v", p["playlist"])
	}
}

func TestSubtitles(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	var got struct {
		model, auth, file string
		languages         []string
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.ParseMultipartForm(10<<20) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		f, h, _ := r.FormFile("file")
		f.Close()
		got.model, got.auth, got.file = r.FormValue("model"), r.Header.Get("Authorization"), h.Filename
		got.languages = append(got.languages, r.FormValue("language"))
		switch r.FormValue("language") {
		case "": // music first: a confident guess at the wrong language, translated
			w.Write([]byte(`{"language":"russian","segments":[{"start":0.5,"end":4,"text":" С днём рождения!","avg_logprob":-0.3}]}`))
		case "ca":
			w.Write([]byte(`{"language":"catalan","segments":[{"start":0.5,"end":4,"text":" Bon dia.","avg_logprob":-1.2}]}`))
		case "es":
			w.Write([]byte(`{"language":"spanish","segments":[
				{"start":0.5,"end":2.25,"text":" ¡Feliz cumpleaños, Maya!","no_speech_prob":0.01,"avg_logprob":-0.2},
				{"start":2.25,"end":3,"text":" ¡Feliz cumpleaños, Maya!","no_speech_prob":0.01,"avg_logprob":-0.2},
				{"start":3,"end":4,"text":" Subtítulos realizados por la comunidad de Amara.org","no_speech_prob":0.2,"avg_logprob":-0.4}]}`))
		}
	}))
	defer fake.Close()

	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		dir := filepath.Join(d.Library.Root, "2026-05-05_birthday")
		os.MkdirAll(dir, 0o755)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=4", "-f", "lavfi", "-i", "sine=duration=4",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
		d.Subtitles = subtitles.New(d.Library, ai.Endpoint{URL: fake.URL + "/v1", Key: "sk-test", Model: "large-v3-turbo"}, []string{"ca", "es"})
	})
	admin, fam := adminAndFamilyOn(t, srv, st)
	const id = "2026-05-05_birthday"

	if _, me := fam.do("GET", "/api/auth/me", nil); me["features"].(map[string]any)["subtitles"] != true {
		t.Errorf("features: %v", me["features"])
	}
	if code, _ := fam.do("POST", "/api/admin/videos/"+id+"/subtitles", nil); code != 403 {
		t.Errorf("family requests subtitles: %d", code)
	}
	all := map[string]any{"kind": "subtitles.make", "scope": map[string]string{"type": "all"}}
	if code, e := admin.do("POST", "/api/admin/tasks/estimate", all); code != 200 || e["videos"] != 1.0 {
		t.Fatalf("estimate: %d %v", code, e) // the fake videos have no sound
	}
	if run := runTask(t, admin, all); run["state"] != "done" || run["done"] != 1.0 || run["failedCount"] != 0.0 {
		t.Errorf("how transcribing everything went: %v", run)
	}
	_, r := fam.do("GET", "/api/videos/"+id, nil)
	v := r["video"].(map[string]any)
	if v["subtitles"] != "video.es.vtt" || v["captions"] != true {
		t.Fatalf("video after transcribing: %v", v)
	}
	if got.model != "large-v3-turbo" || got.auth != "Bearer sk-test" || !strings.HasSuffix(got.file, ".ogg") ||
		strings.Join(got.languages, ",") != ",ca,es" {
		t.Errorf("requests to the service: %+v", got)
	}
	res, _ := fam.c.Get(srv.URL + "/media/" + id + "/subtitles")
	vtt, _ := io.ReadAll(res.Body)
	res.Body.Close()
	want := "WEBVTT\n\n00:00:00.500 --> 00:00:02.250\n¡Feliz cumpleaños, Maya!\n"
	if string(vtt) != want || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/vtt") {
		t.Errorf("subtitles (%s):\n%s", res.Header.Get("Content-Type"), vtt)
	}
	if _, r := fam.do("GET", "/api/videos?q=cumpleanos", nil); r["total"] != 1.0 {
		t.Errorf("search should find words said in the video: %v", r["total"])
	}

	// Someone says which language it's in: only that one is asked for.
	if _, me := admin.do("GET", "/api/auth/me", nil); fmt.Sprint(me["features"].(map[string]any)["subtitlesLanguages"]) != "[ca es]" {
		t.Errorf("languages offered: %v", me["features"])
	}
	if code, _ := admin.do("POST", "/api/admin/videos/"+id+"/subtitles", map[string]string{"language": "ru"}); code != 400 {
		t.Errorf("a language not offered: %d", code)
	}
	// Lines fixed by hand stay, unless the admin agrees to replace them as they are.
	_, tr := admin.do("GET", "/api/videos/"+id+"/transcript", nil)
	fix := map[string]any{"version": tr["version"], "lines": []map[string]any{{"line": 0, "text": "¡Feliz cumpleaños, querida Maya!"}}}
	if code, r := admin.do("PATCH", "/api/admin/videos/"+id+"/transcript", fix); code != 200 || r["video"].(map[string]any)["subtitlesEdited"] != true {
		t.Fatalf("fix: %d %v", code, r)
	}
	for _, body := range []map[string]string{{"language": "ca"}, {"language": "ca", "replace": "video.es.vtt"}} {
		if code, r := admin.do("POST", "/api/admin/videos/"+id+"/subtitles", body); code != 400 || r["error"] == nil {
			t.Errorf("redo over the fixes, with %v: %d %v", body, code, r)
		}
	}
	if code, _ := admin.do("POST", "/api/admin/videos/"+id+"/subtitles", map[string]string{"language": "ca", "replace": "video.edit1.es.vtt"}); code != 200 {
		t.Fatalf("redo in Catalan: %d", code)
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, r := fam.do("GET", "/api/videos/"+id, nil)
		if v = r["video"].(map[string]any); v["subtitles"] != "video.edit1.es.vtt" || time.Now().After(deadline) {
			break
		}
	}
	// The fake service isn't sure of its Catalan: no lines rather than wrong ones.
	if v["subtitles"] != "video.ca.vtt" || v["captions"] == true || v["subtitlesEdited"] != nil || strings.Join(got.languages, ",") != ",ca,es,ca" {
		t.Errorf("after redoing in Catalan: %v, asked for %q", v, got.languages)
	}
}

func TestFaces(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	embedding := "[" + strings.Repeat("0.1,", 511) + "0.2]"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ping":
			w.Write([]byte("pong"))
		case r.URL.Path == "/predict" && r.ParseMultipartForm(10<<20) == nil && strings.Contains(r.FormValue("entries"), `"buffalo_l"`):
			w.Write([]byte(`{"facial-recognition":[{"boundingBox":{"x1":100,"y1":40,"x2":200,"y2":160},"embedding":"` + embedding + `","score":0.9}],"imageHeight":240,"imageWidth":320}`))
		default:
			http.Error(w, "bad request", 400)
		}
	}))
	defer fake.Close()

	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		for _, name := range []string{"2026-05-05_birthday", "2026-06-06_beach"} {
			dir := filepath.Join(d.Library.Root, name)
			os.MkdirAll(dir, 0o755)
			if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x240:duration=4",
				"-c:v", "libx264", "-pix_fmt", "yuv420p", filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
				t.Fatalf("ffmpeg: %v %s", err, out)
			}
		}
		d.Faces = faces.New(d.Library, ai.Endpoint{URL: fake.URL, Model: "buffalo_l"}, nil)
	})
	admin, fam := adminAndFamilyOn(t, srv, st)

	if code, _ := fam.do("GET", "/api/admin/faces/review", nil); code != 403 {
		t.Errorf("family sees the review: %d", code)
	}
	if run := runTask(t, admin, map[string]any{"kind": "faces.scan", "scope": map[string]string{"type": "all"}}); run["done"] != 2.0 {
		t.Fatalf("look for faces: %v", run)
	}
	if _, status := admin.do("GET", "/api/admin/faces", nil); status["scanned"] != 2.0 || status["faces"] != 2.0 {
		t.Fatalf("after scanning: %v", status)
	}
	_, review := admin.do("GET", "/api/admin/faces/review", nil)
	groups := review["groups"].([]any)
	if len(groups) != 1 || groups[0].(map[string]any)["videos"] != 2.0 {
		t.Fatalf("one person in two videos: %v", review)
	}
	code, named := admin.do("POST", "/api/admin/faces/decide", map[string]any{"action": "name", "name": "Maya",
		"faces": groups[0].(map[string]any)["faces"]})
	if code != 200 || len(named["before"].([]any)) != 2 {
		t.Fatalf("naming: %d %v", code, named)
	}
	for _, id := range []string{"2026-05-05_birthday", "2026-06-06_beach"} {
		if _, r := fam.do("GET", "/api/videos/"+id, nil); fmt.Sprint(r["video"].(map[string]any)["people"]) != "[Maya]" {
			t.Errorf("%s: naming the faces should tag the video: %v", id, r["video"].(map[string]any)["people"])
		}
	}

	if _, r := fam.do("GET", "/api/videos/2026-05-05_birthday", nil); fmt.Sprint(r["cast"]) == "[]" || r["cast"].([]any)[0].(map[string]any)["name"] != "Maya" {
		t.Errorf("the video's page should say who is in it: %v", r["cast"])
	}

	// Until a photo is added, a named person's clearest face is their picture.
	_, maya := fam.do("GET", "/api/people/Maya", nil)
	photo, _ := maya["photo"].(string)
	if photo == "" || maya["photoFromFaces"] != true {
		t.Fatalf("Maya should have a face as her picture: %v", maya)
	}
	if res, _ := fam.c.Get(srv.URL + photo); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("portrait: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res, _ := http.Get(srv.URL + photo); res.StatusCode != 404 {
		t.Errorf("portrait without a session: %d", res.StatusCode)
	}

	_, beach := admin.do("GET", "/api/admin/videos/2026-06-06_beach/faces", nil)
	scan, _ := beach["faces"].([]any)[0].(map[string]any)["scan"].(string)
	if scan == "" {
		t.Fatalf("the face has no scan stamp: %v", beach)
	}
	picture := srv.URL + "/media/faces/2026-06-06_beach/0?scan=" + scan
	res, _ := fam.c.Get(picture)
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || len(b) < 100 {
		t.Errorf("face picture: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res, _ := http.Get(picture); res.StatusCode != 404 {
		t.Errorf("face picture without a session: %d", res.StatusCode)
	}
	for _, stale := range []string{"/media/faces/2026-06-06_beach/0", "/media/faces/2026-06-06_beach/0?scan=older"} {
		if res, _ := fam.c.Get(srv.URL + stale); res.StatusCode != 404 {
			t.Errorf("%s, not of the latest scan: %d", stale, res.StatusCode)
		}
	}

	if code, _ := admin.do("POST", "/api/admin/faces/decide", map[string]any{"action": "restore", "states": named["before"]}); code != 200 {
		t.Fatalf("undo: %d", code)
	}
	if _, r := fam.do("GET", "/api/videos/2026-06-06_beach", nil); r["video"].(map[string]any)["people"] != nil {
		t.Errorf("undo should take the name off: %v", r["video"].(map[string]any)["people"])
	}
	if _, maya := fam.do("GET", "/api/people/Maya", nil); maya["photo"] != nil {
		t.Errorf("undo should take her picture away too: %v", maya["photo"])
	}

	// Scanning again numbers the faces anew: what was numbered before names no one.
	code, run := admin.do("POST", "/api/admin/tasks", map[string]any{"kind": "faces.rescan", "scope": map[string]string{"type": "all"}, "onlyMissing": false})
	if code != 200 || run["total"] != 2.0 {
		t.Fatalf("scan again: %d %v", code, run)
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, overview := admin.do("GET", "/api/admin/tasks", nil)
		if history := overview["history"].([]any); len(history) > 0 && history[0].(map[string]any)["id"] == run["id"] {
			if history[0].(map[string]any)["done"] != 2.0 {
				t.Fatalf("scanned again: %v", history[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the scan never finished: %v", overview["runs"])
		}
	}
	if res, _ := fam.c.Get(picture); res.StatusCode != 404 {
		t.Errorf("a picture by its number from before: %d", res.StatusCode)
	}
	_, beach = admin.do("GET", "/api/admin/videos/2026-06-06_beach/faces", nil)
	if rescanned := beach["faces"].([]any)[0].(map[string]any)["scan"]; rescanned == scan {
		t.Errorf("the scan stamp didn't change: %v", rescanned)
	} else if res, _ := fam.c.Get(srv.URL + "/media/faces/2026-06-06_beach/0?scan=" + rescanned.(string)); res.StatusCode != 200 {
		t.Errorf("the picture by its new number: %d", res.StatusCode)
	}
	code, refused := admin.do("POST", "/api/admin/faces/decide", map[string]any{"action": "name", "name": "Maya",
		"faces": groups[0].(map[string]any)["faces"]})
	if code != 400 || !strings.Contains(fmt.Sprint(refused["error"]), "scanned again") {
		t.Errorf("naming faces numbered before: %d %v", code, refused)
	}
	if _, r := fam.do("GET", "/api/videos/2026-06-06_beach", nil); r["video"].(map[string]any)["people"] != nil {
		t.Errorf("a refused naming changed the people: %v", r["video"].(map[string]any)["people"])
	}
}

func TestAITitles(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	var asked struct {
		model, facts string
		images       int
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string
			Messages []struct {
				Content json.RawMessage
			}
		}
		json.NewDecoder(r.Body).Decode(&req)
		var parts []struct {
			Type     string
			Text     string
			ImageURL struct{ URL string } `json:"image_url"`
		}
		json.Unmarshal(req.Messages[1].Content, &parts)
		asked.model, asked.facts, asked.images = req.Model, parts[0].Text, 0
		for _, p := range parts {
			if p.Type == "image_url" && strings.HasPrefix(p.ImageURL.URL, "data:image/jpeg;base64,") {
				asked.images++
			}
		}
		answer := "Here you go:\n```json\n{\"title\": \"Maya blows out the candles\", \"description\": \"A cake, a song, and a lot of smoke.\", \"tags\": [\"birthday\", \"cake\"]}\n```"
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	defer fake.Close()

	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		clipsIn(t, d.Library.Root, "2025/IMG_0001", "2025/2025-05-05_maya-turns-five") // a made-up title, and a real one
		d.Suggest = suggest.New(d.Library, ai.Endpoint{URL: fake.URL + "/v1", Model: "qwen2.5vl:7b"}, "en", nil, nil, waitingIn(t, t.TempDir()))
	})
	admin, fam := adminAndFamilyOn(t, srv, st)

	if code, _ := fam.do("POST", "/api/admin/videos/IMG_0001/suggest", nil); code != 403 {
		t.Errorf("family asks for a title: %d", code)
	}
	admin.do("POST", "/api/admin/videos/2025-05-05_maya-turns-five/suggest", nil)
	var status map[string]any
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, r := admin.do("GET", "/api/admin/videos/2025-05-05_maya-turns-five/suggest", nil); r["status"] != nil {
			if status = r["status"].(map[string]any); status["state"] == "done" || status["state"] == "failed" {
				break
			}
		}
	}
	if status["state"] != "done" || status["result"].(map[string]any)["title"] != "Maya blows out the candles" {
		t.Fatalf("suggestion: %v", status)
	}
	if asked.model != "qwen2.5vl:7b" || asked.images != 8 || !strings.Contains(asked.facts, "Filmed on 5 May 2025") ||
		!strings.Contains(asked.facts, "Its title, written by someone in the family: Maya turns five") ||
		!strings.Contains(asked.facts, "Its file: 2025/2025-05-05_maya-turns-five/video.mp4") {
		t.Errorf("what the model was sent: %+v", asked)
	}
	if _, v := fam.do("GET", "/api/videos/2025-05-05_maya-turns-five", nil); v["video"].(map[string]any)["title"] != "Maya turns five" {
		t.Error("a suggestion must not change the video")
	}

	// Applied directly: only the made-up title is replaced, and the video
	// someone named only gets a description. Tags are only ever offered for
	// review.
	year := map[string]string{"type": "year", "value": "2025"}
	apply := map[string]string{"mode": "apply"}
	untitled := map[string]any{"kind": "titles.untitled", "scope": year, "options": apply}
	_, everything := admin.do("POST", "/api/admin/tasks/estimate", map[string]any{"kind": "titles.untitled", "scope": map[string]string{"type": "all"}})
	select { // the Inbox counts the videos the task would write for
	case c := <-inboxCountsOn(t, admin, srv.URL):
		if c["unwritten"] != everything["videos"] {
			t.Errorf("the Inbox counts %v videos to write for, the task %v", c["unwritten"], everything["videos"])
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the Inbox's counts never came")
	}
	if run := runTask(t, admin, untitled); run["total"] != 2.0 || run["done"] != 2.0 {
		t.Fatalf("title all: %v", run)
	}
	_, r := fam.do("GET", "/api/videos/IMG_0001", nil)
	v := r["video"].(map[string]any)
	if v["title"] != "Maya blows out the candles" || v["description"] != "A cake, a song, and a lot of smoke." || v["titleModel"] != "qwen2.5vl:7b" ||
		v["descriptionModel"] != "qwen2.5vl:7b" || v["tags"] != nil {
		t.Errorf("AI-titled video: %v", v)
	}
	_, r = fam.do("GET", "/api/videos/2025-05-05_maya-turns-five", nil)
	if v := r["video"].(map[string]any); v["title"] != "Maya turns five" || v["titleModel"] != nil || v["descriptionModel"] != "qwen2.5vl:7b" || v["tags"] != nil {
		t.Errorf("a video someone named: %v", v)
	}
	if _, waiting := admin.do("GET", "/api/admin/inbox/suggestions", nil); waiting["total"] != 0.0 {
		t.Errorf("applied suggestions waiting for review: %v", waiting)
	}

	// What an AI wrote can be written again, but not once someone changed it.
	if code, e := admin.do("POST", "/api/admin/tasks/estimate", untitled); code != 200 || e["videos"] != 0.0 {
		t.Errorf("made-up titles left after titling: %d %v", code, e)
	}
	admin.do("PATCH", "/api/admin/videos/2025-05-05_maya-turns-five", map[string]any{"title": "Maya turns five", "description": "Her fifth birthday.", "date": "2025-05-05"})
	redo := map[string]any{"kind": "titles.redo", "scope": year, "options": apply}
	if code, _ := fam.do("POST", "/api/admin/tasks", redo); code != 403 {
		t.Errorf("family redoes AI titles: %d", code)
	}
	if run := runTask(t, admin, redo); run["total"] != 1.0 || run["done"] != 1.0 {
		t.Errorf("redo AI titles: %v", run)
	}
	_, r = fam.do("GET", "/api/videos/2025-05-05_maya-turns-five", nil)
	if v := r["video"].(map[string]any); v["description"] != "Her fifth birthday." || v["descriptionModel"] != nil {
		t.Errorf("redone over what someone wrote: %v", v)
	}
}

func TestUndoAITitlesRun(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	fake := fakeModel(t, `{"title": "Kite flying in the park", "description": "The kite climbs, then dives.", "tags": ["kite"]}`)
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		clipsIn(t, d.Library.Root, "2025/IMG_0001", "2025/IMG_0002")
		d.Suggest = suggest.New(d.Library, ai.Endpoint{URL: fake.URL + "/v1", Model: "qwen2.5vl:7b"}, "en", nil, nil, waitingIn(t, t.TempDir()))
	})
	admin, _ := adminAndFamilyOn(t, srv, st)
	_, before := admin.do("GET", "/api/videos/IMG_0001", nil)
	madeUp := before["video"].(map[string]any)["title"]

	year := map[string]string{"type": "year", "value": "2025"}
	code, run := admin.do("POST", "/api/admin/tasks", map[string]any{"kind": "titles.untitled", "scope": year, "options": map[string]string{"mode": "apply"}})
	if code != 200 || run["total"] != 2.0 {
		t.Fatalf("start: %d %v", code, run)
	}
	undo := "/api/admin/tasks/runs/" + run["id"].(string) + "/undo"
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, o := admin.do("GET", "/api/admin/tasks", nil); len(o["history"].([]any)) == 1 {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("the run never finished: %v", o["runs"])
		}
	}
	_, h := admin.do("GET", "/api/admin/videos/IMG_0001/history", nil)
	if by := h["changes"].([]any)[0].(map[string]any)["by"].(map[string]any); by["kind"] != "ai" || by["model"] != "qwen2.5vl:7b" ||
		fmt.Sprint(by["runs"]) != fmt.Sprint([]any{run["id"]}) {
		t.Errorf("the AI's change: %v", by)
	}

	// Someone named one video since: it keeps that name.
	admin.do("PATCH", "/api/admin/videos/IMG_0002", map[string]any{"title": "Our kite", "description": "The kite climbs, then dives.", "date": "2025-05-05"})
	code, undone := admin.do("POST", undo, nil)
	if skipped := undone["skipped"].([]any); code != 200 || undone["restored"] != 2.0 || len(skipped) != 1 ||
		fmt.Sprint(skipped[0]) != "map[id:IMG_0002 reason:The title changed since. title:Our kite]" {
		t.Errorf("undo: %d %v", code, undone)
	}
	_, after := admin.do("GET", "/api/videos/IMG_0001", nil)
	if v := after["video"].(map[string]any); v["title"] != madeUp || v["description"] != nil || v["autoTitle"] != true || v["titleModel"] != nil {
		t.Errorf("after undo: %v", v)
	}
	// One's title is made up again, the other has no description again.
	if _, o := admin.do("POST", "/api/admin/tasks/estimate", map[string]any{"kind": "titles.untitled", "scope": year}); o["videos"] != 2.0 {
		t.Errorf("the undone videos, for the next run: %v", o)
	}
	if code, _ := admin.do("POST", "/api/admin/tasks/runs/run_nonsense/undo", nil); code != 404 {
		t.Errorf("undoing a run that never was: %d", code)
	}
}

func TestSuggestionReviewIsAdminOnly(t *testing.T) {
	waiting := waitingIn(t, t.TempDir())
	var lib *library.Library
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		lib, d.Suggest = d.Library, suggest.New(d.Library, ai.Endpoint{}, "en", nil, nil, waiting)
	})
	admin, fam := adminAndFamilyOn(t, srv, st)
	shared, _ := lib.Get("2026-01-01_shared")
	if err := waiting.Offer(shared, suggest.Suggestion{Title: "Beach day", Description: "Waves.", Tags: []string{"beach"}}, "qwen2.5vl:7b", nil); err != nil {
		t.Fatal(err)
	}
	_, list := admin.do("GET", "/api/admin/inbox/suggestions", nil)
	if list["total"] != 1.0 {
		t.Fatalf("waiting: %v", list)
	}
	id := list["suggestions"].([]any)[0].(map[string]any)["id"].(string)

	routes := []struct{ method, path string }{
		{"GET", "/api/admin/inbox/suggestions"},
		{"POST", "/api/admin/inbox/suggestions/" + id + "/accept"},
		{"POST", "/api/admin/inbox/suggestions/" + id + "/reject"},
		{"POST", "/api/admin/inbox/suggestions/accept"},
	}
	for who, c := range map[string]*client{"family": fam, "guest": guestOn(t, srv, admin), "anonymous": newClient(t, srv.URL)} {
		for _, r := range routes {
			if code, _ := c.do(r.method, r.path, map[string]any{"ids": []string{id}, "title": "Mine now"}); code != 403 && code != 401 {
				t.Errorf("%s: %s %s: %d", who, r.method, r.path, code)
			}
		}
	}
	if _, v := fam.do("GET", "/api/videos/2026-01-01_shared", nil); v["video"].(map[string]any)["title"] != "2026-01-01_shared" {
		t.Errorf("a suggestion was accepted: %v", v["video"])
	}
	if _, list := admin.do("GET", "/api/admin/inbox/suggestions", nil); list["total"] != 1.0 {
		t.Errorf("a suggestion was rejected: %v", list)
	}
}

// guestOn is a client that opened a guest link to one video.
func guestOn(t *testing.T, srv *httptest.Server, admin *client) *client {
	t.Helper()
	_, link := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "days": 1})
	guest := newClient(t, srv.URL)
	if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": link["token"].(string)}); code != 200 {
		t.Fatalf("guest open: %d", code)
	}
	return guest
}

func TestTasksAreAdminOnly(t *testing.T) {
	srv, st := setupServer(t)
	admin, fam := adminAndFamilyOn(t, srv, st)
	guest, anonymous := guestOn(t, srv, admin), newClient(t, srv.URL)
	routes := []struct{ method, path string }{
		{"GET", "/api/admin/tasks"},
		{"POST", "/api/admin/tasks"},
		{"POST", "/api/admin/tasks/estimate"},
		{"PUT", "/api/admin/tasks/settings"},
		{"POST", "/api/admin/tasks/pause"},
		{"POST", "/api/admin/tasks/resume"},
	}
	for _, action := range []string{"pause", "resume", "cancel", "retry"} {
		routes = append(routes, struct{ method, path string }{"POST", "/api/admin/tasks/runs/run_1/" + action},
			struct{ method, path string }{"POST", "/api/admin/tasks/queues/probe/" + action})
	}
	body := map[string]any{"kind": "library.rescan", "heavyJobs": 1}
	for _, r := range routes {
		for _, c := range []struct {
			who  string
			c    *client
			want int
		}{{"family", fam, 403}, {"guest", guest, 401}, {"anonymous", anonymous, 401}} {
			if code, _ := c.c.do(r.method, r.path, body); code != c.want {
				t.Errorf("%s %s %s: %d, want %d", c.who, r.method, r.path, code, c.want)
			}
		}
	}
	if _, res := admin.do("GET", "/api/admin/tasks", nil); res["paused"] != false {
		t.Errorf("nobody paused anything: %v", res["paused"])
	}
}

func TestChecksumsAreAdminOnly(t *testing.T) {
	srv, st := setupServer(t)
	admin, fam := adminAndFamilyOn(t, srv, st)
	guest, anonymous := guestOn(t, srv, admin), newClient(t, srv.URL)
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/admin/videos/2026-01-01_shared/checksum"},
		{"POST", "/api/admin/videos/2026-01-01_shared/checksum/accept"},
		{"GET", "/api/admin/inbox/duplicates"},
	} {
		for _, c := range []struct {
			who  string
			c    *client
			want int
		}{{"family", fam, 403}, {"guest", guest, 401}, {"anonymous", anonymous, 401}} {
			if code, _ := c.c.do(r.method, r.path, nil); code != c.want {
				t.Errorf("%s %s %s: %d, want %d", c.who, r.method, r.path, code, c.want)
			}
		}
	}
	if _, res := admin.do("GET", "/api/admin/videos/2026-01-01_shared/checksum", nil); res["checksum"] != nil || res["status"] != nil {
		t.Errorf("after the refused accepts: %v", res)
	}

	// The two test videos are the same file.
	sum := sha256.Sum256([]byte("not really a video"))
	for _, id := range []string{"2026-01-01_shared", "2026-01-02_private"} {
		if code, res := admin.do("POST", "/api/admin/videos/"+id+"/checksum/accept", nil); code != 200 || res["status"] == nil {
			t.Fatalf("accept %s: %d %v", id, code, res)
		}
		var res map[string]any
		for deadline := time.Now().Add(10 * time.Second); res["checksum"] == nil && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			_, res = admin.do("GET", "/api/admin/videos/"+id+"/checksum", nil)
		}
		if got, _ := res["checksum"].(map[string]any); got["sha256"] != hex.EncodeToString(sum[:]) {
			t.Fatalf("%s's checksum: %v", id, res)
		}
	}
	code, res := admin.do("GET", "/api/admin/inbox/duplicates", nil)
	groups, _ := res["groups"].([]any)
	if code != 200 || res["total"] != 1.0 || len(groups) != 1 || len(groups[0].(map[string]any)["videos"].([]any)) != 2 {
		t.Errorf("duplicates: %d %v", code, res)
	}
	if code, _ := admin.do("POST", "/api/admin/videos/nonsense/checksum/accept", nil); code != 404 {
		t.Errorf("accepting a video that isn't: %d", code)
	}
}

func TestTaskRun(t *testing.T) {
	srv, st := setupServer(t)
	admin, _ := adminAndFamilyOn(t, srv, st)
	code, overview := admin.do("GET", "/api/admin/tasks", nil)
	if code != 200 || len(overview["catalog"].([]any)) == 0 || overview["settings"].(map[string]any)["heavyJobs"] != 1.0 {
		t.Fatalf("overview: %d %v", code, overview)
	}
	for _, q := range overview["queues"].([]any) {
		if q := q.(map[string]any); q["title"] == q["name"] {
			t.Errorf("queue %s has no title", q["name"])
		}
	}

	// The test videos aren't videos: no thumbnail can be made of them.
	req := map[string]any{"kind": "library.thumbnails", "scope": map[string]string{"type": "year", "value": "2026"}}
	if code, e := admin.do("POST", "/api/admin/tasks/estimate", req); code != 200 || e["videos"] != 2.0 {
		t.Fatalf("estimate: %d %v", code, e)
	}
	code, run := admin.do("POST", "/api/admin/tasks", req)
	if code != 200 || run["title"] != "Make missing thumbnails · 2026" || run["by"].(map[string]any)["name"] != "Alex" {
		t.Fatalf("start: %d %v", code, run)
	}
	var history []any
	for deadline := time.Now().Add(20 * time.Second); len(history) == 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		_, overview = admin.do("GET", "/api/admin/tasks", nil)
		history = overview["history"].([]any)
	}
	if len(history) != 1 {
		t.Fatalf("the run never finished: %v", overview["runs"])
	}
	if got := history[0].(map[string]any); got["id"] != run["id"] || got["state"] != "done" || got["failedCount"] != 2.0 {
		t.Errorf("finished run: %v", got)
	}

	if code, res := admin.do("PUT", "/api/admin/tasks/settings", map[string]any{"heavyJobs": 0}); code != 400 || res["error"] == nil {
		t.Errorf("no heavy jobs at all: %d %v", code, res)
	}
	if code, _ := admin.do("POST", "/api/admin/tasks/queues/nonsense/pause", nil); code != 404 {
		t.Errorf("pausing a queue that isn't: %d", code)
	}
}

// runTask starts a task run and waits for it to finish, as the history
// shows it.
func runTask(t *testing.T, admin *client, req map[string]any) map[string]any {
	t.Helper()
	code, run := admin.do("POST", "/api/admin/tasks", req)
	if code != 200 {
		t.Fatalf("start %v: %d %v", req["kind"], code, run)
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		_, overview := admin.do("GET", "/api/admin/tasks", nil)
		for _, h := range overview["history"].([]any) {
			if h := h.(map[string]any); h["id"] == run["id"] {
				return h
			}
		}
	}
	t.Fatalf("%s never finished", run["title"])
	return nil
}

type liveEvent struct{ name, data string }

// stream reads a live event stream until it ends, or the test does.
func stream(t *testing.T, c *client, url string) (*http.Response, <-chan liveEvent) {
	t.Helper()
	req, _ := http.NewRequest("GET", url+"/api/live", nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	res, err := c.c.Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan liveEvent, 100)
	go func() {
		defer close(events)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		var name string
		for sc.Scan() {
			if event, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				name = event
			} else if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				events <- liveEvent{name, data}
			}
		}
	}()
	return res, events
}

// readUntil reads events until one matches, and returns those read.
func readUntil(t *testing.T, events <-chan liveEvent, want string, matches func(liveEvent) bool) []liveEvent {
	t.Helper()
	var seen []liveEvent
	for timeout := time.After(10 * time.Second); ; {
		select {
		case e, ok := <-events:
			if !ok {
				t.Fatalf("the stream ended before %s; saw %v", want, seen)
			}
			if seen = append(seen, e); matches(e) {
				return seen
			}
		case <-timeout:
			t.Fatalf("no %s; saw %v", want, seen)
		}
	}
}

func expectEvent(t *testing.T, events <-chan liveEvent, name string) []liveEvent {
	t.Helper()
	return readUntil(t, events, name+" event", func(e liveEvent) bool { return e.name == name })
}

func expectVideo(t *testing.T, events <-chan liveEvent, id string) []liveEvent {
	t.Helper()
	return readUntil(t, events, "video event for "+id, func(e liveEvent) bool { return isAbout(e, id) })
}

// expectEnd reads events until the stream ends, and returns those read.
func expectEnd(t *testing.T, events <-chan liveEvent) []liveEvent {
	t.Helper()
	var seen []liveEvent
	for timeout := time.After(10 * time.Second); ; {
		select {
		case e, ok := <-events:
			if !ok {
				return seen
			}
			seen = append(seen, e)
		case <-timeout:
			t.Fatalf("the stream goes on; saw %v", seen)
		}
	}
}

func isAbout(e liveEvent, video string) bool {
	var data struct{ ID string }
	json.Unmarshal([]byte(e.data), &data)
	return e.name == "video" && data.ID == video
}

func TestLiveEvents(t *testing.T) {
	srv, st := setupServer(t)
	admin, fam := adminAndFamilyOn(t, srv, st)
	for who, c := range map[string]*client{"guest": guestOn(t, srv, admin), "anonymous": newClient(t, srv.URL)} {
		if code, _ := c.do("GET", "/api/live", nil); code != 401 {
			t.Errorf("%s: %d, want 401", who, code)
		}
	}

	res, family := stream(t, fam, srv.URL)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("stream: %d %v", res.StatusCode, res.Header)
	}
	_, admins := stream(t, admin, srv.URL)
	expectEvent(t, admins, "tasks")

	admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Beach day", "date": "2026-01-01"})
	expectEvent(t, family, "video")
	admin.do("POST", "/api/admin/tasks", map[string]any{"kind": "library.rescan"})
	seen := expectEvent(t, family, "library")
	if slices.ContainsFunc(seen, func(e liveEvent) bool { return e.name == "tasks" || e.name == "inbox" }) {
		t.Errorf("family members were told admins' news: %v", seen)
	}
}

// However many admins' streams ask, the Inbox is counted once after each
// change, such as work finished: a face scan adds faces to name.
func TestInboxCountedOncePerChange(t *testing.T) {
	h := newHub()
	counted := 0
	count := func() inboxCounts { counted++; return inboxCounts{Waiting: counted} }
	ask := func() string {
		t.Helper()
		b, err := h.countedInbox(count)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	first := ask()
	if again := ask(); again != first || counted != 1 {
		t.Errorf("asked twice: %s, %s; counted %d times", first, again, counted)
	}
	h.VideoChanged("2026-01-01_shared")
	if after := ask(); after == first || ask() != after || counted != 2 {
		t.Errorf("after a change: %s; counted %d times", after, counted)
	}
	h.jobChanged(jobs.Change{Queue: faces.QueueName, ID: "2026-01-01_shared", State: "working"})
	if ask(); counted != 2 {
		t.Errorf("counted %d times as work went on", counted)
	}
	h.jobChanged(jobs.Change{Queue: faces.QueueName, ID: "2026-01-01_shared", State: "done"})
	if ask(); counted != 3 {
		t.Errorf("counted %d times once the work was done", counted)
	}
}

// A stream ends with its session: once its person is removed, or signs
// out, it's told nothing more.
func TestLiveStreamEndsWithItsSession(t *testing.T) {
	srv, st := setupServer(t)
	admin, removed := adminAndFamilyOn(t, srv, st)
	signedOut := joinAs(t, srv, admin, "Mia")
	_, removedEvents := stream(t, removed, srv.URL)
	_, signedOutEvents := stream(t, signedOut, srv.URL)
	if code, res := admin.do("DELETE", "/api/admin/users/"+accountID(t, admin, "Leo"), nil); code != 204 {
		t.Fatalf("remove: %d %v", code, res)
	}
	if code, _ := signedOut.do("POST", "/api/auth/logout", nil); code != 204 {
		t.Fatalf("sign out: %d", code)
	}
	admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Beach day", "date": "2026-01-01"})
	for who, events := range map[string]<-chan liveEvent{"removed": removedEvents, "signed out": signedOutEvents} {
		if seen := expectEnd(t, events); len(seen) > 0 {
			t.Errorf("%s: told %v", who, seen)
		}
	}
}

// Family members' streams say nothing of the source videos not shown,
// whose IDs hold file names; admins' do.
func TestLiveVideosNotShownAreForAdmins(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	sources := t.TempDir()
	os.MkdirAll(filepath.Join(sources, "Camera"), 0o755)
	clip := filepath.Join(sources, "Camera", "2024-01-01 snow.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", clip).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	srv, st := setupServerWith(t, library.Options{Sources: sources})
	admin, fam := adminAndFamilyOn(t, srv, st)
	_, inbox := admin.do("GET", "/api/admin/inbox", nil)
	waiting := inbox["items"].([]any)[0].(map[string]any)["id"].(string)
	_, family := stream(t, fam, srv.URL)
	_, admins := stream(t, admin, srv.URL)
	expectEvent(t, admins, "tasks")

	if code, _ := admin.do("POST", "/api/admin/videos/"+waiting+"/checksum/accept", nil); code != 200 {
		t.Fatalf("accept: %d", code)
	}
	expectVideo(t, admins, waiting)
	// Each change is told in a later round than the one before.
	var seen []liveEvent
	for _, shown := range []string{"2026-01-01_shared", "2026-01-02_private"} {
		admin.do("PATCH", "/api/admin/videos/"+shown, map[string]any{"title": "Snow day", "date": "2026-01-01"})
		seen = append(seen, expectVideo(t, family, shown)...)
	}
	if slices.ContainsFunc(seen, func(e liveEvent) bool { return isAbout(e, waiting) }) {
		t.Errorf("a family member was told of a video waiting in the Inbox: %v", seen)
	}
}
