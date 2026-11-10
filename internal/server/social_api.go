package server

import (
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/randid"
	"mitube/internal/social"
	"mitube/internal/usererr"
)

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

var (
	errNotYourComment = usererr.NotFound("You can only change your own comments.")
	errCommentLength  = usererr.Error(fmt.Sprintf("Comments must be between 1 and %d characters.", maxComment))
)

func cleanComment(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" || utf8.RuneCountInString(t) > maxComment {
		return "", errCommentLength
	}
	return t, nil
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
	text, err := cleanComment(body.Text)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	c := social.Comment{ID: randid.New("c_"), AuthorID: u.ID, Author: u.Name, Text: text, Created: time.Now().UTC()}
	_, err = s.social.Update(v.Dir(), func(d *social.Data) error {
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
	reply(w, c, err)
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
	text, err := cleanComment(body.Text)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	var out social.Comment
	_, err = s.social.Update(v.Dir(), func(d *social.Data) error {
		i := slices.IndexFunc(d.Comments, func(c social.Comment) bool { return c.ID == r.PathValue("cid") && c.AuthorID == u.ID })
		if i < 0 {
			return errNotYourComment
		}
		now := time.Now().UTC()
		d.Comments[i].Text, d.Comments[i].Edited = text, &now
		out = d.Comments[i]
		return nil
	})
	reply(w, out, err)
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
			return errNotYourComment
		}
		d.Comments = slices.DeleteFunc(d.Comments, func(c social.Comment) bool { return c.ID == cid || c.Parent == cid })
		return nil
	})
	if err != nil {
		fail(w, http.StatusBadRequest, err)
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
		fail(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, summarize(d, u))
}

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
	views := s.social.Views(v.Dir())
	if count {
		d, err := s.social.Update(v.Dir(), func(d *social.Data) error { d.Views++; return nil })
		if err != nil {
			log.Printf("server: counting a view: %v", err)
		} else {
			views = d.Views
		}
	}
	writeJSON(w, map[string]int{"views": views})
}
