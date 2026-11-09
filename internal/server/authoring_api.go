package server

import (
	"errors"
	"net/http"
	"strconv"

	"mitube/internal/auth"
	"mitube/internal/library"
)

const maxChunk = 64 << 20 // per PUT; the client sends 8 MB chunks

// writeLibErr shows InputError messages and maps not-found; logs the rest.
func writeLibErr(w http.ResponseWriter, err error) {
	var ie library.InputError
	switch {
	case errors.As(err, &ie):
		writeErr(w, http.StatusBadRequest, ie.Error())
	case errors.Is(err, library.ErrNotFound):
		writeErr(w, http.StatusNotFound, "Not found.")
	default:
		writeAuthErr(w, http.StatusInternalServerError, err)
	}
}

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
		writeLibErr(w, err)
		return
	}
	writeJSON(w, u)
}

func (s *Server) uploadStatus(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	u, err := s.lib.UploadStatus(r.PathValue("id"))
	if err != nil {
		writeLibErr(w, err)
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
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		writeBody(w, u)
		return
	}
	if err != nil {
		writeLibErr(w, err)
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
		writeLibErr(w, err)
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
		writeLibErr(w, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) trashVideo(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.lib.Trash(r.PathValue("id")); err != nil {
		writeLibErr(w, err)
		return
	}
	s.social.Forget()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) thumbFromFrame(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct{ At float64 }
	if !readJSON(w, r, &body) {
		return
	}
	v, err := s.lib.ThumbFromFrame(r.PathValue("id"), body.At)
	if err != nil {
		writeLibErr(w, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) thumbFromImage(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	v, err := s.lib.ThumbFromImage(r.PathValue("id"), http.MaxBytesReader(w, r.Body, 25<<20))
	if err != nil {
		writeLibErr(w, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) retryWebCopy(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	s.lib.RetryTranscode(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}
