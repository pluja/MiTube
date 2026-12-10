package server

import (
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/tasks"
)

func (s *Server) tasksOverview(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, s.tasks.Overview())
}

func (s *Server) estimateTask(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var req tasks.Request
	if !readJSON(w, r, &req) {
		return
	}
	e, err := s.tasks.Estimate(req)
	reply(w, e, err)
}

func (s *Server) startTask(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var req tasks.Request
	if !readJSON(w, r, &req) {
		return
	}
	run, err := s.tasks.Begin(req, tasks.Admin{ID: u.ID, Name: u.Name})
	reply(w, run, err)
}

func (s *Server) controlRun(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	control := map[string]func(id string) (tasks.RunView, error){
		"pause": s.tasks.Pause, "resume": s.tasks.Resume, "cancel": s.tasks.Cancel, "retry": s.tasks.Retry,
	}[r.PathValue("action")]
	if control == nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	run, err := control(r.PathValue("id"))
	reply(w, run, err)
}

func (s *Server) controlQueue(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	control := map[string]func(name string) error{
		"pause": s.tasks.PauseQueue, "resume": s.tasks.ResumeQueue, "cancel": s.tasks.CancelQueue, "retry": s.tasks.RetryQueue,
	}[r.PathValue("action")]
	if control == nil {
		writeErr(w, http.StatusNotFound, "Not found.")
		return
	}
	if err := control(r.PathValue("name")); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.tasks.Live())
}

func (s *Server) pauseAllTasks(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	s.tasks.PauseAll()
	writeJSON(w, s.tasks.Live())
}

func (s *Server) resumeAllTasks(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	s.tasks.ResumeAll()
	writeJSON(w, s.tasks.Live())
}

func (s *Server) setTaskSettings(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var settings tasks.Settings
	if !readJSON(w, r, &settings) {
		return
	}
	saved, err := s.tasks.SetSettings(settings)
	reply(w, saved, err)
}
