package library

import "fmt"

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
)

// queueStoryboard: shown videos only, as for copies; one that failed waits
// for a restart rather than being tried on every rescan.
func (l *Library) queueStoryboard(id string) {
	if v, shown := l.Get(id); shown && v.Duration > 0 && v.Storyboard == "" {
		queueUnlessFailed(l.storyboards, id)
	}
}

func (l *Library) makeStoryboardJob(id string) (any, error) {
	v, ok := l.Get(id)
	if !ok || v.Duration <= 0 {
		return nil, nil
	}
	err := l.makeCopy(l.storyboards, v, StoryboardFile, func(_ probeResult, hdr bool, out string) []string {
		return storyboardArgs(v, hdr, out)
	})
	if err != nil {
		return nil, err
	}
	_, err = l.refreshed(id)
	return nil, err
}

func storyboardArgs(v Video, toneMapHDR bool, out string) []string {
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
	// Tapes often have wide pixels (720×576 shown as 16:9); a picture's are square.
	vf += "scale=trunc(iw*sar/2)*2:ih,setsar=1,"
	vf += fmt.Sprintf("scale=%[1]d:%[1]d:force_original_aspect_ratio=decrease:force_divisible_by=2,tile=%dx%d",
		storyboardSide, storyboardColumns, storyboardTiles/storyboardColumns)
	args := append([]string{"-v", "error", "-y", "-nostats", "-progress", "pipe:1"}, input...)
	return append(args, "-i", v.VideoFile(), "-an", "-sn", "-vf", vf, "-frames:v", "1", "-q:v", "5", "-f", "image2", out)
}
