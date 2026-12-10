package library

import (
	"bufio"
	"context"
	"fmt"
	"image"
	"io"
	"os/exec"
	"strings"
	"time"

	"mitube/internal/lowpriority"
)

// EachFrame runs ffmpeg on file with the filters vf, at low priority, and
// hands use each frame as it comes, numbered from 0. An error from use
// stops ffmpeg and is returned; so is ErrStalled if ffmpeg sends no frame
// for StallLimit.
func EachFrame(ctx context.Context, file, vf string, use func(i int, frame *image.RGBA) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	watchdog := time.AfterFunc(StallLimit, func() { cancel(ErrStalled) })
	defer watchdog.Stop()
	// PPM: the image's ffmpeg writes few formats, and this one is quick to read.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", file,
		"-an", "-sn", "-dn", "-vf", vf, "-f", "image2pipe", "-c:v", "ppm", "-")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := lowpriority.Start(cmd); err != nil {
		return err
	}

	r := bufio.NewReaderSize(out, 1<<20)
	var failed error
	for i := 0; failed == nil; i++ {
		frame, err := readPPM(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			failed = fmt.Errorf("reading frames: %w", err)
			break
		}
		watchdog.Reset(StallLimit)
		failed = use(i, frame)
	}
	if failed != nil {
		cmd.Process.Kill()
	}
	waited := cmd.Wait()
	switch {
	case ctx.Err() != nil: // stopped, so whatever failed after is no news
		return context.Cause(ctx)
	case failed != nil:
		return failed
	case waited != nil:
		return fmt.Errorf("ffmpeg: %v: %s", waited, LastLine(stderr.String()))
	}
	return nil
}

// readPPM reads one P6 image, as ffmpeg writes them.
func readPPM(r *bufio.Reader) (*image.RGBA, error) {
	var w, h, maxval int
	if _, err := fmt.Fscanf(r, "P6\n%d %d\n%d", &w, &h, &maxval); err != nil {
		if err == io.ErrUnexpectedEOF {
			err = io.EOF
		}
		return nil, err
	}
	if _, err := r.ReadByte(); err != nil || maxval != 255 || w <= 0 || h <= 0 || w*h > 1<<24 {
		return nil, fmt.Errorf("unexpected frame %dx%d/%d", w, h, maxval)
	}
	rgb := make([]byte, w*h*3)
	if _, err := io.ReadFull(r, rgb); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, j := 0, 0; i < len(rgb); i, j = i+3, j+4 {
		img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = rgb[i], rgb[i+1], rgb[i+2], 255
	}
	return img, nil
}
