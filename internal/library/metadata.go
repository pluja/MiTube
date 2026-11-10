package library

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mitube/internal/places"
)

// probeVersion goes up whenever probing learns something new, so videos
// probed by an older MiTube are read once more.
const probeVersion = 4

type camera struct {
	Date     string // YYYY-MM-DD in the camera's own time zone, "" if unknown
	Camera   string // "Apple iPhone 15 Pro", "GoPro", "Sony"
	Location string // ISO 6709, e.g. "+35.5138+024.0180/"
	Place    string // town at Location: "Chaniá, Greece"
}

func cameraInfo(tags map[string]string, file string) camera {
	c := camera{Date: filmedOn(tags), Camera: cameraName(tags)}
	for _, k := range []string{"com.apple.quicktime.location.ISO6709", "location"} {
		if lat, lon, ok := places.ParseISO6709(tags[k]); ok {
			c.Location, c.Place = tags[k], places.Near(lat, lon)
			break
		}
	}
	if c.Date == "" || c.Camera == "" {
		if ext := strings.ToLower(filepath.Ext(file)); ext == ".mts" || ext == ".m2ts" {
			date, make := avchdInfo(file)
			c.Date = cmp.Or(c.Date, date)
			c.Camera = cmp.Or(c.Camera, make)
		}
	}
	return c
}

// filmedOn prefers Apple's date, stored in local time with its time zone,
// over the UTC creation_time: a clip filmed at 23:30 belongs to that day,
// wherever the server is.
func filmedOn(tags map[string]string) string {
	// ffprobe joins a key's repeated values with ";".
	first := func(key string) string { v, _, _ := strings.Cut(tags[key], ";"); return v }
	if t, err := time.Parse("2006-01-02T15:04:05-0700", first("com.apple.quicktime.creationdate")); err == nil {
		return plausible(t)
	}
	if t, err := time.Parse(time.RFC3339Nano, first("creation_time")); err == nil {
		return plausible(t.Local())
	}
	return ""
}

// plausible rejects the dates of cameras whose clock was never set.
func plausible(t time.Time) string {
	if t.Year() < 1980 || t.After(time.Now().Add(48*time.Hour)) {
		return ""
	}
	return t.Format(time.DateOnly)
}

func cameraName(tags map[string]string) string {
	for _, k := range [][2]string{
		{"com.apple.quicktime.make", "com.apple.quicktime.model"},
		{"com.android.manufacturer", "com.android.model"},
		{"make", "model"},
	} {
		make, model := strings.TrimSpace(tags[k[0]]), strings.TrimSpace(tags[k[1]])
		switch {
		case model != "" && strings.HasPrefix(strings.ToLower(model), strings.ToLower(make)):
			return model // "Canon Canon EOS R6" → "Canon EOS R6"
		case make != "" || model != "":
			return strings.TrimSpace(make + " " + model)
		}
	}
	switch {
	case strings.Contains(tags["handler_name"], "GoPro"):
		return "GoPro"
	case strings.HasPrefix(tags["encoder"], "DJI"):
		return "DJI"
	}
	return ""
}

// AVCHD camcorders (.MTS) keep the date and maker in an "MDPM" block in
// the video stream itself, where ffprobe doesn't look. It sits in the
// first frames, so reading the start of the file is enough.
var mdpmID = append([]byte{0x17, 0xee, 0x8c, 0x60, 0xf8, 0x4d, 0x11, 0xd9, 0x8c, 0xd6, 0x08, 0x00, 0x20, 0x0c, 0x9a, 0x66}, "MDPM"...)

var avchdMakers = map[int]string{0x0103: "Panasonic", 0x0108: "Sony", 0x1011: "Canon", 0x1104: "JVC"}

func avchdInfo(file string) (date, maker string) {
	f, err := os.Open(file)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	buf, _ := io.ReadAll(io.LimitReader(f, 4<<20))
	return parseMDPM(buf)
}

func parseMDPM(buf []byte) (date, maker string) {
	i := bytes.Index(buf, mdpmID)
	if i < 0 {
		return "", ""
	}
	b := unescapeNAL(buf[i+len(mdpmID) : min(len(buf), i+len(mdpmID)+512)])
	if len(b) == 0 {
		return "", ""
	}
	n := int(b[0])
	var day, clock []byte
	for e := 0; e < n && 1+e*5+5 <= len(b); e++ {
		tag, v := b[1+e*5], b[2+e*5:6+e*5]
		switch tag {
		case 0x18: // time zone, year (2 BCD bytes), month
			day = v
		case 0x19: // day, hour, minute, second
			clock = v
		case 0xe0: // maker code
			maker = avchdMakers[int(v[0])<<8|int(v[1])]
		}
	}
	if day != nil && clock != nil {
		t, err := time.Parse(time.DateOnly, fmt.Sprintf("%02x%02x-%02x-%02x", day[1], day[2], day[3], clock[0]))
		if err == nil {
			date = plausible(t)
		}
	}
	return date, maker
}

// unescapeNAL removes H.264 emulation-prevention bytes (00 00 03 → 00 00).
func unescapeNAL(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if i >= 2 && b[i] == 3 && b[i-1] == 0 && b[i-2] == 0 {
			continue
		}
		out = append(out, b[i])
	}
	return out
}
