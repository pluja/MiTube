package library

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mitube/internal/jobs"
	"mitube/internal/lowpriority"
	"mitube/internal/usererr"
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

// liteSide is the short side of the small copy, in pixels. Videos no bigger
// than that have none: it would save nothing.
const liteSide = 720

func wantsLite(m Meta) bool { return m.Lite == "" && worthLite(m) }

func worthLite(m Meta) bool { return min(m.Width, m.Height) > liteSide }

// NeedsWebCopy: the original doesn't play in every browser.
func (v Video) NeedsWebCopy() bool { return plan(v.Meta) != "" }

// WorthSmallCopy: the video is bigger than its small copy would be.
func (v Video) WorthSmallCopy() bool { return worthLite(v.Meta) }

// MakesCopies is false with MITUBE_TRANSCODE=off.
func (l *Library) MakesCopies() bool { return l.opt.Transcode }

// queueFiles queues what a shown video needs made from it: the copies
// browsers need, and its storyboard once its length is known.
func (l *Library) queueFiles(id string, m Meta, p jobs.Priority) {
	l.makeCopies(id, m, p)
	l.queueStoryboard(id, p)
}

// makeCopies queues the copies a video needs. It skips videos that aren't
// shown: one waiting in the Inbox may never be published. A failed copy
// waits for RetryTranscode, or each rescan would try again.
func (l *Library) makeCopies(id string, m Meta, p jobs.Priority) {
	if !l.opt.Transcode {
		return
	}
	if _, shown := l.Get(id); !shown {
		return
	}
	if m.Web == "" && plan(m) != "" {
		queueUnlessFailed(l.webCopies, id, p)
	}
	if wantsLite(m) {
		queueUnlessFailed(l.lites, id, p)
	}
}

func queueUnlessFailed(queue *jobs.Queue, id string, p jobs.Priority) {
	if st := queue.Status(id); st == nil || st.State != "failed" {
		queue.AddAt(id, p)
	}
}

// transcodeStatus is nil once the copy is made.
func (l *Library) transcodeStatus(id string) *jobs.Status {
	if st := l.webCopies.Status(id); st != nil && st.State != "done" {
		return st
	}
	return nil
}

// RetryTranscode is for someone waiting for the copy.
func (l *Library) RetryTranscode(id string) {
	l.webCopies.Forget(id)
	if v, ok := l.Get(id); ok {
		l.makeCopies(id, v.Meta, jobs.PriorityWaiting)
	}
}

var errCopiesOff = usererr.Error("Making copies is turned off (MITUBE_TRANSCODE=off).")

// The copies are made one at a time each, so a big import doesn't swamp a
// small home server.
func (l *Library) makeWebCopyJob(id string) (any, error) {
	if !l.opt.Transcode {
		return nil, errCopiesOff
	}
	v, ok := l.Get(id)
	if !ok {
		return nil, nil
	}
	err := l.makeCopy(l.webCopies, v, WebFile, func(p probeResult, hdr bool, out string) []string {
		return webCopyArgs(v, p, hdr, out)
	})
	if err != nil {
		return nil, err
	}
	_, err = l.UpdateMeta(id, func(m *Meta) error { m.Web = WebFile; return nil })
	return nil, err
}

func (l *Library) makeLiteJob(id string) (any, error) {
	if !l.opt.Transcode {
		return nil, errCopiesOff
	}
	v, ok := l.Get(id)
	if !ok {
		return nil, nil
	}
	err := l.makeCopy(l.lites, v, LiteFile, func(p probeResult, hdr bool, out string) []string {
		return encodeArgs(v, p, hdr, liteEncoding, out)
	})
	if err != nil {
		return nil, err
	}
	_, err = l.UpdateMeta(id, func(m *Meta) error { m.Lite = LiteFile; return nil })
	return nil, err
}

// makeCopy has ffmpeg write a file made from the video (a copy, a
// storyboard) under a temporary name, then moves it into place, so a
// half-made one is never used.
func (l *Library) makeCopy(queue *jobs.Queue, v Video, file string, args func(p probeResult, toneMapHDR bool, out string) []string) error {
	p, err := probe(v.VideoFile())
	if err != nil {
		return err
	}
	tmp := filepath.Join(v.dir, "."+file+".tmp"+filepath.Ext(file))
	hdr := isHDR(p.Transfer)
	err = runFFmpeg(queue, v.ID, p.Duration, args(p, hdr, tmp))
	if err != nil && hdr {
		// Unusual HDR metadata can trip the tone mapper; a plain copy (colours
		// a bit flat) is better than none.
		log.Printf("library: tone-mapping %s failed (%v); retrying without", v.Path, err)
		err = runFFmpeg(queue, v.ID, p.Duration, args(p, false, tmp))
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(v.dir, file))
}

// encoding says how big and how sharp a re-encoded copy is.
type encoding struct {
	shortSide int // px
	crf       int // lower is sharper and bigger
}

var (
	webEncoding  = encoding{1080, 21} // 4K phone clips become 1080p
	liteEncoding = encoding{liteSide, 25}
)

func webCopyArgs(v Video, p probeResult, toneMapHDR bool, out string) []string {
	if plan(v.Meta) == "remux" {
		return append(copyArgs(v), "-c", "copy", "-f", "mp4", out)
	}
	return encodeArgs(v, p, toneMapHDR, webEncoding, out)
}

func copyArgs(v Video) []string {
	return []string{"-v", "error", "-y", "-nostats", "-progress", "pipe:1", "-i", v.VideoFile(),
		"-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "0", "-movflags", "+faststart"}
}

func encodeArgs(v Video, p probeResult, toneMapHDR bool, how encoding, out string) []string {
	args := copyArgs(v)
	// Portrait videos stay portrait.
	vf := fmt.Sprintf("scale='if(gte(iw,ih),-2,min(%[1]d,iw))':'if(gte(iw,ih),min(%[1]d,ih),-2)',format=yuv420p", how.shortSide)
	if toneMapHDR {
		vf = toneMap + vf
		// Label the result as standard (SDR) colour so players don't guess.
		args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709")
	}
	args = append(args, "-vf", vf, "-c:v", "libx264", "-preset", "veryfast", "-crf", strconv.Itoa(how.crf), "-profile:v", "high")
	if p.AudioCodec == "aac" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "160k")
	}
	return append(args, "-f", "mp4", out)
}

func runFFmpeg(queue *jobs.Queue, id string, duration float64, args []string) error {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	watchdog := time.AfterFunc(StallLimit, func() { cancel(ErrStalled) })
	defer watchdog.Stop()
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdout, _ := cmd.StdoutPipe()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := lowpriority.Start(cmd); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		watchdog.Reset(StallLimit)
		if us, ok := strings.CutPrefix(sc.Text(), "out_time_us="); ok && duration > 0 {
			if n, err := strconv.ParseFloat(us, 64); err == nil {
				queue.Progress(id, max(0, min(1, n/1e6/duration)))
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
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
