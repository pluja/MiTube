package server

import (
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/library"
)

func (s *Server) videoHistory(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	changes, err := s.lib.History(r.PathValue("id"))
	reply(w, map[string]any{"changes": nonNil(changes)}, err)
}

func (s *Server) restoreChange(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, err := s.lib.Restore(r.PathValue("id"), r.PathValue("change"), library.ByPerson(u.ID, u.Name))
	reply(w, v, err)
}

func (s *Server) undoRun(w http.ResponseWriter, r *http.Request, u *auth.User) {
	undone, err := s.tasks.Undo(r.PathValue("id"), library.ByPerson(u.ID, u.Name))
	reply(w, undone, err)
}
