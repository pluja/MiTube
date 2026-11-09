package library

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

type probeResult struct {
	Duration      float64
	Width, Height int
}

func probe(file string) (probeResult, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "format=duration:stream=width,height",
		"-of", "json", file).Output()
	if err != nil {
		return probeResult{}, fmt.Errorf("ffprobe: %w", err)
	}
	var r struct {
		Format  struct{ Duration string }
		Streams []struct{ Width, Height int }
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return probeResult{}, err
	}
	p := probeResult{}
	p.Duration, _ = strconv.ParseFloat(r.Format.Duration, 64)
	if len(r.Streams) > 0 {
		p.Width, p.Height = r.Streams[0].Width, r.Streams[0].Height
	}
	if p.Duration == 0 {
		return p, fmt.Errorf("could not read duration")
	}
	return p, nil
}

// makeThumb grabs a frame 20% into the video, which is usually past
// fade-ins and title cards.
func makeThumb(video, thumb string, duration float64) error {
	at := strconv.FormatFloat(duration*0.2, 'f', 2, 64)
	tmp := thumb + ".tmp.jpg"
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-ss", at, "-i", video,
		"-frames:v", "1", "-vf", "scale=1280:-2", "-q:v", "3", tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("ffmpeg: %w: %s", err, out)
	}
	return os.Rename(tmp, thumb)
}
