package server

import (
	"net/http"
	"time"

	"mitube/internal/auth"
	"mitube/internal/playlists"
)

// playlistSummary is a playlist as shown in lists and the sidebar.
type playlistSummary struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Count       int       `json:"count"`
	Videos      []string  `json:"videos"`          // IDs, so pages can show "saved in this playlist"
	Thumb       string    `json:"thumb,omitempty"` // first video's thumbnail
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

func (s *Server) summary(p playlists.Playlist) playlistSummary {
	items := s.items(p)
	sum := playlistSummary{ID: p.ID, Title: p.Title, Description: p.Description, Count: len(items),
		Videos: make([]string, len(items)), Updated: p.Updated}
	for i, v := range items {
		sum.Videos[i] = v.ID
	}
	if len(items) > 0 {
		sum.Thumb = items[0].Thumb
	}
	return sum
}

func (s *Server) listPlaylists(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	all := s.playlists.All()
	out := make([]playlistSummary, len(all))
	for i, p := range all {
		out[i] = s.summary(p)
	}
	writeJSON(w, out)
}

func (s *Server) getPlaylist(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	p, ok := s.playlists.Get(r.PathValue("id"))
	if !ok {
		fail(w, 0, playlists.ErrNotFound)
		return
	}
	writeJSON(w, map[string]any{"playlist": s.summary(p), "items": s.items(p)})
}

func (s *Server) createPlaylist(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var e playlists.Edit
	if !readJSON(w, r, &e) {
		return
	}
	p, err := s.playlists.Create(e, u.Name)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.summary(p))
}

// updatePlaylist replaces title, description and the full video order.
func (s *Server) updatePlaylist(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var e playlists.Edit
	if !readJSON(w, r, &e) {
		return
	}
	p, err := s.playlists.Update(r.PathValue("id"), e)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.summary(p))
}

func (s *Server) deletePlaylist(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.playlists.Delete(r.PathValue("id")); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
