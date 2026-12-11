package server

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"maps"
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
	"mitube/internal/usererr"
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

// renamePerson changes a person's name everywhere: in their videos'
// people and authors (as the admin's change, in each video's history), on
// their faces, and on their profile. Onto someone else's name, it merges
// the two, which the request must say. Each step does only what's left, so
// after a failure part way, trying again finishes the job.
func (s *Server) renamePerson(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct {
		To    string `json:"to"`
		Merge bool   `json:"merge"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	from, err := library.CleanName(r.PathValue("name"))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	to, err := library.CleanName(body.To)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if to == from && s.writtenOnlyAs(to) {
		writeErr(w, http.StatusBadRequest, "That's their name already.")
		return
	}
	if !s.isSomeone(from) {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("No one is called %s.", from))
		return
	}
	merging := !strings.EqualFold(from, to) && s.isSomeone(to)
	if merging {
		to = s.spelling(to)
	}
	if merging && !body.Merge {
		writeErr(w, http.StatusConflict, fmt.Sprintf("%s is already someone. To make them one person, merge %s into %s.", to, from, to))
		return
	}

	p, unfinished, reason := s.renameEverywhere(from, to, u)
	if len(unfinished) == 0 && !strings.EqualFold(from, to) && s.isSomeone(from) {
		// Given the old name meanwhile, on a face, a video or a profile.
		p, unfinished, reason = s.renameEverywhere(from, to, u)
		if len(unfinished) == 0 {
			unfinished = s.namedIn(from)
		}
	}
	s.live.LibraryChanged()
	if len(unfinished) > 0 {
		doing := fmt.Sprintf("Renaming %s", from)
		if merging {
			doing = fmt.Sprintf("Merging %s into %s", from, to)
		}
		writeErr(w, http.StatusInternalServerError, fmt.Sprintf("%s stopped part way: %s still have the old name. %s",
			doing, strings.Join(unfinished, ", "), cmp.Or(reason, "Try again to finish.")))
		return
	}
	s.writePerson(w, u, p, nil)
}

// renameEverywhere renames from to on faces, videos and the profile. It
// says what still has the old name if a step fails, and why the first
// video that did failed, if that's written for people.
func (s *Server) renameEverywhere(from, to string, u *auth.User) (p people.Person, unfinished []string, reason string) {
	// Faces first: they tell the names typed into a video's people from
	// those MiTube added by the people as they were. A video whose faces
	// keep the old name keeps its people too, for when it's tried again.
	failedFaces := s.faces.RenamePerson(from, to)
	if len(failedFaces) > 0 {
		unfinished = append(unfinished, fmt.Sprintf("their faces in %d of the videos", len(failedFaces)))
	}
	reason = s.whyFailed(fmt.Sprintf("renaming %s to %s on their faces", from, to), failedFaces)
	videos := slices.DeleteFunc(s.lib.WithName(from), func(id string) bool {
		_, facesFailed := failedFaces[id]
		return facesFailed
	})
	changed, failed := s.lib.RenamePerson(videos, from, to, library.ByPerson(u.ID, u.Name))
	if len(failed) > 0 {
		unfinished = append(unfinished, fmt.Sprintf("%d of %d videos", len(failed), len(failed)+len(changed)))
	}
	reason = cmp.Or(reason, s.whyFailed(fmt.Sprintf("renaming %s to %s", from, to), failed))
	p, err := s.people.Rename(from, to, u)
	if err != nil {
		log.Printf("server: renaming %s's profile to %s: %v", from, to, err)
		unfinished = append(unfinished, "their profile")
	}
	return p, unfinished, reason
}

// whyFailed logs why each video failed, and answers why the first did, if
// that's written for people.
func (s *Server) whyFailed(doing string, failed map[string]error) (reason string) {
	for _, id := range slices.Sorted(maps.Keys(failed)) {
		log.Printf("server: %s in %s: %v", doing, id, failed[id])
		var meant usererr.Error
		if v, ok := s.lib.Find(id); ok && reason == "" && errors.As(failed[id], &meant) {
			reason = fmt.Sprintf("%q: %s", v.Title, meant)
		}
	}
	return reason
}

// isSomeone: the name is on a video, a profile or a face.
func (s *Server) isSomeone(name string) bool {
	return len(s.lib.WithName(name)) > 0 || s.people.Has(name) || s.faces.Mentions(name)
}

// namedIn says what has the name: videos, faces or a profile.
func (s *Server) namedIn(name string) []string {
	var out []string
	if len(s.lib.WithName(name)) > 0 {
		out = append(out, "some videos")
	}
	if s.faces.Mentions(name) {
		out = append(out, "their faces")
	}
	if s.people.Has(name) {
		out = append(out, "their profile")
	}
	return out
}

// spelling is how name is written already, as names are compared whatever
// their case: on their profile or, failing that, on most videos.
func (s *Server) spelling(name string) string {
	if s.people.Has(name) {
		return s.people.Get(name).Name
	}
	count := s.spellings(name)
	best := ""
	for _, written := range slices.Sorted(maps.Keys(count)) {
		if count[written] > count[best] {
			best = written
		}
	}
	return cmp.Or(best, name)
}

// writtenOnlyAs: their profile and videos write name just so, capitals and
// all, so renaming them to it would change nothing.
func (s *Server) writtenOnlyAs(name string) bool {
	if s.people.Has(name) && s.people.Get(name).Name != name {
		return false
	}
	for written := range s.spellings(name) {
		if written != name {
			return false
		}
	}
	return true
}

// spellings counts how often the videos write name each way, in their
// people and who filmed them.
func (s *Server) spellings(name string) map[string]int {
	count := map[string]int{}
	for _, id := range s.lib.WithName(name) {
		v, ok := s.lib.Find(id)
		if !ok {
			continue
		}
		for _, written := range slices.Concat(v.People, v.Authors) {
			if strings.EqualFold(written, name) {
				count[written]++
			}
		}
	}
	return count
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
