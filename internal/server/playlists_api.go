package server

import (
	"net/http"
	"slices"
	"time"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/playlists"
)

type playlistSummary struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Visibility  string    `json:"visibility"`
	Owner       string    `json:"owner"`
	Mine        bool      `json:"mine"`
	CanEdit     bool      `json:"canEdit"`
	Count       int       `json:"count"`
	Videos      []string  `json:"videos"` // IDs
	Thumb       string    `json:"thumb,omitempty"`
	Updated     time.Time `json:"updated"`
}

// available are the playlist's videos the library has right now: one on an
// unplugged drive or in the trash is still in the playlist, just not shown.
func (s *Server) available(p playlists.Playlist) []library.Video {
	var vs []library.Video
	for _, id := range p.Videos {
		if v, ok := s.lib.Get(id); ok {
			vs = append(vs, v)
		}
	}
	return vs
}

func (s *Server) summary(p playlists.Playlist, u *auth.User, vs []library.Video) playlistSummary {
	sum := playlistSummary{ID: p.ID, Title: p.Title, Description: p.Description, Visibility: p.Visibility,
		Owner: p.CreatedBy, Mine: p.OwnerID == u.ID, CanEdit: p.EditableBy(u),
		Count: len(vs), Videos: make([]string, len(vs)), Updated: p.Updated}
	for i, v := range vs {
		sum.Videos[i] = v.ID
	}
	if len(vs) > 0 {
		sum.Thumb = vs[0].Thumb
	}
	return sum
}

// keepUnavailable puts back the videos the page couldn't show, and so
// couldn't send: each stays after the one that preceded it.
func keepUnavailable(old, sent []string, available func(id string) bool) []string {
	out := slices.Clone(sent)
	at := 0 // where the next one goes
	for _, id := range old {
		switch i := slices.Index(out, id); {
		case i >= 0:
			at = i + 1
		case !available(id):
			out = slices.Insert(out, at, id)
			at++
		}
	}
	return out
}

func (s *Server) listPlaylists(w http.ResponseWriter, r *http.Request, u *auth.User) {
	out := []playlistSummary{}
	for _, p := range s.playlists.Visible(u) {
		out = append(out, s.summary(p, u, s.available(p)))
	}
	writeJSON(w, out)
}

func (s *Server) getPlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	p, err := s.playlists.GetFor(r.PathValue("id"), u)
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	vs := s.available(p)
	writeJSON(w, map[string]any{"playlist": s.summary(p, u, vs), "items": s.cards(vs)})
}

func (s *Server) createPlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var e playlists.Edit
	if !readJSON(w, r, &e) {
		return
	}
	p, err := s.playlists.Create(e, u.ID, u.Name)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.summary(p, u, s.available(p)))
}

func (s *Server) updatePlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var e playlists.Edit
	if !readJSON(w, r, &e) {
		return
	}
	id := r.PathValue("id")
	if old, err := s.playlists.GetFor(id, u); err == nil {
		e.Videos = keepUnavailable(old.Videos, e.Videos, func(v string) bool { _, ok := s.lib.Get(v); return ok })
	}
	p, err := s.playlists.Update(id, e, u)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.summary(p, u, s.available(p)))
}

func (s *Server) deletePlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if err := s.playlists.Delete(r.PathValue("id"), u); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
