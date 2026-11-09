package server

import (
	"net/http"
	"time"

	"mitube/internal/auth"
	"mitube/internal/playlists"
)

func viewer(u *auth.User) playlists.Viewer { return playlists.Viewer{ID: u.ID, Admin: u.IsAdmin()} }

// playlistSummary is a playlist as shown in lists, menus and the sidebar.
type playlistSummary struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Visibility  string    `json:"visibility"`
	Owner       string    `json:"owner"`
	Mine        bool      `json:"mine"`
	CanEdit     bool      `json:"canEdit"`
	Count       int       `json:"count"`
	Videos      []string  `json:"videos"` // IDs, so pages can show "saved in this playlist"
	Thumb       string    `json:"thumb,omitempty"`
	Updated     time.Time `json:"updated"`
}

// items resolves a playlist's video IDs, skipping videos that were removed.
func (s *Server) items(p playlists.Playlist) []card {
	var vs []card
	for _, id := range p.Videos {
		if v, ok := s.lib.Get(id); ok {
			vs = append(vs, card{v, s.social.Get(v.Dir()).Views})
		}
	}
	return nonNil(vs)
}

func (s *Server) summary(p playlists.Playlist, u *auth.User) playlistSummary {
	items := s.items(p)
	sum := playlistSummary{ID: p.ID, Title: p.Title, Description: p.Description, Visibility: p.Visibility,
		Owner: p.CreatedBy, Mine: p.OwnerID == u.ID, CanEdit: p.EditableBy(viewer(u)),
		Count: len(items), Videos: make([]string, len(items)), Updated: p.Updated}
	for i, v := range items {
		sum.Videos[i] = v.ID
	}
	if len(items) > 0 {
		sum.Thumb = items[0].Thumb
	}
	return sum
}

func (s *Server) listPlaylists(w http.ResponseWriter, r *http.Request, u *auth.User) {
	out := []playlistSummary{}
	for _, p := range s.playlists.Visible(viewer(u)) {
		out = append(out, s.summary(p, u))
	}
	writeJSON(w, out)
}

func (s *Server) getPlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	p, err := s.playlists.GetFor(r.PathValue("id"), viewer(u))
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, map[string]any{"playlist": s.summary(p, u), "items": s.items(p)})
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
	writeJSON(w, s.summary(p, u))
}

// updatePlaylist replaces title, description, visibility and the video order.
func (s *Server) updatePlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var e playlists.Edit
	if !readJSON(w, r, &e) {
		return
	}
	p, err := s.playlists.Update(r.PathValue("id"), e, viewer(u))
	if err != nil {
		fail(w, http.StatusForbidden, err)
		return
	}
	writeJSON(w, s.summary(p, u))
}

func (s *Server) deletePlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if err := s.playlists.Delete(r.PathValue("id"), viewer(u)); err != nil {
		fail(w, http.StatusForbidden, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
