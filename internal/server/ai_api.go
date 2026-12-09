package server

import (
	"cmp"
	"mime"
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/jobs"
)

func init() { mime.AddExtensionType(".vtt", "text/vtt; charset=utf-8") }

// The hosts tell admins where each service sends data before they use it;
// nobody else is told where those services are.
func (s *Server) features(u *auth.User) map[string]any {
	f := map[string]any{"subtitles": s.subtitles.Enabled(), "aiTitles": s.suggest.Enabled(), "faces": s.faces.Enabled()}
	if u == nil || !u.IsAdmin() {
		return f
	}
	if s.subtitles.Enabled() {
		f["subtitlesHost"], f["subtitlesLanguages"] = s.subtitles.Host(), s.subtitles.Languages()
	}
	if s.suggest.Enabled() {
		f["aiTitlesHost"] = s.suggest.Host()
	}
	if s.faces.Enabled() {
		f["facesHost"] = s.faces.Host()
	}
	return f
}

func (s *Server) subtitleFile(w http.ResponseWriter, r *http.Request) {
	v, ok := s.mediaAccess(r, false)
	if !ok || v.SubtitleFile() == "" {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, v.SubtitleFile(), "private, no-cache")
}

func (s *Server) subtitleStatus(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, map[string]any{"status": s.subtitles.Status(r.PathValue("id"))})
}

func (s *Server) requestSubtitles(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	id := r.PathValue("id")
	var body struct{ Language string } // optional: empty lets the service tell
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	if err := s.subtitles.Request(id, body.Language); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"status": s.subtitles.Status(id)})
}

func (s *Server) subtitlesOverview(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, map[string]any{
		"enabled": s.subtitles.Enabled(), "missing": len(s.subtitles.Missing()), "pending": s.subtitles.Pending(),
		"batch": s.batchReport(s.subtitles.Batch()),
	})
}

func (s *Server) requestAllSubtitles(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if !s.subtitles.Enabled() {
		writeErr(w, http.StatusBadRequest, "No transcription service is set up.")
		return
	}
	writeJSON(w, map[string]int{"queued": s.subtitles.RequestAll()})
}

func (s *Server) suggestStatus(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, map[string]any{"status": s.suggest.Status(r.PathValue("id"))})
}

func (s *Server) requestSuggestion(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	id := r.PathValue("id")
	if err := s.suggest.Request(id); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"status": s.suggest.Status(id)})
}

func (s *Server) suggestOverview(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, map[string]any{
		"enabled": s.suggest.Enabled(), "untitled": len(s.suggest.Untitled()), "aiTitled": len(s.suggest.AITitled()),
		"pending": s.suggest.Pending(),
		"batch":   s.batchReport(s.suggest.Batch()),
	})
}

func (s *Server) requestAllSuggestions(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if !s.suggest.Enabled() {
		writeErr(w, http.StatusBadRequest, "No AI model is set up.")
		return
	}
	writeJSON(w, map[string]int{"queued": s.suggest.RequestAll()})
}

func (s *Server) redoAllSuggestions(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if !s.suggest.Enabled() {
		writeErr(w, http.StatusBadRequest, "No AI model is set up.")
		return
	}
	writeJSON(w, map[string]int{"queued": s.suggest.RedoAll()})
}

type videoRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type failedVideo struct {
	videoRef
	Error string `json:"error"`
}

// batchReport names the videos a batch is on and failed on, for admins
// to see which they were.
func (s *Server) batchReport(b jobs.Batch) map[string]any {
	ref := func(id string) videoRef {
		v, _ := s.lib.Get(id) // gone since: the ID is all there is
		return videoRef{ID: id, Title: cmp.Or(v.Title, id)}
	}
	failed := make([]failedVideo, len(b.Failed))
	for i, f := range b.Failed {
		failed[i] = failedVideo{ref(f.ID), f.Error}
	}
	report := map[string]any{"total": b.Total, "done": b.Done, "failed": failed, "left": b.Left}
	if b.Working != "" {
		report["working"] = ref(b.Working)
	}
	return report
}
