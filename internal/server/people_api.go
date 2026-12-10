package server

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"mitube/internal/auth"
	"mitube/internal/faces"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/social"
)

type personView struct {
	Name   string `json:"name"`
	Videos int    `json:"videos"`          // they are in
	Filmed int    `json:"filmed"`          // they filmed or edited
	Photo  string `json:"photo,omitempty"` // URL
	// Photo is one of their faces in the videos: nobody has added a picture.
	PhotoFromFaces bool   `json:"photoFromFaces,omitempty"`
	Bio            string `json:"bio,omitempty"`
	Birthday       string `json:"birthday,omitempty"`
	AccountID      string `json:"accountId,omitempty"`
	AccountName    string `json:"accountName,omitempty"`
	CanEdit        bool   `json:"canEdit"`
}

func (s *Server) personView(p people.Person, videos, filmed int, u *auth.User, portraits faces.Portraits) personView {
	pv := personView{Name: p.Name, Videos: videos, Filmed: filmed, Bio: p.Bio, Birthday: p.Birthday,
		AccountID: p.AccountID, AccountName: p.AccountName, CanEdit: p.EditableBy(u)}
	portrait, hasPortrait := portraits.Of(p.Name)
	switch {
	case p.Photo != "":
		pv.Photo = fmt.Sprintf("/media/person/%s/photo?v=%d", url.PathEscape(p.Name), p.Updated.UnixMilli())
	case hasPortrait:
		pv.Photo = fmt.Sprintf("/media/person/%s/photo?v=%s-%s-%d", url.PathEscape(p.Name), url.QueryEscape(portrait.Video),
			url.QueryEscape(portrait.Scan), portrait.N)
		pv.PhotoFromFaces = true
	}
	return pv
}

// listPeople is everyone in a video, filmed one, or given a profile.
func (s *Server) listPeople(w http.ResponseWriter, r *http.Request, u *auth.User) {
	facets := s.lib.Facets(library.Query{})
	appearances, filmed := countByName(facets.People), countByName(facets.Authors)
	var names []string
	known := map[string]bool{}
	include := func(name string) {
		if key := strings.ToLower(name); !known[key] {
			known[key] = true
			names = append(names, name)
		}
	}
	for _, f := range slices.Concat(facets.People, facets.Authors) {
		include(f.Value)
	}
	for _, p := range s.people.All() {
		include(p.Name)
	}
	portraits := s.faces.Portraits()
	out := make([]personView, len(names))
	for i, name := range names {
		key := strings.ToLower(name)
		out[i] = s.personView(s.people.Get(name), appearances[key], filmed[key], u, portraits)
	}
	slices.SortStableFunc(out, func(a, b personView) int {
		return cmp.Or(cmp.Compare(b.Videos+b.Filmed, a.Videos+a.Filmed), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	writeJSON(w, out)
}

func countByName(facets []library.Facet) map[string]int {
	counts := map[string]int{}
	for _, f := range facets {
		counts[strings.ToLower(f.Value)] += f.Count
	}
	return counts
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request, u *auth.User) {
	s.writePerson(w, u, s.people.Get(r.PathValue("name")), nil)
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
	_, appearances := s.lib.List(library.Query{Person: p.Name, Limit: 1})
	_, filmed := s.lib.List(library.Query{Author: p.Name, Limit: 1})
	writeJSON(w, s.personView(p, appearances, filmed, u, s.faces.Portraits()))
}

func (s *Server) personComments(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	type item struct {
		social.Comment
		VideoID    string `json:"videoId"`
		VideoTitle string `json:"videoTitle"`
	}
	out := []item{}
	if p := s.people.Get(r.PathValue("name")); p.AccountID != "" {
		for _, c := range s.social.ByAuthor(p.AccountID, 20) {
			// A video's comments live in its folder, which is named after its ID.
			if v, ok := s.lib.Get(filepath.Base(c.Dir)); ok {
				out = append(out, item{c.Comment, v.ID, v.Title})
			}
		}
	}
	writeJSON(w, out)
}

// personPhoto is the picture someone added or, failing that, their clearest
// face in the videos.
func (s *Server) personPhoto(w http.ResponseWriter, r *http.Request) {
	if s.currentUser(r) == nil {
		http.NotFound(w, r)
		return
	}
	name := r.PathValue("name")
	if file := s.people.PhotoFile(s.people.Get(name)); file != "" {
		serveFile(w, r, file, "private, max-age=31536000, immutable")
		return
	}
	portrait, ok := s.faces.Portraits().Of(name)
	if _, found := s.lib.Get(portrait.Video); !ok || !found {
		http.NotFound(w, r)
		return
	}
	picture, err := s.faces.Picture(faces.Ref{Video: portrait.Video, N: portrait.N, Scan: portrait.Scan})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // the URL changes with the face
	w.Write(picture)
}
