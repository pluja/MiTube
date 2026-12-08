package faces

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"mitube/internal/atomicfile"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// Ref points at one face: the video and its place in faces.json.
type Ref struct {
	Video string `json:"video"`
	N     int    `json:"n"`
}

type Shown struct {
	Ref
	Title string  `json:"title"`
	Date  string  `json:"date"` // empty when it's only the file's age
	At    float64 `json:"at"`
	Score float64 `json:"score"` // likeness to the person, or to the group's clearest face
}

// Group is faces of, most likely, one person, to name at once.
type Group struct {
	Key    string  `json:"key"`              // its clearest face, to tell groups apart
	Person string  `json:"person,omitempty"` // whom they look like, among the named
	Guess  string  `json:"guess,omitempty"`  // a name typed on most of their videos
	Videos int     `json:"videos"`
	Faces  []Shown `json:"faces"`
}

const (
	maxGroups = 60
	perGroup  = 240 // faces: more is a lot to check at once; the rest come back after
	// A face seen in fewer frames, in only one video, is a passer-by.
	minSeenOnce = 3
)

// Review lists the groups to name: faces like someone already named first
// (quick to confirm), then the unnamed, those in the most videos first.
func (s *Service) Review() (groups []Group, more int) {
	s.sync()
	s.settle()
	s.mu.Lock()
	defer s.mu.Unlock()
	// One face per video, the likeliest: a person appears once in each.
	likes := map[string]map[*indexed]*entry{}
	for e := range s.idx.open {
		if e.like == "" {
			continue
		}
		if likes[e.like] == nil {
			likes[e.like] = map[*indexed]*entry{}
		}
		if o := likes[e.like][e.video]; o == nil || e.score > o.score {
			likes[e.like][e.video] = e
		}
	}
	for name, byVideo := range likes {
		groups = append(groups, makeGroup(slices.Collect(maps.Values(byVideo)), name, ""))
	}
	slices.SortFunc(groups, func(a, b Group) int {
		return cmp.Or(cmp.Compare(len(b.Faces), len(a.Faces)), strings.Compare(a.Person, b.Person))
	})
	var unnamed []Group
	for g := range s.idx.groups {
		es := make([]*entry, 0, len(g.members))
		seen := 0
		for e := range g.members {
			es = append(es, e)
			seen += e.face.Seen
		}
		gr := makeGroup(es, "", guess(es))
		if gr.Videos > 1 || seen >= minSeenOnce {
			unnamed = append(unnamed, gr)
		}
	}
	slices.SortFunc(unnamed, func(a, b Group) int {
		return cmp.Or(cmp.Compare(b.Videos, a.Videos), cmp.Compare(len(b.Faces), len(a.Faces)), strings.Compare(a.Key, b.Key))
	})
	groups = append(groups, unnamed...)
	if len(groups) > maxGroups {
		return groups[:maxGroups], len(groups) - maxGroups
	}
	return groups, 0
}

func makeGroup(es []*entry, person, guess string) Group {
	var best *entry
	for _, e := range es {
		if best == nil || e.quality > best.quality {
			best = e
		}
	}
	videos := map[string]bool{}
	faces := make([]Shown, 0, len(es))
	for _, e := range es {
		score := e.score
		if person == "" {
			score = e.likeness(best)
		}
		videos[e.video.v.ID] = true
		faces = append(faces, e.shown(score))
	}
	slices.SortFunc(faces, func(a, b Shown) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), strings.Compare(a.Video, b.Video), cmp.Compare(a.N, b.N))
	})
	return Group{Key: fmt.Sprintf("%s/%d", best.video.v.ID, best.n), Person: person, Guess: guess,
		Videos: len(videos), Faces: faces[:min(len(faces), perGroup)]}
}

func (e *entry) shown(score float64) Shown {
	v := e.video.v
	date := v.Date
	if v.DateGuessed {
		date = ""
	}
	return Shown{Ref: Ref{v.ID, e.n}, Title: v.Title, Date: date, At: e.face.At, Score: score}
}

// guess is the name typed on most of the group's videos, not yet given to
// another face there: families have often tagged people by hand.
func guess(es []*entry) string {
	votes, videos := map[string]int{}, map[string]bool{}
	names := map[string]string{}
	for _, e := range es {
		iv := e.video
		if videos[iv.v.ID] {
			continue
		}
		videos[iv.v.ID] = true
		for _, p := range iv.v.People {
			if !namedIn(iv, p, nil) && !hasName(e.face.Not, p) {
				votes[fold(p)]++
				names[fold(p)] = p
			}
		}
	}
	best, n := "", 0
	for k, c := range votes {
		if c > n || c == n && k < best {
			best, n = k, c
		}
	}
	if n == 0 || 2*n < len(videos) || len(videos) == 1 && len(votes) > 1 {
		return ""
	}
	return names[best]
}

// State is what's been decided about a face. Each decision returns the
// faces' states from before it, which Restore puts back: that's undo.
type State struct {
	Ref
	Person  string   `json:"person,omitempty"`
	Not     []string `json:"not,omitempty"`
	Ignored bool     `json:"ignored,omitempty"`
}

// Name confirms the faces as name, which joins each video's people.
func (s *Service) Name(refs []Ref, name string) ([]State, error) {
	name, err := library.CleanName(name)
	if err != nil {
		return nil, err
	}
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	name = s.spelling(name)
	return s.change(refs, func(f *Face, _ State) {
		f.Person, f.Ignored = name, false
		f.Not = slices.DeleteFunc(f.Not, func(n string) bool { return fold(n) == fold(name) })
	})
}

// Not records that the faces aren't name, so they're no longer suggested
// as that person.
func (s *Service) Not(refs []Ref, name string) ([]State, error) {
	name, err := library.CleanName(name)
	if err != nil {
		return nil, err
	}
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.change(refs, func(f *Face, _ State) {
		if fold(f.Person) == fold(name) {
			f.Person = ""
		}
		if !hasName(f.Not, name) {
			f.Not = append(f.Not, name)
		}
	})
}

// Ignore drops faces of strangers, and things that aren't faces.
func (s *Service) Ignore(refs []Ref) ([]State, error) {
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.change(refs, func(f *Face, _ State) { f.Person, f.Ignored = "", true })
}

// Restore puts faces back as they were. The client sends the states, so
// the names in them are cleaned like any others.
func (s *Service) Restore(states []State) error {
	tidy := make([]State, len(states))
	for i, st := range states {
		var err error
		if st.Person != "" {
			if st.Person, err = library.CleanName(st.Person); err != nil {
				return err
			}
		}
		st.Not = slices.Clone(st.Not)
		for j, n := range st.Not {
			if st.Not[j], err = library.CleanName(n); err != nil {
				return err
			}
		}
		tidy[i] = st
	}
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	refs := make([]Ref, len(tidy))
	for i, st := range tidy {
		refs[i] = st.Ref
	}
	_, err := s.change(refs, func(f *Face, st State) {
		f.Person, f.Not, f.Ignored = st.Person, st.Not, st.Ignored
	}, tidy...)
	return err
}

var errGone = usererr.Error("Some of these faces are gone: the video was scanned again or removed. Reload the page.")

func (e *entry) state() State {
	return State{Ref{e.video.v.ID, e.n}, e.face.Person, slices.Clone(e.face.Not), e.face.Ignored}
}

func (e *entry) set(st State) {
	e.face.Person, e.face.Not, e.face.Ignored = st.Person, st.Not, st.Ignored
}

// change decides about each face (with its State in to, if given), brings
// each video's people in line, saves faces.json and updates the index.
// A video whose people can't be updated is left as it was; it's the other
// videos' states that come back, for undo.
func (s *Service) change(refs []Ref, decide func(*Face, State), to ...State) ([]State, error) {
	byVideo := map[string][]int{}
	target := map[Ref]State{}
	for i, r := range refs {
		byVideo[r.Video] = append(byVideo[r.Video], r.N)
		if i < len(to) {
			target[r] = to[i]
		}
	}
	var before []State
	var errs []error
	touched := map[*indexed]map[string]string{} // with the names confirmed in it before
	named := map[string][]*entry{}
	var unnamed []string
	for id, ns := range byVideo {
		iv := s.idx.videos[id]
		if iv == nil {
			errs = append(errs, errGone)
			continue
		}
		var changed []*entry
		var olds []State
		for _, n := range ns {
			if n < 0 || n >= len(iv.entries) {
				errs = append(errs, errGone)
				continue
			}
			if e := iv.entries[n]; !slices.Contains(changed, e) {
				changed = append(changed, e)
				olds = append(olds, e.state())
			}
		}
		if len(changed) == 0 {
			continue
		}
		had := iv.names()
		for _, e := range changed {
			s.idx.remove(e)
			decide(e.face, target[Ref{id, e.n}])
		}
		for _, e := range changed { // only once all are decided: cannotBe looks at the others
			s.idx.insert(e)
		}
		if err := s.people(iv, had); err != nil {
			for i, e := range changed {
				s.idx.remove(e)
				e.set(olds[i])
			}
			for _, e := range changed {
				s.idx.insert(e)
			}
			s.idx.replaceOpen(iv, had)
			errs = append(errs, err)
			continue
		}
		if err := atomicfile.WriteJSON(filepath.Join(iv.v.Dir(), library.FacesFile), iv.file, 0o644); err != nil {
			errs = append(errs, err)
		}
		before = append(before, olds...)
		touched[iv] = had
		for i, e := range changed {
			if olds[i].Person != "" {
				unnamed = append(unnamed, olds[i].Person)
			}
			if e.face.Person != "" {
				named[e.face.Person] = append(named[e.face.Person], e)
			}
		}
	}
	for _, name := range unnamed {
		s.idx.forget(name)
	}
	for name, es := range named {
		s.idx.offer(name, es)
	}
	for iv, had := range touched {
		s.idx.replaceOpen(iv, had)
	}
	return before, errors.Join(errs...)
}

// names are those confirmed on the video's faces, folded.
func (iv *indexed) names() map[string]string {
	out := map[string]string{}
	for _, e := range iv.entries {
		if e.face.Person != "" {
			out[fold(e.face.Person)] = e.face.Person
		}
	}
	return out
}

// errSamePeople leaves meta.json unwritten: each write waits for the disk.
var errSamePeople = errors.New("people unchanged")

// people adds names newly on the video's faces to its people, and takes
// off those no face has any more, if MiTube put them there.
func (s *Service) people(iv *indexed, had map[string]string) error {
	now := iv.names()
	var added []string
	v, err := s.lib.UpdateMeta(iv.v.ID, func(m *library.Meta) error {
		listed := len(m.People)
		for k, name := range had {
			if _, still := now[k]; !still && hasName(iv.file.Added, name) {
				m.People = slices.DeleteFunc(m.People, func(p string) bool { return fold(p) == k })
			}
		}
		for k, name := range now {
			if _, before := had[k]; before || hasName(m.People, name) {
				continue
			}
			if len(m.People) >= library.MaxListed {
				return usererr.Error(fmt.Sprintf("%s already has %d people.", m.Title, library.MaxListed))
			}
			m.People = append(m.People, name)
			added = append(added, name)
		}
		if len(m.People) == listed && len(added) == 0 {
			return errSamePeople
		}
		return nil
	})
	switch {
	case errors.Is(err, errSamePeople):
	case err != nil:
		return err
	default:
		iv.v = v
	}
	iv.file.Added = slices.DeleteFunc(iv.file.Added, func(n string) bool { _, still := now[fold(n)]; return !still })
	iv.file.Added = append(iv.file.Added, added...)
	return nil
}

// spelling reuses how a name is already written: "maya" becomes "Maya".
func (s *Service) spelling(name string) string {
	if es := s.idx.known[fold(name)]; len(es) > 0 {
		return es[0].face.Person
	}
	for _, iv := range s.idx.videos {
		for _, p := range iv.v.People {
			if fold(p) == fold(name) {
				return p
			}
		}
	}
	return name
}

// VideoFace is a face as the video's own page shows it.
type VideoFace struct {
	Shown
	Person  string `json:"person,omitempty"`
	Like    string `json:"like,omitempty"` // suggested: someone named it looks like
	Ignored bool   `json:"ignored,omitempty"`
}

// VideoFaces lists a video's faces, clearest first; scanned is false until
// it has been looked at.
func (s *Service) VideoFaces(id string) (faces []VideoFace, scanned bool) {
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	iv := s.idx.videos[id]
	if iv == nil {
		return nil, false
	}
	es := slices.Clone(iv.entries)
	for _, e := range es {
		s.idx.settleFace(e)
	}
	slices.SortStableFunc(es, func(a, b *entry) int { return cmp.Compare(b.quality, a.quality) })
	for _, e := range es {
		faces = append(faces, VideoFace{
			Shown:  e.shown(e.score),
			Person: e.face.Person, Like: e.like, Ignored: e.face.Ignored,
		})
	}
	return faces, iv.scanned
}
