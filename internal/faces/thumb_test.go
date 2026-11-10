package faces

import (
	"image"
	"testing"
)

func TestThumbCacheCountsEachPictureOnce(t *testing.T) {
	dir := t.TempDir()
	thumbs := grid([]*image.RGBA{image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide)), image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide))})
	for range 3 { // a rescan replaces the picture each time
		if err := save(dir, File{Version: version}, thumbs); err != nil {
			t.Fatal(err)
		}
		if _, err := Thumb(dir, 1); err != nil {
			t.Fatal(err)
		}
	}
	decoded.Lock()
	defer decoded.Unlock()
	want := pixels(thumbs)
	if decoded.size != want || len(decoded.order) != 1 || len(decoded.img) != 1 {
		t.Errorf("cache holds %d bytes in %d pictures (%d named), want %d in 1", decoded.size, len(decoded.img), len(decoded.order), want)
	}
	forgetDecoded(dir + "/faces.jpg")
	if decoded.size != 0 {
		t.Errorf("size after forgetting: %d", decoded.size)
	}
}
