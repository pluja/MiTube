package server

import (
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/suggest"
)

func (s *Server) listSuggestions(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	offset, limit := page(r, 20, 50)
	reviews, total := s.suggest.Reviews(offset, limit)
	writeJSON(w, map[string]any{"suggestions": reviews, "total": total})
}

func (s *Server) acceptSuggestion(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var edits suggest.Edits
	if r.ContentLength != 0 && !readJSON(w, r, &edits) {
		return
	}
	v, err := s.suggest.Accept(r.PathValue("id"), edits, library.ByPerson(u.ID, u.Name))
	reply(w, v, err)
}

func (s *Server) acceptSuggestions(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct{ IDs []string }
	if !readJSON(w, r, &body) {
		return
	}
	accepted, err := s.suggest.AcceptAll(body.IDs, library.ByPerson(u.ID, u.Name))
	reply(w, accepted, err)
}

func (s *Server) rejectSuggestion(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.suggest.Reject(r.PathValue("id")); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
