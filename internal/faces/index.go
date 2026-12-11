package faces

import (
	"cmp"
	"slices"
	"strings"

	"mitube/internal/library"
)

const (
	// Across videos (other years, cameras, light) the same person scores
	// lower than within one; 0.45 kept every same-person pair on real tapes
	// and phones, and the review shows the doubtful ones last.
	likeMin  = 0.45 // to suggest someone already named
	groupMin = 0.45 // to gather unnamed faces
	groupBy  = 4    // the clearest faces of a group, which newcomers are compared with
	perName  = 200  // named faces a newcomer is compared with, spread over the years
)

type index struct {
	videos map[string]*indexed // by video ID
	known  map[string][]*entry // confirmed faces, by folded name
	// Faces neither named nor ignored. Matching each against the others is
	// what costs, so a face waits in pending until someone looks at the
	// review; open holds those already matched.
	pending map[*entry]bool
	open    map[*entry]bool
	groups  map[*group]bool   // of open faces like no one named
	born    map[string]string // birthdays, by folded name
}

type indexed struct {
	v          library.Video
	file       File
	scanned    bool
	unreadable bool // faces.json is there but can't be read: it's left as it is
	entries    []*entry
	// Counts the decisions taken on its faces in place, so work done
	// without the lock can tell it decided about meanwhile.
	edits int
}

type entry struct {
	video   *indexed
	n       int
	face    *Face // in video.file, where decisions are saved
	quality float64
	// While open, the named person it looks most like, or else the group it
	// joined.
	like  string
	score float64
	group *group
	// The named person it looks most like among those born after it was
	// filmed: not suggested, but shown on asking, as a date can be wrong.
	early      string
	earlyScore float64
}

// A group holds one face per video at most: two faces the scan kept apart
// in one video are two people, however alike (siblings in matching pyjamas).
type group struct {
	members map[*entry]bool
	videos  map[*indexed]bool
	best    []*entry
}

func newIndex() *index {
	return &index{videos: map[string]*indexed{}, known: map[string][]*entry{}, pending: map[*entry]bool{},
		open: map[*entry]bool{}, groups: map[*group]bool{}, born: map[string]string{}}
}

func fold(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func hasName(names []string, name string) bool { return library.ContainsFold(names, name) }

// namedIn: a face in the video other than except is confirmed as name.
func namedIn(iv *indexed, name string, except *entry) bool {
	return slices.ContainsFunc(iv.entries, func(o *entry) bool { return o != except && o.face.Person != "" && fold(o.face.Person) == fold(name) })
}

func (x *index) put(v library.Video, f File, scanned bool) {
	x.drop(v.ID)
	iv := &indexed{v: v, file: f, scanned: scanned}
	x.videos[v.ID] = iv
	for i := range iv.file.Faces {
		face := &iv.file.Faces[i]
		iv.entries = append(iv.entries, &entry{video: iv, n: i, face: face, quality: float64(face.Seen) * float64(face.Side)})
	}
	for _, e := range iv.entries { // only once all are there: cannotBe looks at the others
		x.add(e)
	}
}

// putUnreadable adds a video whose faces.json can't be read: scanned, as
// far as anyone knows, but without faces.
func (x *index) putUnreadable(v library.Video) {
	x.put(v, File{}, true)
	x.videos[v.ID].unreadable = true
}

func (x *index) drop(id string) {
	iv := x.videos[id]
	if iv == nil {
		return
	}
	delete(x.videos, id)
	for _, e := range iv.entries {
		x.remove(e)
	}
	for _, e := range iv.entries {
		if e.face.Person != "" {
			x.forget(e.face.Person)
		}
	}
}

// insert puts a face where its decisions say: among a person's, hidden, or
// waiting to be matched.
func (x *index) insert(e *entry) {
	switch {
	case e.face.Person != "":
		x.known[fold(e.face.Person)] = append(x.known[fold(e.face.Person)], e)
	case e.face.Ignored:
	default:
		x.pending[e] = true
	}
}

// settle matches up to limit waiting faces, and says whether none are left.
func (x *index) settle(limit int) (done bool) {
	for e := range x.pending {
		if limit == 0 {
			return false
		}
		x.settleFace(e)
		limit--
	}
	return true
}

func (x *index) settleFace(e *entry) {
	if !x.pending[e] {
		return
	}
	delete(x.pending, e)
	x.open[e] = true
	x.place(e)
}

func (x *index) add(e *entry) {
	x.insert(e)
	if e.face.Person != "" {
		x.offer(e.face.Person, []*entry{e})
	}
}

func (x *index) remove(e *entry) {
	if e.face.Person != "" {
		k := fold(e.face.Person)
		x.known[k] = slices.DeleteFunc(x.known[k], func(o *entry) bool { return o == e })
		if len(x.known[k]) == 0 {
			delete(x.known, k)
		}
	}
	x.leave(e)
	e.like, e.score, e.early, e.earlyScore = "", 0, "", 0
	delete(x.open, e)
	delete(x.pending, e)
}

// place finds an open face its best match: someone named, or a group.
func (x *index) place(e *entry) {
	e.like, e.score, e.early, e.earlyScore = "", 0, "", 0
	for k, faces := range x.known {
		if e.ruledOut(k) {
			continue
		}
		unborn := x.unborn(e.video, k)
		step := len(faces)/perName + 1
		for i := 0; i < len(faces); i += step {
			e.consider(faces[i], unborn)
		}
	}
	if e.like != "" {
		return
	}
	var join *group
	best := groupMin
	for g := range x.groups {
		if g.videos[e.video] {
			continue
		}
		for _, o := range g.best {
			if s := e.likeness(o); s >= best {
				join, best = g, s
			}
		}
	}
	if join == nil {
		join = &group{members: map[*entry]bool{}, videos: map[*indexed]bool{}}
		x.groups[join] = true
	}
	join.members[e] = true
	join.videos[e.video] = true
	e.group = join
	join.best = append(join.best, e)
	join.keepBest()
}

func (g *group) keepBest() {
	slices.SortFunc(g.best, func(a, b *entry) int { return cmp.Compare(b.quality, a.quality) })
	g.best = g.best[:min(len(g.best), groupBy)]
}

func (x *index) leave(e *entry) {
	g := e.group
	if g == nil {
		return
	}
	e.group = nil
	delete(g.members, e)
	delete(g.videos, e.video)
	if len(g.members) == 0 {
		delete(x.groups, g)
		return
	}
	if slices.Contains(g.best, e) {
		g.best = g.best[:0]
		for m := range g.members {
			g.best = append(g.best, m)
		}
		g.keepBest()
	}
}

// replaceOpen sorts a video's open faces again after the names confirmed
// in it changed from had: who each can be depends on them. A name added
// only rules a face out, so only those suggested as it move; a name taken
// off may suit any of them. Placing is what costs, against every group.
func (x *index) replaceOpen(iv *indexed, had map[string]string) {
	now, freed := iv.names(), false
	for k := range had {
		if _, still := now[k]; !still {
			freed = true
		}
	}
	for _, e := range iv.entries {
		if x.open[e] && (freed || e.like != "" && e.ruledOut(e.like) || e.early != "" && e.ruledOut(e.early)) {
			x.leave(e)
			x.place(e)
		}
	}
}

// offer shows newly named faces to the open ones, which may now look like
// that person.
func (x *index) offer(name string, named []*entry) {
	for e := range x.open {
		if e.ruledOut(name) {
			continue
		}
		unborn := x.unborn(e.video, name)
		for _, n := range named {
			if e.consider(n, unborn) {
				x.leave(e)
			}
		}
	}
}

// consider records named as whom the open face looks most like, if it
// does, or kept apart if the face's video is from before they were born.
// It says whether that's now its suggestion.
func (e *entry) consider(named *entry, unborn bool) bool {
	s := e.likeness(named)
	switch {
	case s < likeMin:
	case unborn:
		if s > e.earlyScore {
			e.early, e.earlyScore = named.face.Person, s
		}
	case s > e.score:
		e.like, e.score = named.face.Person, s
		return true
	}
	return false
}

// forget re-places open faces that were suggested as name, after one of
// that person's faces was unnamed.
func (x *index) forget(name string) {
	for e := range x.open {
		if fold(e.like) == fold(name) || fold(e.early) == fold(name) {
			x.leave(e)
			x.place(e)
		}
	}
}

// setBirthdays sorts again the open faces whose suggestions a changed
// birthday moves: those suggested as the person, and those it now allows.
func (x *index) setBirthdays(byName map[string]string) {
	born := map[string]string{}
	for name, day := range byName {
		born[fold(name)] = day
	}
	var changed []string
	for k := range born {
		if x.born[k] != born[k] {
			changed = append(changed, k)
		}
	}
	for k := range x.born {
		if _, still := born[k]; !still {
			changed = append(changed, k)
		}
	}
	x.born = born
	for _, k := range changed {
		if faces := x.known[k]; len(faces) > 0 {
			x.forget(k)
			step := len(faces)/perName + 1
			var sample []*entry
			for i := 0; i < len(faces); i += step {
				sample = append(sample, faces[i])
			}
			x.offer(faces[0].face.Person, sample)
		}
	}
}

// ruledOut: someone said it isn't them, or they're another face in the video.
func (e *entry) ruledOut(name string) bool {
	return hasName(e.face.Not, name) || namedIn(e.video, name, e)
}

// unborn: all of the video was filmed before name was born. A guessed
// date, the file's age, is later than the filming, so it says nothing.
func (x *index) unborn(iv *indexed, name string) bool {
	born := x.born[fold(name)]
	last := library.LastDay(iv.v.Date)
	return born != "" && last != "" && !iv.v.DateGuessed && last < born
}

// likeness is 0 between faces scanned with different models: their
// signatures mean different things.
func (e *entry) likeness(o *entry) float64 {
	if e.video.file.Model != o.video.file.Model {
		return 0
	}
	return similarity(e.face.Vector, o.face.Vector)
}
