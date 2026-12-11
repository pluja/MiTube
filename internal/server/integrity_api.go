package server

import (
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/library"
)

func (s *Server) checksumStatus(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	s.writeChecksum(w, r.PathValue("id"))
}

func (s *Server) acceptFile(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	id := r.PathValue("id")
	if err := s.lib.AcceptFile(id); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	s.writeChecksum(w, id)
}

// writeChecksum answers with the video's checksum, null until it has one,
// and how reading its file goes.
func (s *Server) writeChecksum(w http.ResponseWriter, id string) {
	v, ok := s.lib.Find(id)
	if !ok {
		fail(w, http.StatusNotFound, library.ErrNotFound)
		return
	}
	var sum *library.Checksum
	if v.Fingerprinted() {
		sum = &v.Checksum
	}
	writeJSON(w, map[string]any{"checksum": sum, "status": s.lib.ChecksumStatus(id)})
}

func (s *Server) duplicates(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	// The page asks again for as many as it shows, however far down it is.
	offset, limit := page(r, 60, 1000)
	groups, total := s.lib.FindDuplicates(offset, limit)
	for _, g := range groups {
		for i, v := range g.Videos {
			if v.Waiting {
				g.Videos[i].Thumb = inboxThumb(v.Thumb)
			}
		}
	}
	writeJSON(w, map[string]any{"groups": nonNil(groups), "total": total})
}
