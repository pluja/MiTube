package faces

import "cmp"

// Portrait is a person's clearest confirmed face, which stands in for a
// profile photo until someone uploads one.
type Portrait struct {
	Video string
	N     int
	Scan  string // of the video's faces: a picture's URL changes with it
}

// Portraits are found by name, whatever its case.
type Portraits map[string]Portrait

func (p Portraits) Of(name string) (Portrait, bool) {
	portrait, found := p[fold(name)]
	return portrait, found
}

func (s *Service) Portraits() Portraits {
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	portraits := make(Portraits, len(s.idx.known))
	for name, confirmed := range s.idx.known {
		best := confirmed[0]
		for _, candidate := range confirmed[1:] {
			if clearer(candidate, best) {
				best = candidate
			}
		}
		portraits[name] = Portrait{Video: best.video.v.ID, N: best.n, Scan: best.video.file.Scan}
	}
	return portraits
}

// clearer breaks ties by place, so the portrait doesn't change between runs.
func clearer(candidate, best *entry) bool {
	return cmp.Or(
		cmp.Compare(candidate.quality, best.quality),
		cmp.Compare(best.video.v.ID, candidate.video.v.ID),
		cmp.Compare(best.n, candidate.n),
	) > 0
}
