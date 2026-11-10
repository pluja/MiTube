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
	"time"
)

// TranscodeStatus is shown in the UI while a web copy is being made.
type TranscodeStatus struct {
	State    string  `json:"state"`              // queued | working | failed
	Progress float64 `json:"progress,omitempty"` // 0..1 while working
	Error    string  `json:"error,omitempty"`
}

// Codecs every current browser plays (Chrome, Firefox, Safari, Edge).
var (
	webVideo = map[string]bool{"h264": true, "vp8": true, "vp9": true, "av1": true}
	webAudio = map[string]bool{"": true, "aac": true, "mp3": true, "opus": true, "vorbis": true}
	webExt   = map[string]bool{".mp4": true, ".m4v": true, ".webm": true}
)

// plan decides what (if anything) is needed for a video to play everywhere.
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

// maybeTranscode queues a web copy if the video needs one. Only for shown
// videos: one waiting in the Inbox may never be published.
func (l *Library) maybeTranscode(id string, m Meta) {
	if !l.opt.Transcode || m.Web != "" || plan(m) == "" {
		return
	}
	if _, shown := l.Get(id); !shown {
		return
	}
	l.tqMu.Lock()
	if _, busy := l.tstatus[id]; busy {
		l.tqMu.Unlock()
		return
	}
	l.tstatus[id] = &TranscodeStatus{State: "queued"}
	l.tqMu.Unlock()
	l.tq <- id
}

func (l *Library) transcodeStatus(id string) *TranscodeStatus {
	l.tqMu.Lock()
	defer l.tqMu.Unlock()
	if s, ok := l.tstatus[id]; ok {
		c := *s
		return &c
	}
	return nil
}

func (l *Library) setStatus(id string, fn func(*TranscodeStatus)) {
	l.tqMu.Lock()
	defer l.tqMu.Unlock()
	if s, ok := l.tstatus[id]; ok {
		fn(s)
	}
}

// RetryTranscode clears a failure so the video is tried again.
func (l *Library) RetryTranscode(id string) {
	l.tqMu.Lock()
	if s, ok := l.tstatus[id]; ok && s.State == "failed" {
		delete(l.tstatus, id)
	}
	l.tqMu.Unlock()
	if v, ok := l.Get(id); ok {
		l.maybeTranscode(id, v.Meta)
	}
}

// transcoder makes web copies one at a time, so a big import doesn't
// swamp a small home server.
func (l *Library) transcoder() {
	for id := range l.tq {
		v, ok := l.Get(id)
		if !ok {
			l.tqMu.Lock()
			delete(l.tstatus, id)
			l.tqMu.Unlock()
			continue
		}
		l.setStatus(id, func(s *TranscodeStatus) { s.State = "working" })
		start := time.Now()
		err := l.makeWebCopy(v)
		if err != nil {
			log.Printf("library: web copy %s: %v", v.Path, err)
			l.setStatus(id, func(s *TranscodeStatus) { s.State, s.Error = "failed", err.Error() })
			continue
		}
		log.Printf("library: web copy %s ready in %s", v.Path, time.Since(start).Round(time.Second))
		l.UpdateMeta(id, func(m *Meta) error { m.Web = WebFile; return nil })
		l.tqMu.Lock()
		delete(l.tstatus, id)
		l.tqMu.Unlock()
	}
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
		args = append(args, "-c:a", "copy") // keep AAC audio as-is
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k")
	}
	return append(args, "-f", "mp4", out)
}

// ffmpeg runs one conversion, reporting progress to the UI.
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
				l.setStatus(v.ID, func(s *TranscodeStatus) { s.Progress = prog })
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		return fmt.Errorf("ffmpeg: %s", msg)
	}
	return nil
}
