package library

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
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
