package server

import (
	"errors"
	"net/http"
	"time"

	"mitube/internal/auth"
)

// me is the public view of the signed-in person.
type me struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Role auth.Role `json:"role"`
}

func meOf(u *auth.User) me { return me{u.ID, u.Name, u.Role} }

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{"user": nil, "needsSetup": s.auth.SetupToken() != "", "features": s.features()}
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
	if throttled(w, s.loginLimit, ip) {
		return
	}
	var body struct{ Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	u, tok, err := s.auth.Login(body.Name, body.Password)
	if err != nil {
		s.loginLimit.Fail(ip)
		fail(w, http.StatusUnauthorized, err)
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

// The first-run setup link and invite/reset links work the same way: a
// one-time token plus a name and password.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) { s.redeem(w, r, s.auth.Setup) }
func (s *Server) join(w http.ResponseWriter, r *http.Request)  { s.redeem(w, r, s.auth.Join) }

func (s *Server) redeem(w http.ResponseWriter, r *http.Request, use func(token, name, password string) (*auth.User, string, error)) {
	ip := s.clientIP(r)
	if throttled(w, s.tokenLimit, ip) {
		return
	}
	var body struct{ Token, Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	u, tok, err := use(body.Token, body.Name, body.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalid) {
			s.tokenLimit.Fail(ip)
		}
		fail(w, http.StatusBadRequest, err)
		return
	}
	s.signedIn(w, r, u, tok)
}

func (s *Server) checkInvite(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if throttled(w, s.tokenLimit, ip) {
		return
	}
	info, err := s.auth.CheckInvite(r.PathValue("token"))
	if err != nil {
		s.tokenLimit.Fail(ip)
		fail(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, map[string]any{"role": info.Role, "resetFor": info.ResetFor, "createdBy": info.CreatedBy, "expires": info.Expires})
}

// ---- admin: people and invites

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, s.auth.Users())
}

func (s *Server) removeUser(w http.ResponseWriter, r *http.Request, u *auth.User) {
	if r.PathValue("id") == u.ID {
		writeErr(w, http.StatusBadRequest, "You can't remove yourself.")
		return
	}
	if err := s.auth.RemoveUser(r.PathValue("id")); err != nil {
		fail(w, http.StatusBadRequest, err)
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
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"token": tok, "invite": info})
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.auth.RevokeInvite(r.PathValue("id")); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
