package server

import (
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/library"
)

// transcript is for the family: a guest's player gets the subtitles file
// alone (see subtitleFile).
func (s *Server) transcript(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	t, err := v.Transcript()
	reply(w, t, err)
}

// fixTranscript answers the video and its transcript as they are now.
func (s *Server) fixTranscript(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct {
		Version string
		Lines   []library.LineFix
	}
	// Every line of three hours of speech, fixed at once, fits.
	if !readJSONUpTo(w, r, &body, 1<<20) {
		return
	}
	v, err := s.lib.FixSubtitles(r.PathValue("id"), body.Version, body.Lines, library.ByPerson(u.ID, u.Name))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	t, err := v.Transcript()
	reply(w, map[string]any{"video": v, "transcript": t}, err)
}
