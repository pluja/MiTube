package server

import (
	"errors"
	"net/http"
	"strconv"

	"mitube/internal/auth"
	"mitube/internal/library"
)

const maxChunk = 64 << 20 // per PUT; the client sends 8 MB chunks

func (s *Server) startUpload(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct {
		Name string
		Size int64
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.lib.StartUpload(body.Name, body.Size)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, u)
}

func (s *Server) uploadStatus(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	u, err := s.lib.UploadStatus(r.PathValue("id"))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, u)
}

func (s *Server) uploadChunk(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Missing offset.")
		return
	}
	u, err := s.lib.UploadChunk(r.PathValue("id"), offset, http.MaxBytesReader(w, r.Body, maxChunk))
	if errors.Is(err, library.ErrOffset) {
		respond(w, http.StatusConflict, u) // tells the client where to resume
		return
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, u)
}

func (s *Server) cancelUpload(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	s.lib.CancelUpload(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) finishUpload(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct {
		library.Details
		DateAuto bool `json:"dateAuto"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	v, err := s.lib.FinishUpload(r.PathValue("id"), body.Details, body.DateAuto)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) editVideo(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var d library.Details
	if !readJSON(w, r, &d) {
		return
	}
	v, err := s.lib.SetDetails(r.PathValue("id"), d)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) trashVideo(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	v, _ := s.lib.Get(r.PathValue("id"))
	if err := s.lib.Trash(v.ID); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	s.social.Forget(v.Dir())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) thumbFromFrame(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct{ At float64 }
	if !readJSON(w, r, &body) {
		return
	}
	v, err := s.lib.ThumbFromFrame(r.PathValue("id"), body.At)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) thumbFromImage(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	v, err := s.lib.ThumbFromImage(r.PathValue("id"), http.MaxBytesReader(w, r.Body, 25<<20))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) retryWebCopy(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	s.lib.RetryTranscode(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

// inbox lists what needs an admin's attention: folders holding several
// videos, waiting to be split.
func (s *Server) inbox(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, map[string]any{"loose": nonNil(s.lib.Loose())})
}

func (s *Server) splitFolder(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct{ Path string }
	if !readJSON(w, r, &body) {
		return
	}
	n, err := s.lib.Split(body.Path)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]int{"videos": n})
}
