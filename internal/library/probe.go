package library

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"mitube/internal/usererr"
)

type probeResult struct {
	Duration               float64
	Width, Height          int
	VideoCodec, AudioCodec string
	Transfer               string // color transfer, e.g. "arib-std-b67" (HLG) or "smpte2084" (PQ) for HDR
	camera                        // what the camera recorded about the filming (metadata.go)
}

func probe(file string) (probeResult, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration:format_tags:stream=codec_type,codec_name,width,height,color_transfer:stream_tags=handler_name",
		"-of", "json", file).Output()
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

// frameAt saves the frame at `at` seconds as a JPEG thumbnail. New
// thumbnails are taken 20% in, which is usually past fade-ins and titles.
func frameAt(video, thumb string, at float64, hdr bool) error {
	vf := "scale='min(1280,iw)':-2"
	if hdr {
		vf = toneMap + vf
	}
	tmp := thumb + ".tmp.jpg"
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", video,
		"-frames:v", "1", "-vf", vf, "-q:v", "3", tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tmp)
		if hdr { // odd HDR metadata: a plain frame beats no thumbnail
			return frameAt(video, thumb, at, false)
		}
		return fmt.Errorf("ffmpeg: %w: %s", err, out)
	}
	return os.Rename(tmp, thumb)
}

// Image shapes for SaveImage.
const (
	Wide   = "scale='min(1280,iw)':-2"                                          // thumbnails
	Square = "crop='min(iw,ih)':'min(iw,ih)',scale='min(512,iw)':'min(512,ih)'" // profile photos
)

// SaveImage converts an uploaded picture (any format ffmpeg reads) into a
// JPEG at dest, shaped by vf (Wide or Square). Going through ffmpeg also
// guarantees the result really is an image.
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
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-i", src.Name(), "-frames:v", "1", "-vf", vf, "-q:v", "3", tmp)
	if cmd.Run() != nil {
		os.Remove(tmp)
		return usererr.Error("That file doesn't look like a picture.")
	}
	return os.Rename(tmp, dest)
}
