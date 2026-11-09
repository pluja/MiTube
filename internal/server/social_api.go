package server

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/social"
)

type socialData = social.Data

const maxComment = 5000

func (s *Server) videoOr404(w http.ResponseWriter, r *http.Request) (library.Video, bool) {
	v, ok := s.lib.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "Video not found.")
	}
	return v, ok
}

func (s *Server) listComments(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	writeJSON(w, nonNil(s.social.Get(v.Dir()).Comments))
}

func cleanComment(t string) (string, bool) {
	t = strings.TrimSpace(t)
	return t, t != "" && utf8.RuneCountInString(t) <= maxComment
}

func (s *Server) addComment(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	var body struct{ Text, Parent string }
	if !readJSON(w, r, &body) {
		return
	}
	text, ok := cleanComment(body.Text)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Comments must be between 1 and 5000 characters.")
		return
	}
	c := social.Comment{ID: social.NewID(), AuthorID: u.ID, Author: u.Name, Text: text, Created: time.Now().UTC()}
	_, err := s.social.Update(v.Dir(), func(d *social.Data) error {
		if body.Parent != "" {
			i := slices.IndexFunc(d.Comments, func(x social.Comment) bool { return x.ID == body.Parent })
			if i < 0 {
				return social.ErrNotFound
			}
			c.Parent = d.Comments[i].ID
			if d.Comments[i].Parent != "" { // keep replies one level deep
				c.Parent = d.Comments[i].Parent
			}
		}
		d.Comments = append(d.Comments, c)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Could not add the comment.")
		return
	}
	writeJSON(w, c)
}

func (s *Server) editComment(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	var body struct{ Text string }
	if !readJSON(w, r, &body) {
		return
	}
	text, ok := cleanComment(body.Text)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Comments must be between 1 and 5000 characters.")
		return
	}
	var out social.Comment
	_, err := s.social.Update(v.Dir(), func(d *social.Data) error {
		for i := range d.Comments {
			c := &d.Comments[i]
			if c.ID == r.PathValue("cid") && c.AuthorID == u.ID {
				now := time.Now().UTC()
				c.Text, c.Edited = text, &now
				out = *c
				return nil
			}
		}
		return social.ErrNotFound
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "You can only edit your own comments.")
		return
	}
	writeJSON(w, out)
}

func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	cid := r.PathValue("cid")
	_, err := s.social.Update(v.Dir(), func(d *social.Data) error {
		i := slices.IndexFunc(d.Comments, func(c social.Comment) bool { return c.ID == cid })
		if i < 0 || d.Comments[i].AuthorID != u.ID && !u.IsAdmin() {
			return social.ErrNotFound
		}
		d.Comments = slices.DeleteFunc(d.Comments, func(c social.Comment) bool { return c.ID == cid || c.Parent == cid })
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "You can only delete your own comments.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setLike(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	var body struct{ Liked bool }
	if !readJSON(w, r, &body) {
		return
	}
	d, err := s.social.Update(v.Dir(), func(d *social.Data) error {
		d.Likes = slices.DeleteFunc(d.Likes, func(l social.Like) bool { return l.UserID == u.ID })
		if body.Liked {
			d.Likes = append(d.Likes, social.Like{UserID: u.ID, Name: u.Name, At: time.Now().UTC()})
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save.")
		return
	}
	writeJSON(w, summarize(d, u))
}

// addView counts a view at most once per person per video every 6 hours.
func (s *Server) addView(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.videoOr404(w, r)
	if !ok {
		return
	}
	key := u.ID + "|" + v.ID
	s.viewsMu.Lock()
	now := time.Now()
	last, seen := s.views[key]
	count := !seen || now.Sub(last) > 6*time.Hour
	if count {
		s.views[key] = now
	}
	if len(s.views) > 50_000 {
		for k, t := range s.views {
			if now.Sub(t) > 6*time.Hour {
				delete(s.views, k)
			}
		}
	}
	s.viewsMu.Unlock()
	d := s.social.Get(v.Dir())
	if count {
		d, _ = s.social.Update(v.Dir(), func(d *social.Data) error { d.Views++; return nil })
	}
	writeJSON(w, map[string]int{"views": d.Views})
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
