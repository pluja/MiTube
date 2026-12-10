package faces

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mitube/internal/library"
)

// colored is a face's picture all in one colour, to tell pictures apart.
func colored(c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	return img
}

func colorOf(t *testing.T, dir string, n int) string {
	t.Helper()
	b, err := Thumb(dir, n)
	if err != nil {
		t.Fatalf("face %d's picture: %v", n, err)
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	r, g, bl, _ := img.At(thumbSide/2, thumbSide/2).RGBA()
	near := func(x uint32) uint32 { return (x>>8 + 32) / 64 * 64 } // JPEG shifts colours a little
	return fmt.Sprint(near(r), near(g), near(bl))
}

// A rescan keeps everything decided about the faces: names, "not them",
// hidden strangers and the names MiTube put on the video. A named face it
// doesn't find again is kept, picture and all, and reported.
func TestRescanKeepsDecisions(t *testing.T) {
	const id = "2001-01-01_party"
	s, lib := newLibrary(t, map[string][]vector{id: nil}, map[string][]string{id: {"Ana", "Dan", "Eve"}})
	v, _ := lib.Get(id)
	filmRedBlueRed(t, v.VideoFile())
	// Ana and Ben are in the red, a stranger in the blue.
	s.api = immich(t, func(frame image.Image) []seen {
		if red(frame) {
			return []seen{{who: 0, box: box{20, 40, 120, 160}}, {who: 1, box: box{180, 40, 280, 160}}}
		}
		return []seen{{who: 2, box: box{100, 40, 200, 160}}}
	})
	old := File{Version: 2, Model: "test", Added: []string{"Ana"}, Faces: []Face{
		{From: 0, To: 28, Seen: 9, Side: 100, Vector: signature(0), Person: "Ana"},
		{From: 0, To: 28, Seen: 9, Side: 100, Vector: signature(1), Not: []string{"Ana"}},
		{From: 6, To: 24, Seen: 9, Side: 100, Vector: signature(2), Ignored: true},
		{From: 0, To: 28, Seen: 9, Side: 100, Vector: signature(3), Person: "Dan"},  // not found again
		{From: 40, To: 50, Seen: 9, Side: 100, Vector: signature(0), Person: "Eve"}, // like Ana, but not then
		{From: 0, To: 10, Seen: 9, Side: 100, Vector: signature(4)},                 // undecided: let go
	}}
	pictures := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255}, {0, 255, 255, 255}, {255, 0, 255, 255}}
	var cells []*image.RGBA
	for _, c := range pictures {
		cells = append(cells, colored(c))
	}
	picture, err := encodePicture(grid(cells))
	if err != nil {
		t.Fatal(err)
	}
	if err := save(v.Dir(), old, picture); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // the decoded pictures are shared by every test
		decoded.Lock()
		defer decoded.Unlock()
		forgetDecoded(filepath.Join(v.Dir(), library.FacesImage))
	})
	dan, eve := colorOf(t, v.Dir(), 3), colorOf(t, v.Dir(), 4)

	if n, err := s.RequestRescan(context.Background(), []string{id}); n != 1 || err != nil {
		t.Fatalf("queued %d: %v", n, err)
	}
	s.jobs.Wait()
	st := s.Status(id)
	if st == nil || st.State != "done" {
		t.Fatalf("status: %+v", st)
	}
	b, _ := os.ReadFile(filepath.Join(v.Dir(), library.FacesFile))
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != version || f.Scan == "" || len(f.Faces) != 5 || !slices.Equal(f.Added, []string{"Ana"}) {
		t.Fatalf("faces.json: %s", b)
	}
	want := Rescanned{Faces: 3, Missed: []NamedFace{{Ref{id, 3, f.Scan}, "Dan"}, {Ref{id, 4, f.Scan}, "Eve"}}}
	if got, _ := st.Result.(Rescanned); got.Faces != want.Faces || !slices.Equal(got.Missed, want.Missed) {
		t.Errorf("result: %+v, want %+v", st.Result, want)
	}
	for n, check := range []struct {
		ok   bool
		want string
	}{
		{f.Faces[0].Person == "Ana" && slices.Equal(f.Faces[0].Spans, [][2]float64{{0, 5}, {25, 29}}), "Ana, at the start and the end"},
		{f.Faces[1].Person == "" && slices.Equal(f.Faces[1].Not, []string{"Ana"}), "not Ana"},
		{f.Faces[2].Ignored && slices.Equal(f.Faces[2].Spans, [][2]float64{{5, 25}}), "hidden, in the middle"},
		{f.Faces[3].Person == "Dan" && f.Faces[3].To == 28, "Dan, as he was"},
		{f.Faces[4].Person == "Eve" && f.Faces[4].From == 40, "Eve, as she was"},
	} {
		if !check.ok {
			t.Errorf("face %d: %+v, want %s", n, f.Faces[n], check.want)
		}
	}
	if got := colorOf(t, v.Dir(), 3); got != dan {
		t.Errorf("Dan's picture is %s, was %s", got, dan)
	}
	if got := colorOf(t, v.Dir(), 4); got != eve {
		t.Errorf("Eve's picture is %s, was %s", got, eve)
	}

	if o := s.Overview(); o.Faces != 5 || o.Named != 3 {
		t.Errorf("overview: %+v", o)
	}
	cast := s.Appearances(id)
	if len(cast) != 3 || cast[2].Name != "Ana" || !slices.Equal(cast[2].Spans, []Span{{0, 5}, {25, 29}}) {
		t.Errorf("cast: %+v", cast)
	}
	if v, _ := lib.Get(id); !slices.Equal(v.People, []string{"Ana", "Dan", "Eve"}) {
		t.Errorf("people: %v", v.People)
	}
}

// likeAna is someone else who looks like signature(0), Ana, at 0.8.
func likeAna() vector {
	v := signature(0)
	v[0], v[1] = 0.8, 0.6
	return v
}

// What was decided about a face goes to one new face at most, the likeliest:
// two people alike, on screen together, aren't both given one's name.
func TestCarryOverGoesToOneFace(t *testing.T) {
	old := File{Model: "test", Faces: []Face{{From: 0, To: 10, Vector: signature(0), Person: "Ana"}}}
	fresh := File{Model: "test", Faces: []Face{
		{Spans: [][2]float64{{0, 11}}, Vector: likeAna()},
		{Spans: [][2]float64{{0, 11}}, Vector: signature(0)},
	}}
	next, kept := carryOver(old, fresh)
	if len(next.Faces) != 2 || next.Faces[0].Person != "" || next.Faces[1].Person != "Ana" || len(kept) != 0 {
		t.Errorf("faces: %+v, kept %v", next.Faces, kept)
	}
}

// Someone the old scan found as two faces, named on both, is one face now:
// the second isn't kept as if they weren't found again.
func TestCarryOverJoinsWhatWasSplit(t *testing.T) {
	old := File{Model: "test", Faces: []Face{
		{From: 0, To: 10, Vector: signature(0), Person: "Ana"},
		{From: 12, To: 20, Vector: likeAna(), Person: "Ana"},
	}}
	fresh := File{Model: "test", Faces: []Face{{Spans: [][2]float64{{0, 21}}, Vector: signature(0)}}}
	next, kept := carryOver(old, fresh)
	if len(next.Faces) != 1 || next.Faces[0].Person != "Ana" || len(kept) != 0 {
		t.Errorf("faces: %+v, kept %v", next.Faces, kept)
	}
}

// The old scan found Ana as two faces, a profile no one decided about and a
// front view named Ana; the new scan joins them, with Ben on screen too.
// The undecided profile, likest to the new face, doesn't take it from the
// named one, which would then give Ana's name to Ben, the next likeliest.
func TestCarryOverPairsDecidedFacesFirst(t *testing.T) {
	profile := make(vector, 64)
	profile[0], profile[2] = 0.95, 0.3122 // 0.95 like the new Ana
	front := make(vector, 64)
	front[0], front[1], front[3] = 0.85, 0.5, 0.1658 // 0.85 like the new Ana, 0.5 like Ben
	old := File{Model: "test", Faces: []Face{
		{From: 0, To: 10, Vector: profile},
		{From: 12, To: 20, Vector: front, Person: "Ana"},
	}}
	fresh := File{Model: "test", Faces: []Face{
		{Spans: [][2]float64{{0, 21}}, Vector: signature(0)},
		{Spans: [][2]float64{{0, 21}}, Vector: signature(1)},
	}}
	next, kept := carryOver(old, fresh)
	if len(next.Faces) != 2 || next.Faces[0].Person != "Ana" || next.Faces[1].Person != "" || len(kept) != 0 {
		t.Errorf("faces: %+v, kept %v", next.Faces, kept)
	}
}

// Deleting faces.json starts a video afresh, without its names.
func TestRescanAfterDeletingFacesStartsAfresh(t *testing.T) {
	const id = "2001-01-01_party"
	s, lib := newLibrary(t, map[string][]vector{id: {signature(0)}}, nil)
	v, _ := lib.Get(id)
	filmRedBlueRed(t, v.VideoFile())
	s.api = immich(t, func(frame image.Image) []seen {
		if red(frame) {
			return []seen{{who: 0, box: box{100, 40, 200, 160}}}
		}
		return nil
	})
	s.sync()
	if _, err := s.Name([]Ref{{id, 0, ""}}, "Ana"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(v.Dir(), library.FacesFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rescan(id); err != nil {
		t.Fatal(err)
	}
	if faces, _ := s.VideoFaces(id); len(faces) != 1 || faces[0].Person != "" {
		t.Errorf("faces: %+v", faces)
	}
}

// A named face that isn't found again is kept even when its old picture
// can't be had: without faces.jpg, it's kept with a blank one.
func TestRescanWithoutThePictureKeepsDecisions(t *testing.T) {
	const id = "2001-01-01_party"
	s, lib := newLibrary(t, map[string][]vector{id: nil}, nil)
	v, _ := lib.Get(id)
	filmRedBlueRed(t, v.VideoFile())
	s.api = immich(t, func(frame image.Image) []seen {
		if red(frame) {
			return []seen{{who: 0, box: box{100, 40, 200, 160}}}
		}
		return nil
	})
	old := File{Version: version, Model: "test", Faces: []Face{{From: 0, To: 28, Seen: 9, Side: 100, Vector: signature(3), Person: "Dan"}}}
	if err := save(v.Dir(), old, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		decoded.Lock()
		defer decoded.Unlock()
		forgetDecoded(filepath.Join(v.Dir(), library.FacesImage))
	})

	if _, err := s.Rescan(id); err != nil {
		t.Fatal(err)
	}
	faces, _ := s.VideoFaces(id)
	dan := slices.IndexFunc(faces, func(f VideoFace) bool { return f.Person == "Dan" })
	if len(faces) != 2 || dan < 0 {
		t.Fatalf("faces: %+v", faces)
	}
	if got := colorOf(t, v.Dir(), faces[dan].N); got != "0 0 0" {
		t.Errorf("Dan's picture is %s, want blank", got)
	}
}

// A faces.json that can't be read (a copy cut short, a newer format) isn't
// one never written: scanning over it would lose every name in it. It's
// left as it is until someone mends it or moves it away.
func TestUnreadableFacesAreLeftAlone(t *testing.T) {
	const id = "2001-01-01_party"
	s, lib := newLibrary(t, map[string][]vector{id: {signature(0)}}, nil)
	v, _ := lib.Get(id)
	path := filepath.Join(v.Dir(), library.FacesFile)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, whole[:len(whole)/2], 0o644); err != nil {
		t.Fatal(err)
	}

	if got := s.missing(true); len(got) != 0 {
		t.Errorf("to scan: %v", got)
	}
	if _, err := s.Rescan(id); err == nil || !strings.Contains(err.Error(), "faces.json can't be read") {
		t.Errorf("rescan: %v", err)
	}
	if now, _ := os.ReadFile(path); !bytes.Equal(now, whole[:len(whole)/2]) {
		t.Errorf("faces.json changed: %s", now)
	}

	if err := os.WriteFile(path, whole, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rescan(id); err != nil && strings.Contains(err.Error(), "faces.json can't be read") {
		t.Errorf("rescan once mended: %v", err)
	}
	if faces, scanned := s.VideoFaces(id); !scanned || len(faces) != 1 {
		t.Errorf("faces once mended: %+v", faces)
	}
}

// A face decided about while the rescan makes its pictures is kept too.
func TestRescanPlansAgainAfterADecision(t *testing.T) {
	const id = "2001-01-01_party"
	s, _ := newLibrary(t, map[string][]vector{id: {signature(0), signature(4)}}, nil)
	s.sync()
	fresh := File{Version: version, Model: "test", Faces: []Face{{From: 0, To: 10, Spans: [][2]float64{{0, 11}}, Vector: signature(0)}}}
	iv, _, kept, ok := s.plan(id, fresh)
	if !ok || len(kept) != 0 {
		t.Fatalf("planned to keep %v", kept)
	}
	if _, err := s.Name([]Ref{{id, 1, ""}}, "Finn"); err != nil {
		t.Fatal(err)
	}
	if _, done, err := s.commit(id, iv, fresh, kept, nil); done || err != nil {
		t.Fatalf("saved as planned before Finn was named: %v", err)
	}
	if _, _, kept, _ = s.plan(id, fresh); !slices.Equal(kept, []int{1}) {
		t.Errorf("planned again to keep %v, want Finn's face", kept)
	}
}

// A rescan numbers the faces anew. A decision, or an undo, made with the
// numbers from before it would name someone else: it's refused, and
// changes nothing. Pictures are only found by the new numbers.
func TestDecisionsFromAnOlderScanAreRefused(t *testing.T) {
	const id = "2001-01-01_party"
	s, lib := newLibrary(t, map[string][]vector{id: {signature(0), signature(1)}}, nil)
	v, _ := lib.Get(id)
	t.Cleanup(func() {
		decoded.Lock()
		defer decoded.Unlock()
		forgetDecoded(filepath.Join(v.Dir(), library.FacesImage))
	})
	s.sync()
	ana := Ref{id, 0, ""}
	before, err := s.Name([]Ref{ana}, "Ana")
	if err != nil {
		t.Fatal(err)
	}

	// The new scan finds the two faces the other way round.
	fresh := File{Version: version, Model: "test", Scan: "fresh", Faces: []Face{
		{Spans: [][2]float64{{0, 11}}, Seen: 4, Side: 100, Vector: signature(1)},
		{Spans: [][2]float64{{0, 11}}, Seen: 4, Side: 100, Vector: signature(0)},
	}}
	picture, err := encodePicture(grid([]*image.RGBA{colored(color.RGBA{0, 0, 255, 255}), colored(color.RGBA{255, 0, 0, 255})}))
	if err != nil {
		t.Fatal(err)
	}
	iv, _, kept, _ := s.plan(id, fresh)
	if _, done, err := s.commit(id, iv, fresh, kept, picture); !done || err != nil {
		t.Fatalf("rescan: %v", err)
	}
	saved, _ := os.ReadFile(filepath.Join(v.Dir(), library.FacesFile))

	if _, err := s.Name([]Ref{{id, 1, "fresh"}, ana}, "Dan"); err != errGone {
		t.Errorf("naming with a number from before the rescan: %v", err)
	}
	if err := s.Restore(before); err != errGone {
		t.Errorf("undoing a decision from before the rescan: %v", err)
	}
	if now, _ := os.ReadFile(filepath.Join(v.Dir(), library.FacesFile)); !bytes.Equal(now, saved) {
		t.Errorf("faces.json changed:\n%s\nwas\n%s", now, saved)
	}
	if v, _ := lib.Get(id); !slices.Equal(v.People, []string{"Ana"}) {
		t.Errorf("people: %v", v.People)
	}
	faces, _ := s.VideoFaces(id)
	named := slices.IndexFunc(faces, func(f VideoFace) bool { return f.Person != "" })
	if len(faces) != 2 || named < 0 || faces[named].Ref != (Ref{id, 1, "fresh"}) || faces[named].Person != "Ana" || faces[1-named].Person != "" {
		t.Errorf("faces: %+v", faces)
	}

	if _, err := s.Picture(ana); err == nil {
		t.Error("a picture was found by a number from before the rescan")
	}
	got, err := s.Picture(Ref{id, 1, "fresh"})
	if want, _ := Thumb(v.Dir(), 1); err != nil || !bytes.Equal(got, want) {
		t.Errorf("Ana's picture now: %v", err)
	}
	if _, err := s.Name([]Ref{{id, 0, "fresh"}}, "Dan"); err != nil {
		t.Errorf("naming with the new numbers: %v", err)
	}
}
