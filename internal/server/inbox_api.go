package server

import (
	"net/http"
	"strconv"
	"strings"

	"mitube/internal/auth"
	"mitube/internal/library"
)

// The admin's Inbox: folders holding several videos, sources and their
// settings, and source videos waiting for a decision (or hidden ones).
func (s *Server) inbox(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil || limit < 0 || limit > 60 {
		limit = 60
	}
	items, total := s.lib.Inbox(q.Get("hidden") == "1", offset, limit)
	_, hidden := s.lib.Inbox(true, 0, 0)
	for i := range items { // held videos are only reachable through the inbox routes
		items[i].Thumb = strings.Replace(items[i].Thumb, "/media/", "/media/inbox/", 1)
	}
	writeJSON(w, map[string]any{
		"loose":   nonNil(s.lib.Loose()),
		"sources": nonNil(s.lib.Sources()),
		"items":   nonNil(items),
		"total":   total,
		"hidden":  hidden,
	})
}

func (s *Server) splitFolder(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct{ Path string }
	if !readJSON(w, r, &body) {
		return
	}
	n, err := s.lib.Split(body.Path)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]int{"videos": n})
}

// decide publishes, hides or un-hides source videos: the given ones, or
// with all, everything waiting.
func (s *Server) decide(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct {
		IDs      []string
		All      bool
		Decision string
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.All {
		waiting, _ := s.lib.Inbox(false, 0, 1<<30)
		for _, v := range waiting {
			body.IDs = append(body.IDs, v.ID)
		}
	}
	for _, id := range body.IDs {
		if err := s.lib.Decide(id, body.Decision); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
	}
	writeJSON(w, map[string]int{"videos": len(body.IDs)})
}

// importVideo copies a source video into the library. Its comments and
// playlist places move to the copy.
func (s *Server) importVideo(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	id := r.PathValue("id")
	from, ok := s.lib.Get(id)
	if !ok {
		from, _ = s.lib.Held(id)
	}
	v, err := s.lib.Import(id)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if err := s.social.Move(from.Dir(), v.Dir()); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	s.playlists.ReplaceVideo(id, v.ID)
	writeJSON(w, v)
}

func (s *Server) setSource(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body library.SourceSettings
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.lib.SetSource(r.PathValue("name"), body); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.lib.Sources())
}

// inboxMedia lets admins preview a video that isn't in the library yet.
func (s *Server) inboxMedia(w http.ResponseWriter, r *http.Request) {
	v, ok := s.lib.Held(r.PathValue("id"))
	if u := s.currentUser(r); u == nil || !u.IsAdmin() || !ok {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/thumb") {
		serveFile(w, r, v.ThumbFile(), "private, max-age=31536000, immutable")
		return
	}
	serveFile(w, r, v.PlayFile(), "private, max-age=3600")
}
