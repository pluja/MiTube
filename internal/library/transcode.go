package library

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"mitube/internal/jobs"
)

// Codecs every current browser plays (Chrome, Firefox, Safari, Edge).
var (
	webVideo = map[string]bool{"h264": true, "vp8": true, "vp9": true, "av1": true}
	webAudio = map[string]bool{"": true, "aac": true, "mp3": true, "opus": true, "vorbis": true}
	webExt   = map[string]bool{".mp4": true, ".m4v": true, ".webm": true}
)

// plan says what a video needs to play in every browser:
//
//	"":        nothing, the original is fine
//	"remux":   codecs are fine, only the container isn't (.mov/.mkv); fast, lossless
//	"encode":  re-encode to H.264/AAC (e.g. iPhone HEVC)
func plan(m Meta) string {
	ext := strings.ToLower(filepath.Ext(m.Video))
	switch {
	case m.VideoCodec == "":
		return ""
	case !webVideo[m.VideoCodec] || !webAudio[m.AudioCodec]:
		return "encode"
	case !webExt[ext]:
		return "remux"
	}
	return ""
}

// maybeTranscode skips videos that aren't shown: one waiting in the Inbox
// may never be published. A failed copy waits for RetryTranscode, or each
// rescan would try again.
func (l *Library) maybeTranscode(id string, m Meta) {
	if !l.opt.Transcode || m.Web != "" || plan(m) == "" {
		return
	}
	if _, shown := l.Get(id); !shown {
		return
	}
	if st := l.webCopies.Status(id); st != nil && st.State == "failed" {
		return
	}
	l.webCopies.Add(id)
}

// transcodeStatus is nil once the copy is made.
func (l *Library) transcodeStatus(id string) *jobs.Status {
	if st := l.webCopies.Status(id); st != nil && st.State != "done" {
		return st
	}
	return nil
}

func (l *Library) RetryTranscode(id string) {
	l.webCopies.Forget(id)
	if v, ok := l.Get(id); ok {
		l.maybeTranscode(id, v.Meta)
	}
}

// makeWebCopyJob runs one at a time, so a big import doesn't swamp a small
// home server.
func (l *Library) makeWebCopyJob(id string) (any, error) {
	v, ok := l.Get(id)
	if !ok {
		return nil, nil
	}
	if err := l.makeWebCopy(v); err != nil {
		return nil, err
	}
	_, err := l.UpdateMeta(id, func(m *Meta) error { m.Web = WebFile; return nil })
	return nil, err
}

func (l *Library) makeWebCopy(v Video) error {
	p, err := probe(v.VideoFile())
	if err != nil {
		return err
	}
	tmp := filepath.Join(v.dir, "."+WebFile+".tmp.mp4")
	err = l.ffmpeg(v, p, webCopyArgs(v, p, isHDR(p.Transfer), tmp))
	if err != nil && isHDR(p.Transfer) {
		// Unusual HDR metadata can trip the tone mapper; a plain copy (colours
		// a bit flat) is better than none.
		log.Printf("library: tone-mapping %s failed (%v); retrying without", v.Path, err)
		err = l.ffmpeg(v, p, webCopyArgs(v, p, false, tmp))
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(v.dir, WebFile))
}

func webCopyArgs(v Video, p probeResult, toneMapHDR bool, out string) []string {
	args := []string{"-v", "error", "-y", "-nostats", "-progress", "pipe:1", "-i", v.VideoFile(),
		"-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "0", "-movflags", "+faststart"}
	if plan(v.Meta) == "remux" {
		return append(args, "-c", "copy", "-f", "mp4", out)
	}
	// Keep the short side at most 1080 px (4K phone clips become 1080p);
	// portrait videos stay portrait.
	vf := "scale='if(gte(iw,ih),-2,min(1080,iw))':'if(gte(iw,ih),min(1080,ih),-2)',format=yuv420p"
	if toneMapHDR {
		vf = toneMap + vf
		// Label the result as standard (SDR) colour so players don't guess.
		args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709")
	}
	args = append(args, "-vf", vf, "-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-profile:v", "high")
	if p.AudioCodec == "aac" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k")
	}
	return append(args, "-f", "mp4", out)
}

func (l *Library) ffmpeg(v Video, p probeResult, args []string) error {
	cmd := exec.Command("ffmpeg", args...)
	stdout, _ := cmd.StdoutPipe()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		if us, ok := strings.CutPrefix(sc.Text(), "out_time_us="); ok && p.Duration > 0 {
			if n, err := strconv.ParseFloat(us, 64); err == nil {
				prog := max(0, min(1, n/1e6/p.Duration))
				l.webCopies.Progress(v.ID, prog)
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg: %s", LastLine(stderr.String()))
	}
	return nil
}

// LastLine is what a failed program said last, which is the reason; the
// lines before are usually noise.
func LastLine(stderr string) string {
	msg := strings.TrimSpace(stderr)
	if i := strings.LastIndex(msg, "\n"); i >= 0 {
		msg = msg[i+1:]
	}
	return msg
}
