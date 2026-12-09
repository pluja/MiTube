package server

import (
	"mime"
	"net/http"

	"mitube/internal/auth"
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
		"enabled": s.suggest.Enabled(), "untitled": len(s.suggest.Untitled()), "pending": s.suggest.Pending(),
	})
}

func (s *Server) requestAllSuggestions(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if !s.suggest.Enabled() {
		writeErr(w, http.StatusBadRequest, "No AI model is set up.")
		return
	}
	writeJSON(w, map[string]int{"queued": s.suggest.RequestAll()})
}
