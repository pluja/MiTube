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
	v, ok := s.lib.Get(gs.Link.VideoID)
	if !ok {
		fail(w, http.StatusNotFound, auth.ErrInvalid)
		return
	}
	if gs.New {
		s.setCookie(w, r, guestCookie, gs.Token, gs.Expires, http.SameSiteStrictMode)
		s.social.Update(v.Dir(), func(d *social.Data) error { d.Views++; return nil })
	}
	writeJSON(w, map[string]any{
		"video": guestVideo{v.ID, v.Title, v.Description, v.Date, v.Duration, v.Thumb, v.Web},
		"link":  map[string]any{"expires": gs.Link.Expires, "sharedBy": gs.Link.CreatedBy, "allowDownload": gs.Link.AllowDownload},
	})
}

// ---- admin: guest links

type guestLinkRow struct {
	auth.GuestLinkInfo
	VideoTitle string `json:"videoTitle"`
}

func (s *Server) listGuestLinks(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	links := s.auth.GuestLinks()
	rows := make([]guestLinkRow, len(links))
	for i, l := range links {
		rows[i] = guestLinkRow{l, "(video removed)"}
		if v, ok := s.lib.Get(l.VideoID); ok {
			rows[i].VideoTitle = v.Title
		}
	}
	writeJSON(w, rows)
}

func (s *Server) createGuestLink(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct {
		VideoID, Label, Pin string
		AllowDownload       bool
		Days                float64
	}
	if !readJSON(w, r, &body) {
		return
	}
	if _, ok := s.lib.Get(body.VideoID); !ok {
		writeErr(w, http.StatusNotFound, "Video not found.")
		return
	}
	tok, info, err := s.auth.CreateGuestLink(u, auth.NewGuestLink{
		VideoID: body.VideoID, Label: body.Label, Pin: body.Pin, AllowDownload: body.AllowDownload,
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
