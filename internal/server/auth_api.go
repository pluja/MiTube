package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"mitube/internal/auth"
)

type me struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Role auth.Role `json:"role"`
}

func meOf(u *auth.User) me { return me{u.ID, u.Name, u.Role} }

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{"user": nil, "needsSetup": s.auth.SetupToken() != ""}
	if u := s.currentUser(r); u != nil {
		resp["user"] = meOf(u)
	}
	writeJSON(w, resp)
}

func (s *Server) signedIn(w http.ResponseWriter, r *http.Request, u *auth.User, tok string) {
	s.setCookie(w, r, sessionCookie, tok, time.Now().Add(auth.SessionTTL), http.SameSiteLaxMode)
	writeJSON(w, map[string]any{"user": meOf(u)})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.loginLimit.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
		return
	}
	var body struct{ Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	u, tok, err := s.auth.Login(body.Name, body.Password)
	if err != nil {
		s.loginLimit.Fail(ip)
		writeAuthErr(w, http.StatusUnauthorized, err)
		return
	}
	s.signedIn(w, r, u, tok)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.auth.Logout(c.Value)
	}
	s.setCookie(w, r, sessionCookie, "", time.Unix(0, 0), http.SameSiteLaxMode)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.tokenLimit.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return
	}
	var body struct{ Token, Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	u, tok, err := s.auth.Setup(body.Token, body.Name, body.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalid) {
			s.tokenLimit.Fail(ip)
		}
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	s.signedIn(w, r, u, tok)
}

func (s *Server) checkInvite(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.tokenLimit.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return
	}
	info, err := s.auth.CheckInvite(r.PathValue("token"))
	if err != nil {
		s.tokenLimit.Fail(ip)
		writeAuthErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, map[string]any{"role": info.Role, "resetFor": info.ResetFor, "createdBy": info.CreatedBy, "expires": info.Expires})
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.tokenLimit.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again later.")
		return
	}
	var body struct{ Token, Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	u, tok, err := s.auth.Join(body.Token, body.Name, body.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalid) {
			s.tokenLimit.Fail(ip)
		}
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	s.signedIn(w, r, u, tok)
}

// ---- guests -----------------------------------------------------------------------

// guestVideo is the deliberately small view a guest gets: no people, tags,
// paths, comments or anything about the rest of the library.
type guestVideo struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	Date        string  `json:"date"`
	Duration    float64 `json:"duration,omitempty"`
	Thumb       string  `json:"thumb,omitempty"`
	Web         string  `json:"web,omitempty"`  // set when a browser-friendly copy exists
	File        string  `json:"file,omitempty"` // only when downloads are allowed
}

func (s *Server) guestOpen(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.tokenLimit.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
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
	link, sess, err := s.auth.OpenGuestLink(body.Token, body.Pin, existing)
	switch {
	case errors.Is(err, auth.ErrPinRequired):
		writeJSON401(w, err.Error(), true)
		return
	case errors.Is(err, auth.ErrPinWrong):
		s.tokenLimit.Fail(ip)
		writeJSON401(w, err.Error(), true)
		return
	case errors.Is(err, auth.ErrPinLocked):
		writeErr(w, http.StatusTooManyRequests, err.Error())
		return
	case err != nil:
		s.tokenLimit.Fail(ip)
		writeAuthErr(w, http.StatusNotFound, err)
		return
	}
	v, ok := s.lib.Get(link.VideoID)
	if !ok {
		writeErr(w, http.StatusNotFound, auth.ErrInvalid.Error())
		return
	}
	if sess != existing {
		exp := time.Now().Add(auth.GuestSessionTTL)
		if link.Expires.Before(exp) {
			exp = link.Expires
		}
		s.setCookie(w, r, guestCookie, sess, exp, http.SameSiteStrictMode)
		s.social.Update(v.Dir(), func(d *socialData) error { d.Views++; return nil })
	}
	gv := guestVideo{ID: v.ID, Title: v.Title, Description: v.Description, Date: v.Date, Duration: v.Duration, Thumb: v.Thumb, Web: v.Web}
	if link.AllowDownload {
		gv.File = v.Video
	}
	writeJSON(w, map[string]any{
		"video": gv,
		"link":  map[string]any{"expires": link.Expires, "sharedBy": link.CreatedBy, "allowDownload": link.AllowDownload},
	})
}

func writeJSON401(w http.ResponseWriter, msg string, pinRequired bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]any{"error": msg, "pinRequired": pinRequired})
}

// ---- admin ------------------------------------------------------------------------

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, s.auth.Users())
}

func (s *Server) removeUser(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if r.PathValue("id") == u.ID {
		writeErr(w, http.StatusBadRequest, "You can't remove yourself.")
		return
	}
	if err := s.auth.RemoveUser(r.PathValue("id")); err != nil {
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listInvites(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, s.auth.Invites())
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct {
		Role        auth.Role
		ResetUserID string
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Role == "" {
		body.Role = auth.Family
	}
	tok, info, err := s.auth.CreateInvite(u, body.Role, body.ResetUserID)
	if err != nil {
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"token": tok, "invite": info})
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.auth.RevokeInvite(r.PathValue("id")); err != nil {
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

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
		VideoID       string
		Label         string
		Pin           string
		AllowDownload bool
		Days          float64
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
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"token": tok, "link": info})
}

func (s *Server) revokeGuestLink(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.auth.RevokeGuestLink(r.PathValue("id")); err != nil {
		writeAuthErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
