package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"mitube/internal/jobs"
)

// The storyboard is what the seek bar shows while seeking: storyboardTiles
// frames evenly through the video (frame k at k/storyboardTiles of it), in
// rows of storyboardColumns, each storyboardSide pixels on its long side.
// The web app counts on this layout.
const (
	storyboardTiles   = 100
	storyboardColumns = 10
	storyboardSide    = 160
	// Longer videos are read keyframe by keyframe: far faster, and with a
	// frame shown every couple of seconds or more, close enough.
	storyboardKeyframesFrom = 3 * 60 // seconds
	storyboardFrames        = ".storyboard-frames.ppm"
)

// queueStoryboard: shown videos only, as for copies; one that failed waits
// for a restart rather than being tried on every rescan.
func (l *Library) queueStoryboard(id string, p jobs.Priority) {
	if v, shown := l.Get(id); shown && v.Duration > 0 && v.Storyboard == "" {
		queueUnlessFailed(l.storyboards, id, p)
	}
}

// makeStoryboardJob takes the frames out first and tiles them after:
// ffmpeg tells of its progress only once its first picture is out, and a
// tiled one is out only at the very end, so the stall watchdog would stop
// a long video's.
func (l *Library) makeStoryboardJob(id string) (any, error) {
	v, ok := l.Get(id)
	if !ok || v.Duration <= 0 {
		return nil, nil
	}
	frames := filepath.Join(v.dir, storyboardFrames)
	defer os.Remove(frames)
	err := l.makeCopy(l.storyboards, v, storyboardFrames, func(_ probeResult, hdr bool, out string) []string {
		return storyboardFramesArgs(v, hdr, out)
	})
	if err == nil {
		err = tileStoryboard(frames, filepath.Join(v.dir, StoryboardFile))
	}
	if err != nil {
		return nil, err
	}
	_, err = l.refreshed(id)
	return nil, err
}

func storyboardFramesArgs(v Video, toneMapHDR bool, out string) []string {
	var input []string
	if v.Duration >= storyboardKeyframesFrom {
		input = []string{"-skip_frame", "nokey"}
	}
	// Past the last frame read (with keyframes, some seconds before the
	// end), it is repeated rather than leaving the last frames black.
	vf := fmt.Sprintf("fps=%.6f,tpad=stop_mode=clone:stop_duration=%.3f,", storyboardTiles/v.Duration, v.Duration)
	if toneMapHDR {
		vf += toneMap
	}
	vf += squarePixels
	vf += fmt.Sprintf("scale=%[1]d:%[1]d:force_original_aspect_ratio=decrease:force_divisible_by=2", storyboardSide)
	args := append([]string{"-v", "error", "-y", "-nostats", "-progress", "pipe:1"}, input...)
	// PPM: the image's ffmpeg writes few formats, and this one loses nothing.
	return append(args, "-i", v.VideoFile(), "-an", "-sn", "-vf", vf, "-frames:v", strconv.Itoa(storyboardTiles),
		"-c:v", "ppm", "-f", "image2pipe", out)
}

// tileStoryboard: "-update 1" keeps a "%d" in the folder's name from being
// read as a frame number.
func tileStoryboard(frames, dest string) error {
	tmp := filepath.Join(filepath.Dir(dest), "."+filepath.Base(dest)+".tmp.jpg")
	cmd, cancel := quickCommand("ffmpeg", "-v", "error", "-y", "-f", "ppm_pipe", "-i", frames,
		"-vf", fmt.Sprintf("tile=%dx%d", storyboardColumns, storyboardTiles/storyboardColumns),
		"-frames:v", "1", "-q:v", "5", "-f", "image2", "-update", "1", tmp)
	defer cancel()
	if out, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("ffmpeg: %v: %s", err, LastLine(string(out)))
	}
	return os.Rename(tmp, dest)
}
