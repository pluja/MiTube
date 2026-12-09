package faces

import (
	"cmp"
	"log"
	"slices"
	"strings"
)

// Span is a stretch of a video, in seconds.
type Span struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// Appearance is when a confirmed person is on screen.
type Appearance struct {
	Name  string `json:"name"`
	Spans []Span `json:"spans"`
}

// Sightings closer than this are one stretch: a face looked away for a moment.
const sameStretch = 2 * every

// Appearances lists the people confirmed in a video, those on screen longest
// first.
func (s *Service) Appearances(id string) []Appearance {
	if !s.indexed(id) {
		s.sync() // each page view would otherwise walk the whole library
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	iv := s.idx.videos[id]
	if iv == nil {
		return nil
	}
	byName := map[string]*Appearance{}
	var cast []*Appearance
	for _, e := range iv.entries {
		if e.face.Person == "" {
			continue
		}
		a := byName[fold(e.face.Person)]
		if a == nil {
			a = &Appearance{Name: e.face.Person}
			byName[fold(e.face.Person)] = a
			cast = append(cast, a)
		}
		a.Spans = append(a.Spans, Span{e.face.From, e.face.To})
	}
	out := make([]Appearance, len(cast))
	for i, a := range cast {
		out[i] = Appearance{Name: a.Name, Spans: merged(a.Spans)}
	}
	slices.SortFunc(out, func(a, b Appearance) int {
		return cmp.Or(cmp.Compare(onScreen(b.Spans), onScreen(a.Spans)), strings.Compare(a.Name, b.Name))
	})
	return out
}

func (s *Service) indexed(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.idx.videos[id] != nil
}

func merged(spans []Span) []Span {
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Compare(a.From, b.From) })
	out := spans[:1]
	for _, span := range spans[1:] {
		last := &out[len(out)-1]
		if span.From-last.To > sameStretch {
			out = append(out, span)
			continue
		}
		last.To = max(last.To, span.To)
	}
	return out
}

func onScreen(spans []Span) float64 {
	total := 0.0
	for _, span := range spans {
		total += span.To - span.From
	}
	return total
}

// Likeness is a confirmed person's clearest face in one video.
type Likeness struct {
	Name    string
	Picture []byte  // JPEG; nil if it couldn't be cut out
	Seconds float64 // on screen
}

// Likenesses lists the people confirmed in a video, those on screen longest
// first, each with their clearest face in it.
func (s *Service) Likenesses(id string) []Likeness {
	cast := s.Appearances(id)
	s.mu.Lock()
	var dir string
	clearest := map[string]*entry{}
	if iv := s.idx.videos[id]; iv != nil {
		dir = iv.v.Dir()
		for _, e := range iv.entries {
			k := fold(e.face.Person)
			if best := clearest[k]; e.face.Person != "" && (best == nil || clearer(e, best)) {
				clearest[k] = e
			}
		}
	}
	n := make(map[string]int, len(clearest))
	for k, e := range clearest {
		n[k] = e.n
	}
	s.mu.Unlock()

	out := make([]Likeness, len(cast))
	for i, a := range cast {
		out[i] = Likeness{Name: a.Name, Seconds: onScreen(a.Spans)}
		pic, err := Thumb(dir, n[fold(a.Name)])
		if err != nil {
			log.Printf("faces: %s: %s's face: %v", id, a.Name, err)
			continue
		}
		out[i].Picture = pic
	}
	return out
}
