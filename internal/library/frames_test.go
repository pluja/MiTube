package library

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEachFrame(t *testing.T) {
	clip := filepath.Join(t.TempDir(), "video.mp4")
	makeClip(t, clip, "-c:v", "libx264", "-pix_fmt", "yuv420p")

	var seen []string
	err := EachFrame(context.Background(), clip, "fps=2,scale=160:-2", func(i int, frame *image.RGBA) error {
		seen = append(seen, fmt.Sprintf("%d:%dx%d", i, frame.Bounds().Dx(), frame.Bounds().Dy()))
		return nil
	})
	if err != nil || fmt.Sprint(seen) != "[0:160x90 1:160x90 2:160x90 3:160x90]" {
		t.Errorf("frames %v, %v", seen, err)
	}

	enough := errors.New("enough")
	calls := 0
	err = EachFrame(context.Background(), clip, "fps=2", func(int, *image.RGBA) error {
		calls++
		return enough
	})
	if !errors.Is(err, enough) || calls != 1 {
		t.Errorf("stopping after the first frame: %d calls, %v", calls, err)
	}

	if err := EachFrame(context.Background(), filepath.Join(t.TempDir(), "missing.mp4"), "null",
		func(int, *image.RGBA) error { return nil }); err == nil {
		t.Error("a missing file gave no error")
	}
}

func TestEachFrameStopsWhenFFmpegHangs(t *testing.T) {
	hangingFFmpeg(t)
	defer func(s time.Duration) { StallLimit = s }(StallLimit)
	StallLimit = 200 * time.Millisecond
	err := EachFrame(context.Background(), "video.mp4", "null", func(int, *image.RGBA) error { return nil })
	if !errors.Is(err, ErrStalled) {
		t.Errorf("got %v, want ErrStalled", err)
	}
}

// Frames are picked before they're squared or tone-mapped, which only
// saves work: the pictures come out the same.
func TestFrameFiltersPickFramesFirst(t *testing.T) {
	dir := t.TempDir()
	makeClip(t, filepath.Join(dir, "video.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-vf", "setsar=16/11")
	v := Video{Meta: Meta{Video: "video.mp4"}, dir: dir}
	filters := FrameFilters(v, 1, "scale=160:-2")
	if len(filters) != 1 || !strings.HasPrefix(filters[0], "fps=1/1,") {
		t.Fatalf("filters: %v", filters)
	}
	frames := func(vf string) [][]byte {
		var out [][]byte
		if err := EachFrame(context.Background(), v.PlayFile(), vf, func(_ int, frame *image.RGBA) error {
			out = append(out, slices.Clone(frame.Pix))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	got, want := frames(filters[0]), frames(squarePixels+"fps=1/1,scale=160:-2")
	if len(got) != 2 || len(got) != len(want) {
		t.Fatalf("%d frames, want %d", len(got), len(want))
	}
	for i := range got {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("frame %d differs", i)
		}
	}
}
