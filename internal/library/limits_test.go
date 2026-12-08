package library

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mitube/internal/jobs"
)

// hangingFFmpeg puts an ffmpeg and ffprobe that never answer first in PATH,
// like a file on a network share that has dropped.
func hangingFFmpeg(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexec sleep 60\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestHangingFFmpegIsStopped(t *testing.T) {
	hangingFFmpeg(t)
	defer func(q, s time.Duration) { quickLimit, StallLimit = q, s }(quickLimit, StallLimit)
	quickLimit, StallLimit = 200*time.Millisecond, 200*time.Millisecond

	start := time.Now()
	if _, err := probe("video.mp4"); err == nil {
		t.Error("probe of a hanging file succeeded")
	}
	if err := runFFmpeg(jobs.New("test", nil), "id", 10, []string{"-i", "video.mp4"}); !errors.Is(err, ErrStalled) {
		t.Errorf("copy of a hanging file: %v, want ErrStalled", err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v to give up", took)
	}
}
