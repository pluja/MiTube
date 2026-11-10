package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"mitube/internal/ai"
	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/playlists"
	"mitube/internal/progress"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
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

// setupServerWith: two fake videos (no ffmpeg needed), the given library
// options, and changes to the server's dependencies before it starts.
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
	d := Deps{Library: lib, Auth: st, Progress: prog, Playlists: pls, People: ppl, Web: web}
	for _, f := range configure {
		f(&d)
	}
	h := New(d, Options{})
	h.Scan()
	lib.Wait()
	srv := httptest.NewServer(h)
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
	if code != 401 || res["pinRequired"] != true || res["videos"] != nil {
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
	v := res["videos"].([]any)[0].(map[string]any)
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

// adminAndFamily signs in an admin and a family member (Leo).
func adminAndFamily(t *testing.T) (admin, fam *client) {
	t.Helper()
	srv, st := setupServer(t)
	return adminAndFamilyOn(t, srv, st)
}

func adminAndFamilyOn(t *testing.T, srv *httptest.Server, st *auth.Store) (admin, fam *client) {
	t.Helper()
	admin = newClient(t, srv.URL)
	if tok := st.SetupToken(); tok != "" {
		admin.do("POST", "/api/auth/setup", map[string]string{"token": tok, "name": "Niri", "password": "correct horse"})
	} else {
		admin.do("POST", "/api/auth/login", map[string]string{"name": "Niri", "password": "correct horse"})
	}
	return admin, joinAs(t, srv, admin, "Leo")
}

// joinAs invites and signs in a new family member.
func joinAs(t *testing.T, srv *httptest.Server, admin *client, name string) *client {
	t.Helper()
	_, inv := admin.do("POST", "/api/admin/invites", map[string]any{"role": "family"})
	c := newClient(t, srv.URL)
	if code, _ := c.do("POST", "/api/auth/join", map[string]string{"token": inv["token"].(string), "name": name, "password": "dinosaurs"}); code != 200 {
		t.Fatalf("join %s: %d", name, code)
	}
	return c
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

	// Leo makes a private playlist and a family one.
	_, priv := leo.do("POST", "/api/playlists", map[string]any{"title": "Dinosaurs", "visibility": "private", "videos": []string{"2026-01-01_shared"}})
	_, fam := leo.do("POST", "/api/playlists", map[string]any{"title": "Holidays", "visibility": "family"})
	privID, famID := priv["id"].(string), fam["id"].(string)

	// Private: only Leo sees it; not Maya, not even an admin.
	for name, c := range map[string]*client{"maya": maya, "admin": admin} {
		if code, _ := c.do("GET", "/api/playlists/"+privID, nil); code != 404 {
			t.Errorf("%s sees Leo's private playlist: %d", name, code)
		}
	}
	if code, _ := leo.do("GET", "/api/playlists/"+privID, nil); code != 200 {
		t.Errorf("owner can't see own private playlist: %d", code)
	}

	// Family: everyone sees it; only Leo (and admins) may change it.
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

	// Lists show each person only what they may see.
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
	// Deleting the playlist ends access.
	admin.do("DELETE", "/api/playlists/"+plID, nil)
	if code, _ := guest.do("GET", "/media/2026-01-02_private/video", nil); code != 404 {
		t.Fatalf("deleted playlist still grants access: %d", code)
	}
	// Admins can't share someone's private playlist (they can't see it).
	_, priv := leo.do("POST", "/api/playlists", map[string]any{"title": "Mine", "visibility": "private"})
	if code, _ := admin.do("POST", "/api/admin/guest-links", map[string]any{"playlistId": priv["id"], "days": 1}); code != 404 {
		t.Fatalf("admin shared a private playlist: %d", code)
	}
}

func TestPeopleProfiles(t *testing.T) {
	srv, st := setupServer(t)
	admin, leo := adminAndFamilyOn(t, srv, st)
	maya := joinAs(t, srv, admin, "Maya Account")

	// The tagged person appears in the list with their video count.
	code, _ := leo.do("GET", "/api/people/Maya", nil)
	if code != 200 {
		t.Fatalf("get person: %d", code)
	}

	// Family members can't edit someone else's profile; admins can.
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

	// Only admins link accounts; once linked, Maya edits her own profile.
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

	// Her comments show up on her profile, also after a rescan (read back from disk).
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
	admin.do("POST", "/api/rescan", nil)
	for deadline := time.Now().Add(5 * time.Second); len(personComments()) != 1; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("comments not re-indexed after rescan")
		}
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
	// Not a picture.
	req, _ = http.NewRequest("PUT", srv.URL+"/api/people/Maya/photo", strings.NewReader("not an image"))
	if res, _ := admin.c.Do(req); res.StatusCode == 200 {
		t.Error("accepted a non-image as photo")
	}
}

// accountID looks up a family account's ID by name (admin client).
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

	// Until published, family can't reach it in any way; the admin can preview it.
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

	// Published: family can watch, comment and add it to a playlist.
	if code, _ := admin.do("POST", "/api/admin/inbox/decide", map[string]any{"all": true, "decision": "published"}); code != 200 {
		t.Fatalf("publish all: %d", code)
	}
	if code, _ := fam.do("GET", "/media/"+id+"/video", nil); code != 200 {
		t.Errorf("family watches published video: %d", code)
	}
	fam.do("POST", "/api/videos/"+id+"/comments", map[string]any{"text": "So much snow"})
	_, pl := fam.do("POST", "/api/playlists", map[string]any{"title": "Winter", "visibility": "family", "videos": []string{id}})

	// Importing keeps the comments and the playlist place.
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
	// A stand-in for an OpenAI-compatible speech-to-text service.
	var got struct{ model, auth, file string }
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.ParseMultipartForm(10<<20) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		f, h, _ := r.FormFile("file")
		f.Close()
		got.model, got.auth, got.file = r.FormValue("model"), r.Header.Get("Authorization"), h.Filename
		w.Write([]byte(`{"language":"spanish","segments":[
			{"start":0.5,"end":2.25,"text":" ¡Feliz cumpleaños, Maya!","no_speech_prob":0.01},
			{"start":2.25,"end":3,"text":" ¡Feliz cumpleaños, Maya!","no_speech_prob":0.01},
			{"start":3,"end":4,"text":" Subtítulos realizados por la comunidad de Amara.org","no_speech_prob":0.2}]}`))
	}))
	defer fake.Close()

	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		dir := filepath.Join(d.Library.Root, "2026-05-05_birthday")
		os.MkdirAll(dir, 0o755)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=4", "-f", "lavfi", "-i", "sine=duration=4",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
		d.Subtitles = subtitles.New(d.Library, ai.Endpoint{URL: fake.URL + "/v1", Key: "sk-test", Model: "large-v3-turbo"})
	})
	admin, fam := adminAndFamilyOn(t, srv, st)
	const id = "2026-05-05_birthday"

	if _, me := fam.do("GET", "/api/auth/me", nil); me["features"].(map[string]any)["subtitles"] != true {
		t.Errorf("features: %v", me["features"])
	}
	if code, _ := fam.do("POST", "/api/admin/videos/"+id+"/subtitles", nil); code != 403 {
		t.Errorf("family requests subtitles: %d", code)
	}
	if code, res := admin.do("POST", "/api/admin/subtitles", nil); code != 200 || res["queued"] != 1.0 {
		t.Fatalf("transcribe all: %d %v", code, res) // the fake videos have no sound
	}
	var v map[string]any
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, r := fam.do("GET", "/api/videos/"+id, nil)
		if v = r["video"].(map[string]any); v["subtitles"] != nil || time.Now().After(deadline) {
			break
		}
	}
	if v["subtitles"] != "video.es.vtt" || v["captions"] != true {
		t.Fatalf("video after transcribing: %v", v)
	}
	if got.model != "large-v3-turbo" || got.auth != "Bearer sk-test" || !strings.HasSuffix(got.file, ".ogg") {
		t.Errorf("request to the service: %+v", got)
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
}

func TestAITitles(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	// A stand-in for an OpenAI-compatible vision model.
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
		for _, dir := range []string{"2025/IMG_0001", "2025/2025-05-05_maya-turns-five"} { // a made-up title, and a real one
			os.MkdirAll(filepath.Join(d.Library.Root, dir), 0o755)
			if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p",
				"-metadata", "creation_time=2025-05-05T12:00:00Z", filepath.Join(d.Library.Root, dir, "video.mp4")).CombinedOutput(); err != nil {
				t.Fatalf("ffmpeg: %v %s", err, out)
			}
		}
		d.Suggest = suggest.New(d.Library, ai.Endpoint{URL: fake.URL + "/v1", Model: "qwen2.5vl:7b"}, "en")
	})
	admin, fam := adminAndFamilyOn(t, srv, st)

	if code, _ := fam.do("POST", "/api/admin/videos/IMG_0001/suggest", nil); code != 403 {
		t.Errorf("family asks for a title: %d", code)
	}
	// One video: a suggestion, nothing changed.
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
	if asked.model != "qwen2.5vl:7b" || asked.images != 4 || !strings.Contains(asked.facts, "Filmed on 5 May 2025") ||
		!strings.Contains(asked.facts, "Its current title: Maya turns five") {
		t.Errorf("what the model was sent: %+v", asked)
	}
	if _, v := fam.do("GET", "/api/videos/2025-05-05_maya-turns-five", nil); v["video"].(map[string]any)["title"] != "Maya turns five" {
		t.Error("a suggestion must not change the video")
	}

	// All videos: only the made-up title is replaced.
	if code, r := admin.do("POST", "/api/admin/suggest", nil); code != 200 || r["queued"] != 1.0 {
		t.Fatalf("title all: %d %v", code, r)
	}
	var v map[string]any
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, r := fam.do("GET", "/api/videos/IMG_0001", nil); r["video"].(map[string]any)["titleModel"] != nil {
			v = r["video"].(map[string]any)
			break
		}
	}
	if v["title"] != "Maya blows out the candles" || v["description"] != "A cake, a song, and a lot of smoke." || v["titleModel"] != "qwen2.5vl:7b" {
		t.Errorf("AI-titled video: %v", v)
	}
}
