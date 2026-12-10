package server

import (
	"net/http"
	"strconv"

	"mitube/internal/auth"
	"mitube/internal/faces"
	"mitube/internal/usererr"
)

func (s *Server) facesOverview(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, s.faces.Overview())
}

func (s *Server) requestAllFaces(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if !s.faces.Enabled() {
		writeErr(w, http.StatusBadRequest, "No face recognition service is set up.")
		return
	}
	n, err := s.faces.RequestAll(r.Context(), true)
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]int{"queued": n})
}

func (s *Server) facesReview(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	groups, more := s.faces.Review()
	writeJSON(w, map[string]any{"groups": nonNil(groups), "more": more})
}

// Each decision answers with the faces' states before it; sending those
// back as "restore" undoes it.
func (s *Server) decideFaces(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct {
		Action string        `json:"action"` // name | not | ignore | restore
		Name   string        `json:"name"`
		Faces  []faces.Ref   `json:"faces"`
		States []faces.State `json:"states"` // for restore
	}
	if !readJSON(w, r, &body) {
		return
	}
	var before []faces.State
	var err error
	switch body.Action {
	case "name":
		before, err = s.faces.Name(body.Faces, body.Name)
	case "not":
		before, err = s.faces.Not(body.Faces, body.Name)
	case "ignore":
		before, err = s.faces.Ignore(body.Faces)
	case "restore":
		err = s.faces.Restore(body.States)
	default:
		err = usererr.Error("Unknown action.")
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	s.live.inboxChanged()
	writeJSON(w, map[string]any{"before": nonNil(before)})
}

func (s *Server) videoFaces(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	list, scanned := s.faces.VideoFaces(r.PathValue("id"))
	writeJSON(w, map[string]any{"faces": nonNil(list), "scanned": scanned})
}

// Family members may see faces; guests only ever see the video they were
// sent. ?scan= is the stamp of the scan that numbered the face: under
// another scan, its number is another face's, so there's no picture to
// send, nor one to redirect to.
func (s *Server) faceThumb(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || s.currentUser(r) == nil {
		http.NotFound(w, r)
		return
	}
	b, err := s.faces.Picture(faces.Ref{Video: r.PathValue("id"), N: n, Scan: r.URL.Query().Get("scan")})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(b)
}
