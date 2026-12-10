package library

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/jobs"
	"mitube/internal/usererr"
)

type probeResult struct {
	Duration               float64
	Width, Height          int
	VideoCodec, AudioCodec string
	Transfer               string // color transfer, e.g. "arib-std-b67" (HLG) or "smpte2084" (PQ) for HDR
	camera
}

// Every ffmpeg and ffprobe run has a time limit, or one file that stops
// answering (a dropped network share, a damaged video) would stall its whole
// queue. Quick jobs get a fixed limit. Long ones are stopped only when they
// stop making progress, because a big video on a slow machine takes hours;
// even then, the end of a copy (moving its index to the front, for quick
// starts) shows no progress while it rewrites a big file on a slow disk.
var (
	quickLimit = 2 * time.Minute
	StallLimit = 30 * time.Minute
)

var ErrStalled = errors.New("ffmpeg stopped making progress")

// quickCommand runs a job that takes seconds: reading a file's details, or
// one picture.
func quickCommand(name string, args ...string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), quickLimit)
	return exec.CommandContext(ctx, name, args...), cancel
}

func probe(file string) (probeResult, error) {
	cmd, cancel := quickCommand("ffprobe", "-v", "error",
		"-show_entries", "format=duration:format_tags:stream=codec_type,codec_name,width,height,color_transfer:stream_tags=handler_name",
		"-of", "json", file)
	defer cancel()
	out, err := cmd.Output()
	if err != nil {
		return probeResult{}, fmt.Errorf("ffprobe: %w", err)
	}
	var r struct {
		Format struct {
			Duration string
			Tags     map[string]string
		}
		Streams []struct {
			CodecType     string `json:"codec_type"`
			CodecName     string `json:"codec_name"`
			Width, Height int
			ColorTransfer string `json:"color_transfer"`
			Tags          map[string]string
		}
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return probeResult{}, err
	}
	p := probeResult{}
	p.Duration, _ = strconv.ParseFloat(r.Format.Duration, 64)
	tags := r.Format.Tags
	if tags == nil {
		tags = map[string]string{}
	}
	for _, s := range r.Streams {
		switch {
		case s.CodecType == "video" && p.VideoCodec == "" && s.CodecName != "mjpeg" && s.CodecName != "png":
			p.VideoCodec, p.Width, p.Height, p.Transfer = s.CodecName, s.Width, s.Height, s.ColorTransfer
			tags["handler_name"] = s.Tags["handler_name"]
		case s.CodecType == "audio" && p.AudioCodec == "":
			p.AudioCodec = s.CodecName
		}
	}
	if p.Duration == 0 || p.VideoCodec == "" {
		return p, fmt.Errorf("not a playable video")
	}
	p.camera = cameraInfo(tags, file)
	return p, nil
}

func isHDR(transfer string) bool { return transfer == "arib-std-b67" || transfer == "smpte2084" }

// toneMap converts HDR (most iPhone videos) to normal SDR colours; without
// it, frames and web copies look grey and washed out.
const toneMap = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709," +
	"tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,"

// squarePixels: tapes often have wide pixels (720×576 shown as 16:9); a
// picture's are square.
const squarePixels = "scale=trunc(iw*sar/2)*2:ih,setsar=1,"

func frameAt(video, thumb string, at float64, hdr bool) error {
	b, err := grab(video, at, squarePixels+Wide, hdr)
	if err != nil {
		return err
	}
	return atomicfile.Write(thumb, b, 0o644)
}

func grab(video string, at float64, vf string, hdr bool) ([]byte, error) {
	if hdr {
		vf = toneMap + vf
	}
	var stderr bytes.Buffer
	cmd, cancel := quickCommand("ffmpeg", "-v", "error", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", video,
		"-frames:v", "1", "-vf", vf, "-q:v", "3", "-f", "image2pipe", "-c:v", "mjpeg", "-")
	defer cancel()
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		if hdr { // odd HDR metadata: a plain frame beats none
			return grab(video, at, strings.TrimPrefix(vf, toneMap), false)
		}
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, stderr.Bytes())
	}
	return out, nil
}

// frameSource is the file to take pictures from, and whether they need
// tone-mapping: the web copy is already SDR; the original may be HDR.
func frameSource(v Video) (src string, hdr bool) {
	src = v.PlayFile()
	if v.Web == "" {
		p, _ := probe(src)
		hdr = isHDR(p.Transfer)
	}
	return src, hdr
}

// FrameFilters are the ffmpeg filters to try, in order, for a picture every
// so many seconds from the video's PlayFile, then vf, that looks as it
// should: wide pixels are squared, and HDR is tone-mapped, unless its
// metadata trips the tone mapper. Only the frames picked are converted.
func FrameFilters(v Video, every int, vf string) []string {
	pick := fmt.Sprintf("fps=1/%d,", every)
	if _, hdr := frameSource(v); hdr {
		return []string{pick + toneMap + squarePixels + vf, pick + squarePixels + vf}
	}
	return []string{pick + squarePixels + vf}
}

// Frame is a picture from a video, At seconds in.
type Frame struct {
	At   float64
	JPEG []byte
}

// Frames are n pictures spread evenly over the video.
func (l *Library) Frames(id string, n int) ([]Frame, error) {
	v, ok := l.Get(id)
	if !ok {
		return nil, ErrNotFound
	}
	src, hdr := frameSource(v)
	var frames []Frame
	for i := range n {
		at := v.Duration * (0.1 + 0.8*float64(i)/float64(max(1, n-1)))
		b, err := grab(src, at, squarePixels+"scale='min(512,iw)':-2", hdr)
		if err != nil && len(frames) > 0 {
			break // past the picture's end: the sound may run on after it
		}
		if err != nil {
			return nil, err
		}
		frames = append(frames, Frame{at, b})
	}
	return frames, nil
}

const (
	Wide   = "scale='min(1280,iw)':-2"                                          // thumbnails
	Square = "crop='min(iw,ih)':'min(iw,ih)',scale='min(512,iw)':'min(512,ih)'" // profile photos
)

// SaveImage accepts any picture format ffmpeg reads; going through ffmpeg
// also guarantees the result really is an image.
func SaveImage(r io.Reader, dest, vf string) error {
	src, err := os.CreateTemp(filepath.Dir(dest), ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(src.Name())
	_, err = io.Copy(src, r)
	src.Close()
	if err != nil {
		return err
	}
	tmp := dest + ".tmp.jpg"
	cmd, cancel := quickCommand("ffmpeg", "-v", "error", "-y", "-i", src.Name(), "-frames:v", "1", "-vf", vf, "-q:v", "3", tmp)
	defer cancel()
	if cmd.Run() != nil {
		os.Remove(tmp)
		return usererr.Error("That file doesn't look like a picture.")
	}
	return os.Rename(tmp, dest)
}

// probeJob only touches the fields it owns, through UpdateMeta or EditMeta,
// so it can't undo an edit or a finished web copy made meanwhile.
func (l *Library) probeJob(id string) (any, error) {
	v, ok := l.Find(id)
	if !ok {
		return nil, nil
	}
	p, err := probe(v.VideoFile())
	if err != nil {
		log.Printf("library: probe %s: %v", v.Path, err)
	} else if needsProbe(v.Meta) {
		improve := func(m *Meta) error {
			applyProbe(m, p)
			l.refineTitle(&v, m)
			return nil
		}
		var updated Video
		if v.Probed == 0 { // a new video's first reading fills in its details; reading one again changes them
			updated, err = l.UpdateMeta(id, improve)
		} else {
			updated, err = l.EditMeta(id, ByMiTube(), improve)
		}
		if err != nil {
			log.Printf("library: saving what was read from %s: %v", v.Path, err)
		} else {
			v = updated
		}
	}
	var thumbErr error
	if v.Thumb == "" {
		// 20% in is usually past fade-ins and titles.
		if thumbErr = frameAt(v.VideoFile(), v.ThumbFile(), v.Duration*0.2, isHDR(p.Transfer)); thumbErr == nil {
			l.refreshed(id)
		}
	}
	// The files an upload needs are as urgent as reading it; those of a
	// task run's video are only upkeep.
	l.queueFiles(id, v.Meta, max(l.probes.Priority(id), jobs.PriorityUpkeep))
	l.fingerprintIfNew(id, v.Meta)
	if thumbErr != nil {
		return nil, fmt.Errorf("thumbnail: %w", thumbErr)
	}
	return nil, nil
}

func needsProbe(m Meta) bool { return m.Duration == 0 || m.VideoCodec == "" || m.Probed < probeVersion }

// applyProbe: the camera's filming date replaces a guessed one, and makes
// a month, year or span exact when it falls inside; a digitized film's
// "camera" date is the day it was digitized, which never does.
func applyProbe(m *Meta, p probeResult) {
	if p.Date != "" && (m.DateGuessed || within(p.Date, m.Date)) {
		m.Date, m.DateGuessed = p.Date, false
	}
	m.Duration, m.Width, m.Height = p.Duration, p.Width, p.Height
	m.VideoCodec, m.AudioCodec = p.VideoCodec, p.AudioCodec
	m.Camera, m.Location = cmp.Or(m.Camera, p.Camera), cmp.Or(m.Location, p.Location)
	m.Place = cmp.Or(m.Place, p.Place)
	m.Probed = probeVersion
}
