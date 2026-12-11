package server

import (
	"net/http/httptest"
	"slices"
	"testing"
)

// The admin made the link, so it only works while the playlist is one the
// admin could share: its owner making it private ends it.
func TestGuestPlaylistLinkEndsWhenTheOwnerMakesItPrivate(t *testing.T) {
	srv, st := setupServer(t)
	admin, leo := adminAndFamilyOn(t, srv, st)
	_, p := leo.do("POST", "/api/playlists", map[string]any{"title": "Trip", "visibility": "family", "videos": []string{"2026-01-01_shared"}})
	_, res := admin.do("POST", "/api/admin/guest-links", map[string]any{"playlistId": p["id"], "days": 1})
	guest := newClient(t, srv.URL)
	if code, _ := guest.do("POST", "/api/guest/open", map[string]string{"token": res["token"].(string)}); code != 200 {
		t.Fatalf("open: %d", code)
	}
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 200 {
		t.Fatalf("video: %d", code)
	}
	leo.do("PUT", "/api/playlists/"+p["id"].(string), map[string]any{"title": "Trip", "visibility": "private", "videos": []string{"2026-01-01_shared"}})
	if code, _ := guest.do("GET", "/media/2026-01-01_shared/video", nil); code != 404 {
		t.Errorf("video of a private playlist: %d", code)
	}
	if code, _ := newClient(t, srv.URL).do("POST", "/api/guest/open", map[string]string{"token": res["token"].(string)}); code != 404 {
		t.Errorf("opening the link of a private playlist: %d", code)
	}
}

func TestNegativeOffsetIsHarmless(t *testing.T) {
	_, leo := adminAndFamily(t)
	for _, path := range []string{"/api/videos?offset=-5", "/api/videos?limit=-1&offset=-1"} {
		if code, res := leo.do("GET", path, nil); code != 200 || len(res["items"].([]any)) == 0 {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// A page asking for more than the most gets the most, not far fewer: a
// list refreshing everything it shows mustn't shrink to the first page.
func TestPageLimit(t *testing.T) {
	for query, want := range map[string]int{"": 60, "limit=0": 60, "limit=-3": 60, "limit=x": 60, "limit=25": 25, "limit=1000": 1000, "limit=1001": 1000, "limit=99999": 1000} {
		r := httptest.NewRequest("GET", "/api/admin/inbox?"+query, nil)
		if _, limit := page(r, 60, 1000); limit != want {
			t.Errorf("%q: limit %d, want %d", query, limit, want)
		}
	}
}

func TestEditingAPlaylistKeepsVideosThatAreAway(t *testing.T) {
	away := func(id string) bool { return id == "x" || id == "y" }
	old := []string{"a", "x", "b", "y", "c"}
	for _, c := range []struct {
		sent, want []string
	}{
		{[]string{"a", "b", "c"}, old},
		{[]string{"c", "b", "a"}, []string{"c", "b", "y", "a", "x"}}, // each follows the video it followed
		{[]string{"a", "c"}, []string{"a", "x", "y", "c"}},           // b is gone: y follows x
		{[]string{"a", "b", "c", "d"}, []string{"a", "x", "b", "y", "c", "d"}},
		{nil, []string{"x", "y"}},
	} {
		got := keepUnavailable(old, c.sent, func(id string) bool { return !away(id) })
		if !slices.Equal(got, c.want) {
			t.Errorf("sent %v: got %v, want %v", c.sent, got, c.want)
		}
	}
}
