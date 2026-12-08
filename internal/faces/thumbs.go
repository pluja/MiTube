package faces

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"mitube/internal/atomicfile"
	"mitube/internal/library"
)

// crop takes a square around the face with some hair and chin, scaled to
// thumbSide by averaging (stdlib has no image scaler).
func crop(frame *image.RGBA, b box) *image.RGBA {
	side := 1.5 * max(b.X2-b.X1, b.Y2-b.Y1)
	cx, cy := (b.X1+b.X2)/2, (b.Y1+b.Y2)/2
	src := image.Rect(int(cx-side/2), int(cy-side/2), int(cx+side/2), int(cy+side/2))
	dst := image.NewRGBA(image.Rect(0, 0, thumbSide, thumbSide))
	scale := side / thumbSide
	bounds := frame.Bounds()
	for y := range thumbSide {
		for x := range thumbSide {
			x0, y0 := src.Min.X+int(float64(x)*scale), src.Min.Y+int(float64(y)*scale)
			x1, y1 := max(x0+1, src.Min.X+int(float64(x+1)*scale)), max(y0+1, src.Min.Y+int(float64(y+1)*scale))
			var r, g, bl, n int
			for sy := max(y0, bounds.Min.Y); sy < min(y1, bounds.Max.Y); sy++ {
				for sx := max(x0, bounds.Min.X); sx < min(x1, bounds.Max.X); sx++ {
					p := frame.PixOffset(sx, sy)
					r, g, bl, n = r+int(frame.Pix[p]), g+int(frame.Pix[p+1]), bl+int(frame.Pix[p+2]), n+1
				}
			}
			q := dst.PixOffset(x, y)
			dst.Pix[q+3] = 255
			if n > 0 {
				dst.Pix[q], dst.Pix[q+1], dst.Pix[q+2] = uint8(r/n), uint8(g/n), uint8(bl/n)
			}
		}
	}
	return dst
}

func cell(n int) image.Rectangle {
	x, y := n%columns*thumbSide, n/columns*thumbSide
	return image.Rect(x, y, x+thumbSide, y+thumbSide)
}

// grid lays the faces out for faces.jpg, columns to a row.
func grid(thumbs []*image.RGBA) *image.RGBA {
	if len(thumbs) == 0 {
		return nil
	}
	rows := (len(thumbs) + columns - 1) / columns
	out := image.NewRGBA(image.Rect(0, 0, min(len(thumbs), columns)*thumbSide, rows*thumbSide))
	for i, t := range thumbs {
		c := cell(i)
		for y := range thumbSide {
			copy(out.Pix[out.PixOffset(c.Min.X, c.Min.Y+y):], t.Pix[t.PixOffset(0, y):t.PixOffset(thumbSide, y)])
		}
	}
	return out
}

// Decoding a whole faces.jpg for each face would be slow: the review shows
// hundreds at once, from a few dozen videos. A busy tape's picture is tens
// of megabytes decoded, so the cache is limited by size, not by count.
const cacheBytes = 96 << 20

var decoded = struct {
	sync.Mutex
	order []string // oldest first
	img   map[string]image.Image
	size  int
}{img: map[string]image.Image{}}

func pixels(img image.Image) int { return 4 * img.Bounds().Dx() * img.Bounds().Dy() }

// forgetDecoded: caller holds decoded's lock.
func forgetDecoded(path string) {
	if img, ok := decoded.img[path]; ok {
		decoded.size -= pixels(img)
		delete(decoded.img, path)
		decoded.order = slices.DeleteFunc(decoded.order, func(p string) bool { return p == path })
	}
}

// Thumb is one face's picture, cut from the video's faces.jpg.
func Thumb(dir string, n int) ([]byte, error) {
	path := filepath.Join(dir, library.FacesImage)
	decoded.Lock()
	img := decoded.img[path]
	decoded.Unlock()
	if img == nil {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		img, err = jpeg.Decode(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		decoded.Lock()
		forgetDecoded(path)
		for decoded.size+pixels(img) > cacheBytes && len(decoded.order) > 0 {
			forgetDecoded(decoded.order[0])
		}
		decoded.img[path] = img
		decoded.size += pixels(img)
		decoded.order = append(decoded.order, path)
		decoded.Unlock()
	}
	r := cell(n)
	if n < 0 || !r.In(img.Bounds()) {
		return nil, os.ErrNotExist
	}
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(r), &jpeg.Options{Quality: 85})
	return buf.Bytes(), err
}

func save(dir string, f File, thumbs *image.RGBA) error {
	path := filepath.Join(dir, library.FacesImage)
	decoded.Lock()
	forgetDecoded(path)
	decoded.Unlock()
	if thumbs != nil {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, thumbs, &jpeg.Options{Quality: 85}); err != nil {
			return err
		}
		if err := atomicfile.Write(path, buf.Bytes(), 0o644); err != nil {
			return err
		}
	} else {
		os.Remove(path)
	}
	return atomicfile.WriteJSON(filepath.Join(dir, library.FacesFile), f, 0o644)
}
