package server

import (
	"errors"
	"net/http"
	"time"

	"mitube/internal/auth"
	"mitube/internal/social"
)

// guestVideo is the deliberately small view a guest gets: no people, tags,
// paths, comments or anything about the rest of the library.
type guestVideo struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	Date        string  `json:"date"`
	Duration    float64 `json:"duration,omitempty"`
	Thumb       string  `json:"thumb,omitempty"`
	Web         string  `json:"web,omitempty"` // set when a browser-friendly copy exists
}

func (s *Server) guestOpen(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if throttled(w, s.tokenLimit, ip) {
		return
	}
	var body struct{ Token, Pin string }
	if !readJSON(w, r, &body) {
		return
	}
	existing := ""
	if c, err := r.Cookie(guestCookie); err == nil {
		existing = c.Value
	}
	gs, err := s.auth.OpenGuestLink(body.Token, body.Pin, existing)
	switch {
	case errors.Is(err, auth.ErrPinRequired), errors.Is(err, auth.ErrPinWrong):
		if errors.Is(err, auth.ErrPinWrong) {
			s.tokenLimit.Fail(ip)
		}
		respond(w, http.StatusUnauthorized, map[string]any{"error": err.Error(), "pinRequired": true})
		return
	case errors.Is(err, auth.ErrPinLocked):
		fail(w, http.StatusTooManyRequests, err)
		return
	case err != nil:
		s.tokenLimit.Fail(ip)
		fail(w, http.StatusNotFound, err)
		return
	}
	title, videos, ok := s.guestContent(gs.Link)
	if !ok {
		fail(w, http.StatusNotFound, auth.ErrInvalid)
		return
	}
	if gs.New {
		s.setCookie(w, r, guestCookie, gs.Token, gs.Expires, http.SameSiteStrictMode)
		if v, ok := s.lib.Get(videos[0].ID); ok {
			s.social.Update(v.Dir(), func(d *social.Data) error { d.Views++; return nil })
		}
	}
	writeJSON(w, map[string]any{
		"title":  title, // the playlist's title; empty for a single video
		"videos": videos,
		"link":   map[string]any{"expires": gs.Link.Expires, "sharedBy": gs.Link.CreatedBy, "allowDownload": gs.Link.AllowDownload},
	})
}

// guestContent is what a link shares: one video, or a playlist's current
// videos. ok is false if it's gone (or the playlist is empty).
func (s *Server) guestContent(l auth.GuestLinkInfo) (playlistTitle string, videos []guestVideo, ok bool) {
	ids := []string{l.VideoID}
	if l.PlaylistID != "" {
		p, found := s.playlists.Get(l.PlaylistID)
		if !found {
			return "", nil, false
		}
		playlistTitle, ids = p.Title, p.Videos
	}
	for _, id := range ids {
		if v, found := s.lib.Get(id); found {
			videos = append(videos, guestVideo{v.ID, v.Title, v.Description, v.Date, v.Duration, v.Thumb, v.Web})
		}
	}
	return playlistTitle, videos, len(videos) > 0
}

// ---- admin: guest links

type guestLinkRow struct {
	auth.GuestLinkInfo
	Title string `json:"title"` // of the shared video or playlist
}

func (s *Server) listGuestLinks(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	links := s.auth.GuestLinks()
	rows := make([]guestLinkRow, len(links))
	for i, l := range links {
		rows[i] = guestLinkRow{l, "(removed)"}
		if v, ok := s.lib.Get(l.VideoID); ok {
			rows[i].Title = v.Title
		} else if p, ok := s.playlists.Get(l.PlaylistID); ok {
			rows[i].Title = p.Title
		}
	}
	writeJSON(w, rows)
}

func (s *Server) createGuestLink(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct {
		VideoID, PlaylistID, Label, Pin string
		AllowDownload                   bool
		Days                            float64
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.VideoID != "" {
		if _, ok := s.lib.Get(body.VideoID); !ok {
			writeErr(w, http.StatusNotFound, "Video not found.")
			return
		}
	} else if _, err := s.playlists.GetFor(body.PlaylistID, viewer(u)); err != nil {
		fail(w, http.StatusNotFound, err) // can only share playlists you can see
		return
	}
	tok, info, err := s.auth.CreateGuestLink(u, auth.NewGuestLink{
		VideoID: body.VideoID, PlaylistID: body.PlaylistID, Label: body.Label, Pin: body.Pin, AllowDownload: body.AllowDownload,
		TTL: time.Duration(body.Days * float64(24*time.Hour)),
	})
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"token": tok, "link": info})
}

func (s *Server) revokeGuestLink(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.auth.RevokeGuestLink(r.PathValue("id")); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
