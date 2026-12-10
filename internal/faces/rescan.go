package faces

import (
	"cmp"
	"context"
	"errors"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"

	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// Rescanned is how a scan of a video went.
type Rescanned struct {
	Faces int `json:"faces"` // found
	// Faces someone named that the scan didn't find again. They are kept as
	// they were, but are worth a look: the scan may have found them as
	// another face.
	Missed []NamedFace `json:"missed,omitempty"`
}

// NamedFace is a face and who someone said it is.
type NamedFace struct {
	Ref
	Name string `json:"name"`
}

// RequestRescan queues the videos for Rescan, and says how many it queued.
// Each video's Rescanned is the result in its Status.
func (s *Service) RequestRescan(ctx context.Context, ids []string) (int, error) {
	if !s.Enabled() {
		return 0, usererr.Error("No face recognition service is set up.")
	}
	if err := s.Ping(ctx); err != nil {
		return 0, err
	}
	return s.queue(ids), nil
}

// Status is how a queued scan of the video is going.
func (s *Service) Status(id string) *jobs.Status { return s.jobs.Status(id) }

// Rescan looks for the faces in a video, replacing those found before. Each
// face found takes over what was decided about the same face before: the
// same person, on screen at the same time. A face someone decided about
// that isn't found again is kept as it was, picture and all, so nothing
// they did is lost. The video is scanned with the model it was scanned
// with before: faces from different models can't be matched.
func (s *Service) Rescan(id string) (Rescanned, error) {
	s.sync()
	s.forgetDeleted(id)
	if err := s.rereadUnreadable(id); err != nil {
		return Rescanned{}, err
	}
	v, model, ok := s.indexedVideo(id)
	if !ok {
		return Rescanned{}, library.ErrNotFound
	}
	api := s.api
	if model != "" {
		api.Model = model
	}
	fresh, thumbs, err := scan(context.Background(), api, v)
	if err != nil {
		if !errors.Is(err, errService) {
			s.mu.Lock()
			s.damaged[id] = true
			s.mu.Unlock()
		}
		return Rescanned{}, err
	}
	// The pictures are made without the lock, so the faces may be decided
	// about meanwhile; then it's planned again.
	for {
		iv, dir, kept, ok := s.plan(id, fresh)
		if !ok {
			return Rescanned{}, library.ErrNotFound
		}
		picture, err := pictureWith(dir, thumbs, kept)
		if err != nil {
			return Rescanned{}, err
		}
		if result, done, err := s.commit(id, iv, fresh, kept, picture); done {
			return result, err
		}
	}
}

// forgetDeleted forgets a video's faces if someone deleted its faces.json,
// to scan it afresh: the index only reads the files of videos new to it.
func (s *Service) forgetDeleted(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	iv := s.idx.videos[id]
	if iv == nil || !iv.scanned {
		return
	}
	if _, err := os.Stat(filepath.Join(iv.v.Dir(), library.FacesFile)); errors.Is(err, os.ErrNotExist) {
		s.idx.put(iv.v, File{}, false)
	}
}

// rereadUnreadable reads again a faces.json that couldn't be read, as
// someone may have mended it since, and fails if it still can't be.
func (s *Service) rereadUnreadable(id string) error {
	s.mu.Lock()
	iv := s.idx.videos[id]
	if iv == nil || !iv.unreadable {
		s.mu.Unlock()
		return nil
	}
	dir := iv.v.Dir()
	s.mu.Unlock()
	f, err := readFile(dir)
	if err != nil {
		return unreadableError(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idx.videos[id] == iv {
		s.idx.put(iv.v, f, true)
	}
	return nil
}

// indexedVideo is the video and the model its faces were found with.
func (s *Service) indexedVideo(id string) (v library.Video, model string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	iv := s.idx.videos[id]
	if iv == nil {
		return library.Video{}, "", false
	}
	return iv.v, iv.file.Model, true
}

// plan says which faces from before the scan are kept, as decided now.
func (s *Service) plan(id string, fresh File) (iv *indexed, dir string, kept []int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	iv = s.idx.videos[id]
	if iv == nil {
		return nil, "", nil, false
	}
	_, kept = carryOver(iv.file, fresh)
	return iv, iv.v.Dir(), kept, true
}

// commit saves the scan as planned, unless the video was scanned or moved
// since, or its faces were decided about in a way that keeps others.
func (s *Service) commit(id string, planned *indexed, fresh File, kept []int, picture []byte) (result Rescanned, done bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	iv := s.idx.videos[id]
	if iv != planned {
		return Rescanned{}, false, nil
	}
	next, nowKept := carryOver(iv.file, fresh)
	if !slices.Equal(nowKept, kept) {
		return Rescanned{}, false, nil
	}
	if err := save(iv.v.Dir(), next, picture); err != nil {
		return Rescanned{}, true, err
	}
	delete(s.damaged, id)
	s.idx.put(iv.v, next, true)
	result = Rescanned{Faces: len(fresh.Faces)}
	for n := len(fresh.Faces); n < len(next.Faces); n++ {
		if name := next.Faces[n].Person; name != "" {
			result.Missed = append(result.Missed, NamedFace{Ref{id, n, next.Scan}, name})
		}
	}
	return result, true, nil
}

// pictureWith is faces.jpg for the faces found and, after them, those kept
// from before, cut from the old one. A kept face whose picture can't be
// cut out (faces.jpg gone or damaged) gets a blank one, or the video could
// never be scanned again without losing its decisions.
func pictureWith(dir string, thumbs []*image.RGBA, kept []int) ([]byte, error) {
	all := slices.Clone(thumbs)
	for _, n := range kept {
		face, err := cutOut(dir, n)
		if err != nil {
			log.Printf("faces: %s: face %d kept from before gets a blank picture: %v", dir, n, err)
			face = image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide))
		}
		all = append(all, face)
	}
	return encodePicture(grid(all))
}

// carryOver gives each face of a new scan, made with old's model, what was
// decided about the same face in old. Faces of old decided about that no
// new face took over follow the new ones as they were; kept lists them by
// their place in old.
func carryOver(old, fresh File) (next File, kept []int) {
	next = File{Version: fresh.Version, Model: fresh.Model, Scan: fresh.Scan, Faces: slices.Clone(fresh.Faces), Added: slices.Clone(old.Added)}
	pairs := sameFaces(old.Faces, next.Faces)
	took := make([]bool, len(next.Faces))
	taken := make([]bool, len(old.Faces))
	// Likeliest first, each face in one pair at most. An undecided face has
	// nothing to give, and taking a new face would leave a decided one to
	// give its decision to the next likeliest: someone else on screen.
	for _, p := range pairs {
		if took[p.new] || taken[p.old] || !old.Faces[p.old].decided() {
			continue
		}
		o, f := &old.Faces[p.old], &next.Faces[p.new]
		f.Person, f.Not, f.Ignored = o.Person, slices.Clone(o.Not), o.Ignored
		took[p.new], taken[p.old] = true, true
	}
	// The old scan may have found someone as two faces that the new one
	// joined: both decided alike, both taken over.
	for _, p := range pairs {
		if sameDecisions(&old.Faces[p.old], &next.Faces[p.new]) {
			taken[p.old] = true
		}
	}
	for j, o := range old.Faces {
		if !taken[j] && o.decided() {
			o.Not = slices.Clone(o.Not)
			next.Faces = append(next.Faces, o)
			kept = append(kept, j)
		}
	}
	return next, kept
}

type facePair struct {
	old, new int
	likeness float64
}

// sameFaces pairs each new face with the old ones of the same person seen
// while it's on screen, likeliest first.
func sameFaces(old, fresh []Face) []facePair {
	var pairs []facePair
	for i := range fresh {
		on := fresh[i].stretches()
		for j := range old {
			o := &old[j]
			during := slices.ContainsFunc(on, func(span Span) bool { return span.From <= o.To && o.From <= span.To })
			if s := similarity(o.Vector, fresh[i].Vector); s >= sameInVideo && during {
				pairs = append(pairs, facePair{j, i, s})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b facePair) int { return cmp.Compare(b.likeness, a.likeness) })
	return pairs
}

func (f *Face) decided() bool {
	return f.Person != "" || len(f.Not) > 0 || f.Ignored
}

func sameDecisions(a, b *Face) bool {
	return a.Person == b.Person && a.Ignored == b.Ignored && slices.Equal(a.Not, b.Not)
}
