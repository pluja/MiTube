package library

import (
	"fmt"
	"image/jpeg"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoryboard(t *testing.T) {
	root := t.TempDir()
	for id, shape := range map[string]string{
		"2020-01-01_wide": "null", "2020-01-02_tall": "transpose=1",
		"2020-01-03_pal":      "scale=720:576,setsar=64/45", // widescreen PAL tape: wide pixels
		"2020-01-04_100%dfun": "null",                       // ffmpeg reads %d in a picture's name as a frame number
	} {
		os.MkdirAll(filepath.Join(root, id), 0o755)
		makeClip(t, filepath.Join(root, id, "video.mp4"), "-vf", shape, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	}
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()

	// Ten by ten frames, each 160 pixels on its long side.
	for id, want := range map[string]string{"2020-01-01_wide": "1600x900", "2020-01-02_tall": "900x1600", "2020-01-03_pal": "1600x900", "2020-01-04_100%dfun": "1600x900"} {
		v, _ := lib.Get(id)
		if !strings.HasPrefix(v.Storyboard, "/media/"+url.PathEscape(id)+"/storyboard?v=") {
			t.Errorf("%s: storyboard URL %q", id, v.Storyboard)
		}
		f, err := os.Open(filepath.Join(root, id, StoryboardFile))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(f)
		f.Close()
		if got := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height); err != nil || got != want {
			t.Errorf("%s: storyboard %s (%v), want %s", id, got, err, want)
		}
	}
	if leftovers, _ := filepath.Glob(filepath.Join(root, "*", ".*")); len(leftovers) > 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}

// Long videos are read keyframe by keyframe; the last keyframe comes some
// seconds before the end, and the frames after it mustn't be left black.
func TestStoryboardReachesTheEnd(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2020-01-01_long")
	os.MkdirAll(dir, 0o755)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=64x36:rate=5:duration=200",
		"-c:v", "libx264", "-g", "50", "-pix_fmt", "yuv420p", filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	lib.Wait()
	f, err := os.Open(filepath.Join(dir, StoryboardFile))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	w, h := b.Dx()/storyboardColumns, b.Dy()/(storyboardTiles/storyboardColumns)
	sum := 0
	for x := b.Max.X - w; x < b.Max.X; x++ {
		for y := b.Max.Y - h; y < b.Max.Y; y++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += int(r+g+bl) / 3 >> 8
		}
	}
	if mean := sum / (w * h); mean < 30 {
		t.Errorf("the last frame is black (mean %d)", mean)
	}
}
