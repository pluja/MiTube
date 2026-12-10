package faces

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"testing"

	"mitube/internal/atomicfile"
	"mitube/internal/library"
)

// red: the fake service finds Ana in red frames, and no one in the others.
func red(frame image.Image) bool {
	r, g, b, _ := frame.At(frame.Bounds().Dx()/2, frame.Bounds().Dy()/2).RGBA()
	return r>>8 > 200 && g>>8 < 60 && b>>8 < 60
}

// filmRedBlueRed writes 30 seconds: red until 5, blue until 25, red again.
func filmRedBlueRed(t *testing.T, path string) {
	film(t, path, "-f", "lavfi", "-i", "color=red:size=320x240:duration=5", "-f", "lavfi", "-i", "color=blue:size=320x240:duration=20",
		"-f", "lavfi", "-i", "color=red:size=320x240:duration=5", "-filter_complex", "concat=n=3")
}

// Someone filmed at the start and at the end is on screen twice, not all
// along: a whole-video bar once marked people who weren't there.
func TestOnScreenAtTheStartAndTheEnd(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{"2001-01-01_party": nil}, nil)
	v, _ := lib.Get("2001-01-01_party")
	filmRedBlueRed(t, v.VideoFile())
	looked := 0
	api := immich(t, func(frame image.Image) []seen {
		looked++
		if red(frame) {
			return []seen{{who: 0, box: box{100, 40, 200, 160}}}
		}
		return nil
	})
	f, _, err := scan(context.Background(), api, v)
	if err != nil {
		t.Fatal(err)
	}
	// A solid colour is the same picture frame after frame: each is looked
	// at once, and whoever is in it stays on screen while it lasts.
	if looked != 3 {
		t.Errorf("looked at %d pictures, want 3", looked)
	}
	if len(f.Faces) != 1 || !slices.Equal(f.Faces[0].Spans, [][2]float64{{0, 5}, {25, 29}}) {
		t.Fatalf("faces: %+v", f.Faces)
	}

	s.sync()
	s.mu.Lock()
	s.idx.put(v, f, true)
	s.mu.Unlock()
	if _, err := s.Name([]Ref{{"2001-01-01_party", 0, f.Scan}}, "Ana"); err != nil {
		t.Fatal(err)
	}
	cast := s.Appearances("2001-01-01_party")
	if len(cast) != 1 || !slices.Equal(cast[0].Spans, []Span{{0, 5}, {25, 29}}) {
		t.Errorf("cast: %+v", cast)
	}
}

// Stretches end with the video, however long its last frame stands for.
func TestStretchesEndWithTheVideo(t *testing.T) {
	tr := &track{frames: map[int]bool{0: true, 1: true, 3: true, 7: true, 29: true}}
	if got := tr.stretches(58.53); !slices.Equal(got, [][2]float64{{0, 7}, {13, 15}, {57, 58.5}}) {
		t.Errorf("stretches: %v", got)
	}
	// A recorded length a little short of the picture's never turns a stretch around.
	late := &track{frames: map[int]bool{31: true}}
	if got := late.stretches(58.53); !slices.Equal(got, [][2]float64{{61, 61}}) {
		t.Errorf("stretch past the recorded length: %v", got)
	}
}

// A file from before the stretches were kept still draws each face from its
// first to its last sighting, and isn't scanned again by itself.
func TestOlderFilesKeepTheirBars(t *testing.T) {
	s, lib := newLibrary(t, map[string][]vector{"2001-01-01_old": nil}, nil)
	v, _ := lib.Get("2001-01-01_old")
	older := File{Version: 2, Model: "test", Faces: []Face{
		{From: 10, To: 50, Seen: 4, Side: 100, Vector: face(0, 0), Person: "Ana"},
		{From: 52, To: 54, Seen: 2, Side: 100, Vector: face(0, 0.1), Person: "Ana"},
	}}
	if err := atomicfile.WriteJSON(filepath.Join(v.Dir(), library.FacesFile), older, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := s.missing(false); len(got) != 0 {
		t.Errorf("queued again: %v", got)
	}
	cast := s.Appearances("2001-01-01_old")
	if len(cast) != 1 || !slices.Equal(cast[0].Spans, []Span{{10, 54}}) {
		t.Errorf("cast: %+v", cast)
	}
}
