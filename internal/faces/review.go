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

// Ref points at one face: the video, its place in faces.json, and the scan
// that placed it there.
type Ref struct {
	Video string `json:"video"`
	N     int    `json:"n"`
	Scan  string `json:"scan"`
}

func (e *entry) ref() Ref { return Ref{e.video.v.ID, e.n, e.video.file.Scan} }

// current says whether r is a face of its video's latest scan.
func (x *index) current(r Ref) bool {
	iv := x.videos[r.Video]
	return iv != nil && iv.file.Scan == r.Scan && r.N >= 0 && r.N < len(iv.entries)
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
	// Like the person, but in videos filmed before their birthday: shown
	// only on asking, as a birthday or a date can be wrong.
	Early []Shown `json:"early,omitempty"`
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
	likes, early := map[string]map[*indexed]*entry{}, map[string]map[*indexed]*entry{}
	keep := func(by map[string]map[*indexed]*entry, name string, e *entry, score float64) {
		if by[name] == nil {
			by[name] = map[*indexed]*entry{}
		}
		if o := by[name][e.video]; o == nil || score > o.score {
			by[name][e.video] = e
		}
	}
	for e := range s.idx.open {
		if e.like != "" {
			keep(likes, e.like, e, e.score)
		}
		if e.early != "" {
			keep(early, e.early, e, e.earlyScore)
		}
	}
	for name, byVideo := range likes {
		g := makeGroup(slices.Collect(maps.Values(byVideo)), name, "")
		for _, e := range early[name] {
			if byVideo[e.video] == nil { // a face there is already offered as them
				g.Early = append(g.Early, e.shown(e.earlyScore))
			}
		}
		slices.SortFunc(g.Early, func(a, b Shown) int { return cmp.Compare(b.Score, a.Score) })
		g.Early = g.Early[:min(len(g.Early), perGroup)]
		groups = append(groups, g)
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
		gr := makeGroup(es, "", s.idx.guess(es))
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
	return Group{Key: fmt.Sprintf("%s/%s/%d", best.video.v.ID, best.video.file.Scan, best.n), Person: person, Guess: guess,
		Videos: len(videos), Faces: faces[:min(len(faces), perGroup)]}
}

func (e *entry) shown(score float64) Shown {
	v := e.video.v
	date := v.Date
	if v.DateGuessed {
		date = ""
	}
	return Shown{Ref: e.ref(), Title: v.Title, Date: date, At: e.face.At, Score: score}
}

// guess is the name typed on most of the group's videos, not yet given to
// another face there: families have often tagged people by hand.
func (x *index) guess(es []*entry) string {
	votes, videos := map[string]int{}, map[string]bool{}
	names := map[string]string{}
	for _, e := range es {
		iv := e.video
		if videos[iv.v.ID] {
			continue
		}
		videos[iv.v.ID] = true
		for _, p := range iv.v.People {
			if !namedIn(iv, p, nil) && !hasName(e.face.Not, p) && !x.unborn(iv, p) {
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
	return State{e.ref(), e.face.Person, slices.Clone(e.face.Not), e.face.Ignored}
}

func (e *entry) set(st State) {
	e.face.Person, e.face.Not, e.face.Ignored = st.Person, st.Not, st.Ignored
}

// change decides about each face (with its State in to, if given), brings
// each video's people in line, saves faces.json and updates the index. The
// videos are saved together: one by one, a large group waits minutes on
// some disks. A video whose people can't be updated is left as it was;
// it's the other videos' states that come back, for undo. If any face is
// gone, or was numbered by an older scan, nothing is decided: its number
// may be another face's now.
func (s *Service) change(refs []Ref, decide func(*Face, State), to ...State) ([]State, error) {
	for _, r := range refs {
		if !s.idx.current(r) {
			return nil, errGone
		}
	}
	byVideo := map[string][]int{}
	target := map[Ref]State{}
	for i, r := range refs {
		byVideo[r.Video] = append(byVideo[r.Video], r.N)
		if i < len(to) {
			target[r] = to[i]
		}
	}
	type decided struct {
		iv      *indexed
		changed []*entry
		olds    []State
		had     map[string]string // the names confirmed in it before
		added   []string          // to its people
		removed []string          // from its people
		file    File              // as saved before
	}
	var errs []error
	report := func(err error) { // once each: a full disk fails every video alike
		if !slices.ContainsFunc(errs, func(e error) bool { return e.Error() == err.Error() }) {
			errs = append(errs, err)
		}
	}
	undo := func(d *decided) {
		for i, e := range d.changed {
			s.idx.remove(e)
			e.set(d.olds[i])
		}
		for _, e := range d.changed {
			s.idx.insert(e)
		}
		s.idx.replaceOpen(d.iv, d.had)
	}
	videos := map[string]*decided{}
	for id, ns := range byVideo {
		iv := s.idx.videos[id]
		d := &decided{iv: iv, had: iv.names(), file: iv.file}
		d.file.Added = slices.Clone(iv.file.Added)
		for _, n := range ns {
			if e := iv.entries[n]; !slices.Contains(d.changed, e) {
				d.changed = append(d.changed, e)
				d.olds = append(d.olds, e.state())
			}
		}
		if len(d.changed) == 0 {
			continue
		}
		iv.edits++
		for _, e := range d.changed {
			s.idx.remove(e)
			decide(e.face, target[e.ref()])
		}
		for _, e := range d.changed { // only once all are decided: cannotBe looks at the others
			s.idx.insert(e)
		}
		videos[id] = d
	}

	updated, failed := s.lib.EditMetas(slices.Collect(maps.Keys(videos)), library.ByMiTube(), func(id string, m *library.Meta) error {
		d := videos[id]
		var err error
		d.added, d.removed, err = people(d.iv, d.had, m)
		return err
	})
	var saved []*decided
	var files []atomicfile.File
	for id, d := range videos {
		if err := failed[id]; err != nil {
			undo(d)
			report(err)
			continue
		}
		iv := d.iv
		iv.v = updated[id]
		now := iv.names()
		iv.file.Added = slices.DeleteFunc(iv.file.Added, func(n string) bool { _, still := now[fold(n)]; return !still })
		iv.file.Added = append(iv.file.Added, d.added...)
		b, err := atomicfile.JSON(iv.file)
		if err == nil {
			files = append(files, atomicfile.File{Path: filepath.Join(iv.v.Dir(), library.FacesFile), Data: b, Perm: 0o644})
			saved = append(saved, d)
			continue
		}
		iv.file = d.file
		undo(d)
		report(err)
	}
	// Faces that couldn't be saved go back to how they were, and so do the
	// people their decision changed, or meta.json and faces.json disagree.
	written, err := atomicfile.WriteAll(files)
	if err != nil {
		report(err)
		unsaved := map[string]*decided{}
		for _, d := range saved[written:] {
			d.iv.file = d.file
			undo(d)
			unsaved[d.iv.v.ID] = d
		}
		saved = saved[:written]
		updated, failed := s.lib.EditMetas(slices.Collect(maps.Keys(unsaved)), library.ByMiTube(), func(id string, m *library.Meta) error {
			d := unsaved[id]
			m.People = slices.DeleteFunc(m.People, func(p string) bool { return hasName(d.added, p) })
			for _, name := range d.removed {
				if !hasName(m.People, name) {
					m.People = append(m.People, name)
				}
			}
			return nil
		})
		for id, d := range unsaved {
			if err := failed[id]; err != nil {
				report(err)
				continue
			}
			d.iv.v = updated[id]
		}
	}

	var before []State
	named := map[string][]*entry{}
	var unnamed []string
	for _, d := range saved {
		before = append(before, d.olds...)
		for i, e := range d.changed {
			if d.olds[i].Person != "" {
				unnamed = append(unnamed, d.olds[i].Person)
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
	for _, d := range saved {
		s.idx.replaceOpen(d.iv, d.had)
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

// people adds the names newly on the video's faces to m's people, and
// takes off those no face has any more, if MiTube put them there.
func people(iv *indexed, had map[string]string, m *library.Meta) (added, removed []string, err error) {
	now := iv.names()
	for k, name := range had {
		if _, still := now[k]; !still && hasName(iv.file.Added, name) && hasName(m.People, name) {
			m.People = slices.DeleteFunc(m.People, func(p string) bool { return fold(p) == k })
			removed = append(removed, name)
		}
	}
	for k, name := range now {
		if _, before := had[k]; before || hasName(m.People, name) {
			continue
		}
		if len(m.People) >= library.MaxListed {
			return nil, nil, usererr.Error(fmt.Sprintf("%s already has %d people.", m.Title, library.MaxListed))
		}
		m.People = append(m.People, name)
		added = append(added, name)
	}
	return added, removed, nil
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
