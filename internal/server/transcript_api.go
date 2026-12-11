package server

import (
	"net/http"

	"mitube/internal/auth"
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
