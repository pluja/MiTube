package server

import (
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/social"
)

type card struct {
	library.Video
	Views int `json:"views"`
}

func (s *Server) cards(vs []library.Video) []card {
	out := make([]card, len(vs))
	for i, v := range vs {
		out[i] = card{v, s.social.Views(v.Dir())}
	}
	return out
}

func (s *Server) listVideos(w http.ResponseWriter, r *http.Request, u *auth.User) {
	lq, picturesErr := s.searchQuery(r)
	if id := r.URL.Query().Get("event"); id != "" {
		e, ok := s.lib.Event(id, s.people.Birthdays())
		if !ok {
			writeErr(w, http.StatusNotFound, "Event not found.")
			return
		}
		lq.IDs = e.Videos
	}
	if r.URL.Query().Get("liked") != "" {
		lq.IDs = s.likedAmong(lq.IDs, u)
	}
	lq.Offset, lq.Limit = page(r, 60, 200)
	items, total := s.lib.List(lq)
	writeJSON(w, map[string]any{"items": s.cards(items), "total": total, "picturesFailed": picturesErr != nil})
}

// likedAmong are the videos of ids (all of them if nil) that u likes.
func (s *Server) likedAmong(ids []string, u *auth.User) []string {
	liked := s.social.LikedBy(u.ID)
	among, _ := s.lib.List(library.Query{IDs: ids})
	kept := []string{} // not nil, which would mean all of them
	for _, v := range among {
		if liked[v.Dir()] {
			kept = append(kept, v.ID)
		}
	}
	return kept
}

func libraryQuery(r *http.Request) library.Query {
	q := r.URL.Query()
	return library.Query{
		Q: q.Get("q"), Tag: q.Get("tag"), Person: q.Get("person"), Author: q.Get("author"), Year: q.Get("year"), Source: q.Get("source"),
		Place: q.Get("place"), Camera: q.Get("camera"), From: q.Get("from"), To: q.Get("to"), Order: library.Order(q.Get("order")),
	}
}

// searchQuery is the request's query, with the videos whose pictures show
// what it searches for. If the service fails, the words still find what
// they find: the error says why nothing else was.
func (s *Server) searchQuery(r *http.Request) (library.Query, error) {
	q := libraryQuery(r)
	pictures, err := s.pictures.Find(r.Context(), library.PictureWords(q.Q))
	q.Pictures = pictures
	return q, err
}

type socialSummary struct {
	Views    int      `json:"views"`
	Likes    []string `json:"likes"` // names
	Liked    bool     `json:"liked"`
	Comments int      `json:"comments"`
}

func summarize(d social.Data, u *auth.User) socialSummary {
	sum := socialSummary{Views: d.Views, Likes: []string{}, Comments: len(d.Comments)}
	for _, l := range d.Likes {
		sum.Likes = append(sum.Likes, l.Name)
		sum.Liked = sum.Liked || l.UserID == u.ID
	}
	return sum
}

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{
		"video":   v,
		"social":  summarize(s.social.Get(v.Dir()), u),
		"cast":    nonNil(s.faces.Appearances(v.ID)),
		"related": s.cards(s.lib.Related(v, 20)),
	})
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, nonNil(s.lib.Events(s.people.Birthdays())))
}

func (s *Server) getEvent(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	e, ok := s.lib.Event(r.PathValue("id"), s.people.Birthdays())
	if !ok {
		writeErr(w, http.StatusNotFound, "Event not found.")
		return
	}
	writeJSON(w, e)
}

// facets: with the picture search failing, the counts are of word matches,
// as the list is, which says so.
func (s *Server) facets(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	q, _ := s.searchQuery(r)
	writeJSON(w, s.lib.Facets(q))
}

// Comments are reindexed in the background, after Scan returns.
func (s *Server) Scan() error {
	if err := s.lib.Scan(); err != nil {
		return err
	}
	all, _ := s.lib.List(library.Query{})
	dirs := make([]string, len(all))
	for i, v := range all {
		dirs[i] = v.Dir()
	}
	s.social.Reindex(dirs)
	return nil
}

func (s *Server) getProgress(w http.ResponseWriter, r *http.Request, u *auth.User) {
	writeJSON(w, s.progress.All(u.ID))
}

func (s *Server) putProgress(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct{ T, D float64 }
	if !readJSON(w, r, &body) {
		return
	}
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	if err := s.progress.Set(u.ID, v.ID, body.T, body.D); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
