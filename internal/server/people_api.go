package server

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/social"
)

// personView is a person as the app shows them.
type personView struct {
	Name        string `json:"name"`
	Videos      int    `json:"videos"`
	Photo       string `json:"photo,omitempty"` // URL
	Bio         string `json:"bio,omitempty"`
	Birthday    string `json:"birthday,omitempty"`
	AccountID   string `json:"accountId,omitempty"`
	AccountName string `json:"accountName,omitempty"`
	CanEdit     bool   `json:"canEdit"`
}

func (s *Server) personView(p people.Person, videos int, u *auth.User) personView {
	pv := personView{Name: p.Name, Videos: videos, Bio: p.Bio, Birthday: p.Birthday,
		AccountID: p.AccountID, AccountName: p.AccountName, CanEdit: p.EditableBy(u)}
	if p.Photo != "" {
		pv.Photo = fmt.Sprintf("/media/person/%s/photo?v=%d", url.PathEscape(p.Name), p.Updated.UnixMilli())
	}
	return pv
}

// listPeople: everyone tagged in a video, plus profiles not tagged yet,
// most-filmed first.
func (s *Server) listPeople(w http.ResponseWriter, r *http.Request, u *auth.User) {
	counts := map[string]int{}
	var names []string
	for _, f := range s.lib.Facets().People {
		counts[strings.ToLower(f.Value)] = f.Count
		names = append(names, f.Value)
	}
	for _, p := range s.people.All() {
		if _, tagged := counts[strings.ToLower(p.Name)]; !tagged {
			names = append(names, p.Name)
		}
	}
	out := make([]personView, len(names))
	for i, n := range names {
		out[i] = s.personView(s.people.Get(n), counts[strings.ToLower(n)], u)
	}
	slices.SortStableFunc(out, func(a, b personView) int {
		if a.Videos != b.Videos {
			return b.Videos - a.Videos
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	writeJSON(w, out)
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request, u *auth.User) {
	name := r.PathValue("name")
	_, n := s.lib.List(library.Query{Person: name, Limit: 1})
	writeJSON(w, s.personView(s.people.Get(name), n, u))
}

func (s *Server) setPersonProfile(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var pr people.Profile
	if !readJSON(w, r, &pr) {
		return
	}
	p, err := s.people.SetProfile(r.PathValue("name"), pr, u)
	s.writePerson(w, u, p, err)
}

func (s *Server) setPersonPhoto(w http.ResponseWriter, r *http.Request, u *auth.User) {
	p, err := s.people.SetPhoto(r.PathValue("name"), http.MaxBytesReader(w, r.Body, 25<<20), u)
	s.writePerson(w, u, p, err)
}

// linkPerson connects a person to a family account (admin).
func (s *Server) linkPerson(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct{ AccountID string }
	if !readJSON(w, r, &body) {
		return
	}
	accountName := ""
	if body.AccountID != "" {
		users := s.auth.Users()
		i := slices.IndexFunc(users, func(x auth.UserInfo) bool { return x.ID == body.AccountID })
		if i < 0 {
			writeErr(w, http.StatusBadRequest, "No such account.")
			return
		}
		accountName = users[i].Name
	}
	p, err := s.people.Link(r.PathValue("name"), body.AccountID, accountName, u)
	s.writePerson(w, u, p, err)
}

func (s *Server) writePerson(w http.ResponseWriter, u *auth.User, p people.Person, err error) {
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	_, n := s.lib.List(library.Query{Person: p.Name, Limit: 1})
	writeJSON(w, s.personView(p, n, u))
}

// personComments: the latest comments by the account linked to a person.
func (s *Server) personComments(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	type item struct {
		social.Comment
		VideoID    string `json:"videoId"`
		VideoTitle string `json:"videoTitle"`
	}
	out := []item{}
	p := s.people.Get(r.PathValue("name"))
	if p.AccountID != "" {
		all, _ := s.lib.List(library.Query{})
		for _, v := range all {
			for _, c := range s.social.Get(v.Dir()).Comments {
				if c.AuthorID == p.AccountID {
					out = append(out, item{c, v.ID, v.Title})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b item) int { return b.Created.Compare(a.Created) })
	writeJSON(w, out[:min(20, len(out))])
}

// personPhoto serves a profile photo (family only).
func (s *Server) personPhoto(w http.ResponseWriter, r *http.Request) {
	file := s.people.PhotoFile(s.people.Get(r.PathValue("name")))
	if s.currentUser(r) == nil || file == "" {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, file, "private, max-age=31536000, immutable")
}
