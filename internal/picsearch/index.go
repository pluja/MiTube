package picsearch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"

	"mitube/internal/library"
)

const (
	every     = 5   // seconds between frames looked at
	maxFrames = 720 // a long tape gets its frames further apart instead
	side      = 336 // px, of the frames' shorter side: CLIP models look at 224 to 384
	// Frames whose coarse pictures differ by less than this, on average,
	// out of 255, show the same thing: a still shot costs one fingerprint.
	sameShot = 6
	grid     = 16 // a coarse picture is grid by grid colours
)

// index takes fingerprints of a video's frames, replacing those it had.
func (s *Service) index(id string) (any, error) {
	v, ok := s.lib.Get(id)
	if !ok {
		return nil, library.ErrNotFound
	}
	prints, err := s.look(v)
	switch {
	case errors.Is(err, errService):
		s.jobs.PauseFor(fmt.Sprintf("%s failed, so indexing waits. MiTube tries it again every 15 minutes; Resume tries now.", s.Host()))
		return nil, err
	case err != nil:
		s.mu.Lock()
		s.unreadable[id] = true
		s.mu.Unlock()
		return nil, err
	}
	return nil, s.put(prints)
}

// look takes the fingerprints of a frame every few seconds, but for those
// showing the same as the last one taken.
func (s *Service) look(v library.Video) (*video, error) {
	step := max(every, int(math.Ceil(v.Duration/maxFrames)))
	var prints *video
	var err error
	vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase", side, side)
	for _, filters := range library.FrameFilters(v, step, vf) {
		if prints, err = s.lookWith(v, filters, step); err == nil || errors.Is(err, errService) {
			break
		}
	}
	return prints, err
}

func (s *Service) lookWith(v library.Video, vf string, step int) (*video, error) {
	prints := &video{id: v.ID, length: float32(v.Duration)}
	var last []byte // the coarse picture of the last frame taken
	err := library.EachFrame(context.Background(), v.PlayFile(), vf, func(i int, frame *image.RGBA) error {
		coarse := coarsen(frame)
		if last != nil && alike(coarse, last) {
			return nil
		}
		last = coarse
		var buf bytes.Buffer
		jpeg.Encode(&buf, frame, &jpeg.Options{Quality: 90})
		numbers, err := s.picturePrint(context.Background(), buf.Bytes())
		if err != nil {
			return err
		}
		if dims := prints.dims(); dims != 0 && len(numbers) != dims {
			return fmt.Errorf("%w: fingerprints of different lengths from %s", errService, s.Host())
		}
		at := float64(i * step)
		prints.add(float32(at), fingerprintOf(numbers))
		if v.Duration > 0 {
			s.jobs.Progress(v.ID, min(1, at/v.Duration))
		}
		return nil
	})
	return prints, err
}

// coarsen shrinks a frame to grid by grid colours.
func coarsen(frame *image.RGBA) []byte {
	w, h := frame.Bounds().Dx(), frame.Bounds().Dy()
	var sums [grid * grid * 3]int
	var counts [grid * grid]int
	for y := range h {
		row := frame.Pix[y*frame.Stride:]
		for x := range w {
			cell := y*grid/h*grid + x*grid/w
			sums[cell*3] += int(row[x*4])
			sums[cell*3+1] += int(row[x*4+1])
			sums[cell*3+2] += int(row[x*4+2])
			counts[cell]++
		}
	}
	out := make([]byte, len(sums))
	for i, sum := range sums {
		out[i] = byte(sum / max(1, counts[i/3]))
	}
	return out
}

func alike(a, b []byte) bool {
	diff := 0
	for i := range a {
		diff += max(int(a[i])-int(b[i]), int(b[i])-int(a[i]))
	}
	return diff < sameShot*len(a)
}
