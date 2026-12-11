package server

import (
	"log"
	"net/http"
	"strings"

	"mitube/internal/auth"
	"mitube/internal/library"
)

func (s *Server) inbox(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	// The page asks again for as many as it shows, however far down it is.
	offset, limit := page(r, 60, 1000)
	items, total := s.lib.Inbox(r.URL.Query().Get("hidden") == "1", offset, limit)
	_, hidden := s.lib.Inbox(true, 0, 0)
	for i := range items {
		items[i].Thumb = inboxThumb(items[i].Thumb)
	}
	writeJSON(w, map[string]any{
		"loose":   nonNil(s.lib.Loose()),
		"sources": nonNil(s.lib.Sources()),
		"items":   nonNil(items),
		"total":   total,
		"hidden":  hidden,
	})
}

// inboxThumb is the URL of a held video's thumbnail: held videos are only
// reachable through the inbox routes.
func inboxThumb(url string) string { return strings.Replace(url, "/media/", "/media/inbox/", 1) }

// inboxCounts are the numbers the Inbox shows; those of a service that
// isn't set up are 0.
type inboxCounts struct {
	Loose        int `json:"loose"`   // folders to split
	Waiting      int `json:"waiting"` // source videos to publish or hide
	Hidden       int `json:"hidden"`
	NoSubtitles  int `json:"noSubtitles"` // videos with sound
	Unwritten    int `json:"unwritten"`   // titles MiTube made up, or no description
	AIWritten    int `json:"aiWritten"`   // titles or descriptions
	UnnamedFaces int `json:"unnamedFaces"`
	Duplicates   int `json:"duplicates"`  // files there more than once
	Suggestions  int `json:"suggestions"` // the AI's, waiting for review, whether it's set up or not
}

func (s *Server) inboxCounts() inboxCounts {
	_, waiting := s.lib.Inbox(false, 0, 0)
	_, hidden := s.lib.Inbox(true, 0, 0)
	_, duplicates := s.lib.FindDuplicates(0, 0)
	c := inboxCounts{Loose: len(s.lib.Loose()), Waiting: waiting, Hidden: hidden, Duplicates: duplicates, Suggestions: s.suggest.ReviewCount()}
	if s.subtitles.Enabled() {
		c.NoSubtitles = len(s.subtitles.Missing())
	}
	if s.suggest.Enabled() {
		c.Unwritten, c.AIWritten = len(s.suggest.Unwritten()), len(s.suggest.AIWritten())
	}
	if s.faces.Enabled() {
		o := s.faces.Overview()
		c.UnnamedFaces = o.Faces - o.Named
	}
	return c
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

func (s *Server) decide(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body struct {
		IDs      []string
		All      bool
		Decision string
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.All {
		waiting, _ := s.lib.Inbox(false, 0, 1<<30)
		for _, v := range waiting {
			body.IDs = append(body.IDs, v.ID)
		}
	}
	if err := s.lib.Decide(body.Decision, body.IDs...); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	// The ids, for an undo that puts back exactly these.
	writeJSON(w, map[string]any{"videos": len(body.IDs), "ids": nonNil(body.IDs)})
}

func (s *Server) importVideo(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	id := r.PathValue("id")
	from, _ := s.lib.Find(id)
	v, err := s.lib.Import(id)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	// The video is in the library now: what follows is tidying, which a
	// failure mustn't report as a failed import.
	if err := s.playlists.ReplaceVideo(id, v.ID); err != nil {
		log.Printf("import %s: playlists: %v", id, err)
	}
	if err := s.social.Move(from.Dir(), v.Dir()); err != nil {
		log.Printf("import %s: comments: %v", id, err)
	}
	writeJSON(w, v)
}

func (s *Server) setSource(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	var body library.SourceSettings
	if !readJSON(w, r, &body) {
		return
	}
	if err := s.lib.SetSource(r.PathValue("name"), body); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.lib.Sources())
}

func (s *Server) inboxMedia(w http.ResponseWriter, r *http.Request) {
	v, ok := s.lib.Held(r.PathValue("id"))
	if u := s.currentUser(r); u == nil || !u.IsAdmin() || !ok {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/thumb") {
		serveFile(w, r, v.ThumbFile(), "private, max-age=31536000, immutable")
		return
	}
	serveFile(w, r, v.PlayFile(), "private, max-age=3600")
}
