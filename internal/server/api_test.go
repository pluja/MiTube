package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/playlists"
	"mitube/internal/progress"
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
	t.Helper()
	root, data := t.TempDir(), t.TempDir()
	for _, name := range []string{"2026-01-01_shared", "2026-01-02_private"} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
		os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"title":"`+name+`","date":"2026-01-01","video":"video.mp4","duration":10,"people":["Maya"]}`), 0o644)
	}
	lib, _ := library.Open(root, library.Options{})
	lib.Scan()
	st, err := auth.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	prog, _ := progress.Open(data)
	web := fstest.MapFS{"index.html": {Data: []byte("<html>")}}
	pls, _ := playlists.Open(root)
	srv := httptest.NewServer(New(Deps{Library: lib, Auth: st, Progress: prog, Playlists: pls, Web: web}, Options{}))
	t.Cleanup(srv.Close)
	return srv, st
}

func TestGuestLinkSecurity(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)

	// Nothing is visible before signing in.
	if code, _ := admin.do("GET", "/api/videos", nil); code != 401 {
		t.Fatalf("anonymous list: got %d, want 401", code)
	}
	if code, _ := admin.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Fatalf("anonymous media: got %d, want 404", code)
	}

	// First-run setup needs the secret token.
	if code, _ := admin.do("POST", "/api/auth/setup", map[string]string{"token": "guess", "name": "Mallory", "password": "password123"}); code != 400 {
		t.Fatalf("setup with wrong token: got %d", code)
	}
	if code, _ := admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"}); code != 200 {
		t.Fatalf("setup: got %d", code)
	}

	// Create a PIN-protected guest link for one video.
	code, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"videoId": "2026-01-01_shared", "label": "Aunt Sue", "pin": "4321", "days": 7})
	if code != 200 {
		t.Fatalf("create link: %d %v", code, res)
	}
	token := res["token"].(string)
	linkID := res["link"].(map[string]any)["id"].(string)

	guest := newClient(t, srv.URL)
	// Without the PIN: no video info at all.
	code, res = guest.do("POST", "/api/guest/open", map[string]string{"token": token})
	if code != 401 || res["pinRequired"] != true || res["video"] != nil {
		t.Fatalf("open without pin: %d %v", code, res)
	}
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Fatalf("media before pin: %d", code)
	}
	// Correct PIN.
	code, res = guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "4321"})
	if code != 200 {
		t.Fatalf("open with pin: %d %v", code, res)
	}
	v := res["video"].(map[string]any)
	for _, leak := range []string{"people", "path", "tags"} {
		if _, ok := v[leak]; ok {
			t.Errorf("guest response leaks %q", leak)
		}
	}
	// The guest can watch that one video…
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 200 {
		t.Fatalf("guest media: %d", code)
	}
	// …but nothing else.
	if code, _ := guest.do("GET", "/media/2026-01-02_private/video", nil); code != 404 {
		t.Fatalf("guest other video: %d", code)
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
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"})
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
	// Even the right PIN is refused while locked.
	if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": token, "pin": "1111"}); code != 429 {
		t.Fatalf("right pin while locked: %d", code)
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
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"})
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
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"})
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
	} {
		if code, _ := fam.do(c.method, c.path, map[string]any{"name": "x.mp4", "size": 1}); code != 403 {
			t.Errorf("family %s %s: %d, want 403", c.method, c.path, code)
		}
	}
	if code, _ := admin.do("PATCH", "/api/admin/videos/2026-01-01_shared", map[string]any{"title": "Renamed", "date": "2026-02-02"}); code != 200 {
		t.Errorf("admin edit: %d", code)
	}
}

func TestGuestDownloadNeedsPermission(t *testing.T) {
	srv, st := setupServer(t)
	admin := newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"})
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
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"})

	tok, err := auth.CreateRecovery(filepath.Dir(st.Path()), "niri")
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, srv.URL)
	if code, res := c.do("POST", "/api/auth/join", map[string]string{"token": tok, "password": "a brand new one"}); code != 200 {
		t.Fatalf("recovery join: %d %v", code, res)
	}
	// Works once only.
	if code, _ := c.do("POST", "/api/auth/join", map[string]string{"token": tok, "password": "another one!"}); code != 400 {
		t.Fatalf("recovery reused: %d", code)
	}
	if code, _ := newClient(t, srv.URL).do("POST", "/api/auth/login", map[string]string{"name": "Niri", "password": "a brand new one"}); code != 200 {
		t.Fatalf("login with new password: %d", code)
	}
	// The old session was signed out by the reset.
	if code, _ := admin.do("GET", "/api/videos", nil); code != 401 {
		t.Fatalf("old session still valid: %d", code)
	}
}

// adminAndFamily signs in an admin and a family member.
func adminAndFamily(t *testing.T) (admin, fam *client) {
	t.Helper()
	srv, st := setupServer(t)
	admin = newClient(t, srv.URL)
	admin.do("POST", "/api/auth/setup", map[string]string{"token": st.SetupToken(), "name": "Niri", "password": "correct horse"})
	_, inv := admin.do("POST", "/api/admin/invites", map[string]any{"role": "family"})
	fam = newClient(t, srv.URL)
	if code, _ := fam.do("POST", "/api/auth/join", map[string]string{"token": inv["token"].(string), "name": "Leo", "password": "dinosaurs"}); code != 200 {
		t.Fatalf("join: %d", code)
	}
	return admin, fam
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

func TestPlaylists(t *testing.T) {
	admin, fam := adminAndFamily(t)
	if code, _ := fam.do("POST", "/api/admin/playlists", map[string]any{"title": "Nope"}); code != 403 {
		t.Fatalf("family create playlist: %d", code)
	}
	code, p := admin.do("POST", "/api/admin/playlists", map[string]any{"title": "Winter 2026"})
	if code != 200 {
		t.Fatalf("create: %d %v", code, p)
	}
	id := p["id"].(string)
	admin.do("PUT", "/api/admin/playlists/"+id, map[string]any{"title": "Winter 2026",
		"videos": []string{"2026-01-02_private", "gone-video", "2026-01-01_shared", "2026-01-02_private"}})

	code, res := fam.do("GET", "/api/playlists/"+id, nil)
	if code != 200 {
		t.Fatalf("family read: %d", code)
	}
	items := res["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["id"] != "2026-01-02_private" {
		t.Fatalf("items should keep order, drop duplicates and missing videos: %v", items)
	}
	if code, _ := admin.do("DELETE", "/api/admin/playlists/"+id, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := fam.do("GET", "/api/playlists/"+id, nil); code != 404 {
		t.Fatalf("deleted playlist: %d", code)
	}
}
