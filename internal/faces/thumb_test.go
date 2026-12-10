package faces

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"mitube/internal/library"
)

// Other tests' pictures may be in the cache already: only this one's count.
func TestThumbCacheCountsEachPictureOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, library.FacesImage)
	decoded.Lock()
	before := decoded.size
	decoded.Unlock()
	thumbs := grid([]*image.RGBA{image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide)), image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide))})
	picture, err := encodePicture(thumbs)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 { // a rescan replaces the picture each time
		if err := save(dir, File{Version: version}, picture); err != nil {
			t.Fatal(err)
		}
		if _, err := Thumb(dir, 1); err != nil {
			t.Fatal(err)
		}
	}
	decoded.Lock()
	defer decoded.Unlock()
	want, named := pixels(thumbs), 0
	for _, held := range decoded.order {
		if held == path {
			named++
		}
	}
	if decoded.size-before != want || named != 1 || decoded.img[path] == nil {
		t.Errorf("cache grew by %d bytes, picture named %d times, want %d once", decoded.size-before, named, want)
	}
	forgetDecoded(path)
	if decoded.size != before {
		t.Errorf("cache after forgetting: %d bytes, want %d", decoded.size, before)
	}
}

// faces.jpg is replaced only with faces.json, or face n would show another
// face's picture.
func TestSaveKeepsPicturesWithTheirFaces(t *testing.T) {
	dir := t.TempDir()
	before, _ := encodePicture(grid([]*image.RGBA{colored(color.RGBA{255, 0, 0, 255})}))
	if err := save(dir, File{Version: version, Faces: []Face{{Vector: signature(0)}}}, before); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, library.FacesFile)
	os.Remove(blocked)
	os.Mkdir(blocked, 0o755) // a file can't be renamed over a folder
	after, _ := encodePicture(grid([]*image.RGBA{colored(color.RGBA{0, 255, 0, 255}), colored(color.RGBA{0, 0, 255, 255})}))
	if err := save(dir, File{Version: version, Faces: []Face{{Vector: signature(1)}, {Vector: signature(2)}}}, after); err == nil {
		t.Fatal("no error")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, library.FacesImage)); !bytes.Equal(got, before) {
		t.Error("faces.jpg was replaced without faces.json")
	}
}

// A service that sends no score (0) must still give each face a picture,
// or making the grid of faces crashes.
func TestFaceWithoutScoreGetsAPicture(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 640, 480))
	vec := normalized(make([]float32, 512))
	vec[0] = 1
	var tracks []*track
	for i := range 3 {
		follow(&tracks, detection{box: box{100, 100, 300, 300}, score: 0, vector: vec}, i, frame)
	}
	if len(tracks) != 1 || tracks[0].thumb == nil {
		t.Fatalf("got %d tracks, first has picture: %v", len(tracks), len(tracks) > 0 && tracks[0].thumb != nil)
	}
	grid([]*image.RGBA{tracks[0].thumb})
}

func TestLikenessesPickTheClearestFace(t *testing.T) {
	s, _ := newLibrary(t, map[string][]vector{"2001-01-01_a": {face(0, 0), face(0, 0.1), face(3, 0)}}, nil)
	s.sync()
	iv := s.idx.videos["2001-01-01_a"]
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}
	var cells []*image.RGBA
	for _, c := range colors {
		cell := image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide))
		draw.Draw(cell, cell.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
		cells = append(cells, cell)
	}
	picture, err := encodePicture(grid(cells))
	if err != nil {
		t.Fatal(err)
	}
	if err := save(iv.v.Dir(), iv.file, picture); err != nil {
		t.Fatal(err)
	}
	for i, span := range []Span{{0, 10}, {20, 40}, {5, 8}} {
		iv.entries[i].face.From, iv.entries[i].face.To = span.From, span.To
	}
	iv.entries[0].quality, iv.entries[1].quality = 1, 5 // the second is Maya's clearest
	s.Name([]Ref{{"2001-01-01_a", 0, ""}, {"2001-01-01_a", 1, ""}}, "Maya")
	s.Name([]Ref{{"2001-01-01_a", 2, ""}}, "Leo")

	got := s.Likenesses("2001-01-01_a")
	if len(got) != 2 || got[0].Name != "Maya" || got[0].Seconds != 30 || got[1].Name != "Leo" || got[1].Seconds != 3 {
		t.Fatalf("likenesses: %+v", got)
	}
	for i, want := range []color.RGBA{colors[1], colors[2]} {
		img, err := jpeg.Decode(bytes.NewReader(got[i].Picture))
		if err != nil {
			t.Fatalf("%s's picture: %v", got[i].Name, err)
		}
		r, g, b, _ := img.At(thumbSide/2, thumbSide/2).RGBA()
		if near := func(x uint32, y uint8) bool { return int(x>>8)-int(y) < 40 && int(y)-int(x>>8) < 40 }; !near(r, want.R) || !near(g, want.G) || !near(b, want.B) {
			t.Errorf("%s's picture is %d,%d,%d, want %v", got[i].Name, r>>8, g>>8, b>>8, want)
		}
	}
}

// A picture or cast asked for by a video the library doesn't have (any
// family member can ask) doesn't read the whole library again; one by a
// video new to the index does.
func TestUnknownVideosAreCheap(t *testing.T) {
	const known, fresh = "2001-01-01_a", "2002-01-01_b"
	s, _ := newLibrary(t, map[string][]vector{known: {face(0, 0)}, fresh: {face(1, 0)}}, nil)
	s.sync()
	s.mu.Lock()
	s.idx.drop(fresh)
	s.mu.Unlock()

	if _, err := s.Picture(Ref{"2003-01-01_nonsense", 0, ""}); err == nil {
		t.Error("a picture of a video that isn't there")
	}
	if cast := s.Appearances("2003-01-01_nonsense"); cast != nil {
		t.Errorf("cast of a video that isn't there: %v", cast)
	}
	if s.indexed(fresh) {
		t.Error("an unknown video made the index read the library again")
	}
	s.Appearances(fresh)
	if !s.indexed(fresh) {
		t.Error("a video new to the index wasn't read")
	}
}
