package faces

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/jpeg"
	"io"
	"maps"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"mitube/internal/ai"
	"mitube/internal/library"
	"mitube/internal/lowpriority"
	"mitube/internal/randid"
)

const (
	version      = 3 // of faces.json's layout
	spansVersion = 3 // the first layout with the stretches on screen
	every        = 2 // seconds between frames looked at
	// Sightings up to this far apart are one stretch on screen: a face
	// looked away for a moment.
	sameStretch = 2 * every
	// Smaller faces give unreliable embeddings: pixels in a frame at most
	// 1280 wide.
	minSide = 40
	// The same person within one video, across frames. Lower than across
	// videos: light, angle and age change less within one.
	sameInVideo = 0.45
	// One sighting of a small face is usually someone in the background.
	minSeen, bigSide = 2, 90
	thumbSide        = 160 // px, each face in faces.jpg
	// faces.jpg is a grid: JPEG can't be wider or taller than 65,535 px.
	columns = 16
	// A crowd on a long tape: beyond these, newcomers are left out, so a
	// scan's memory and time stay bounded.
	maxTracks, maxFaces = 400, 1000
)

// File is faces.json, next to the video. Faces keep their order, so a
// face's index also finds its picture in faces.jpg. Videos scanned with
// another model keep their faces: they are only never compared with these.
type File struct {
	Version int    `json:"version"`
	Model   string `json:"model"`
	// New with each scan, which numbers the faces anew: a face is only
	// found by its number along with its scan's stamp. Files from before
	// stamps have none.
	Scan  string   `json:"scan,omitempty"`
	Faces []Face   `json:"faces"`
	Added []string `json:"added,omitempty"` // names MiTube put in meta.json, so undoing removes only those
}

// Face is one person's appearance in a video, however many frames long.
type Face struct {
	At   float64 `json:"at"` // seconds: the clearest sighting, the one pictured
	From float64 `json:"from"`
	To   float64 `json:"to"`
	// When it's on screen: [from, to] in seconds. Version 2 files have only
	// From and To, the first and last sighting.
	Spans  [][2]float64 `json:"spans,omitempty"`
	Seen   int          `json:"seen"` // frames it was found in
	Side   int          `json:"side"` // px, the face's size at its clearest
	Vector vector       `json:"vector"`
	Person string       `json:"person,omitempty"` // confirmed by someone
	// Names someone said it isn't, so they aren't suggested again.
	Not     []string `json:"not,omitempty"`
	Ignored bool     `json:"ignored,omitempty"` // a stranger, or not a face
}

// vector is stored as base64 float32s: a third of the size of JSON numbers.
type vector []float32

func (v vector) MarshalJSON() ([]byte, error) {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return []byte(`"` + base64.StdEncoding.EncodeToString(b) + `"`), nil
}

func (v *vector) UnmarshalJSON(data []byte) error {
	s, err := strconv.Unquote(string(data))
	if err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	*v = make(vector, len(b)/4)
	for i := range *v {
		(*v)[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return nil
}

type track struct {
	sum      []float32
	vec      vector // sum, normalized
	from, to float64
	seen     int
	best     float64 // clearness of the pictured sighting
	at       float64
	side     int
	thumb    *image.RGBA
	frames   map[int]bool
}

func (t *track) add(v vector) {
	for i, x := range v {
		t.sum[i] += x
	}
	t.vec = normalized(t.sum)
}

func (t *track) absorb(o *track) {
	t.add(o.sum)
	for i := range o.frames {
		t.frames[i] = true
	}
	t.from, t.to, t.seen = min(t.from, o.from), max(t.to, o.to), t.seen+o.seen
	if o.best > t.best {
		t.best, t.at, t.side, t.thumb = o.best, o.at, o.side, o.thumb
	}
}

// stretches are when the track is on screen. Each frame it's in stands for
// the moments up to halfway to the frames either side.
func (t *track) stretches(length float64) [][2]float64 {
	const half = float64(every) / 2
	var out [][2]float64
	last := math.Inf(-1)
	for _, i := range slices.Sorted(maps.Keys(t.frames)) {
		at := float64(i * every)
		if at-last > sameStretch {
			out = append(out, [2]float64{max(0, at-half), 0})
		}
		out[len(out)-1][1] = at + half
		last = at
	}
	for i := range out {
		out[i][1] = max(out[i][0], math.Round(min(out[i][1], length)*10)/10)
	}
	return out
}

// scan finds the faces in a video and groups each person's sightings.
// thumbs are the faces' pictures, in the same order.
func scan(ctx context.Context, api ai.Endpoint, v library.Video) (f File, thumbs []*image.RGBA, err error) {
	for _, vf := range library.FrameFilters(v, fmt.Sprintf("fps=1/%d,scale='min(1280,iw)':-2", every)) {
		if f, thumbs, err = scanWith(ctx, api, v.PlayFile(), vf, v.Duration); err == nil || errors.Is(err, errService) {
			break
		}
	}
	return f, thumbs, err
}

func scanWith(ctx context.Context, api ai.Endpoint, file, vf string, length float64) (File, []*image.RGBA, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	watchdog := time.AfterFunc(library.StallLimit, func() { cancel(library.ErrStalled) })
	defer watchdog.Stop()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", file,
		"-an", "-sn", "-dn", "-vf", vf, "-f", "image2pipe", "-c:v", "ppm", "-")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return File{}, nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := lowpriority.Start(cmd); err != nil {
		return File{}, nil, err
	}

	var tracks []*track
	dims := 0 // every vector must be as long as the first
	r := bufio.NewReaderSize(out, 1<<20)
	var last uint64
	looked := -1 // the last frame sent to the service
	var failed error
	for i := 0; failed == nil; i++ {
		frame, err := readPPM(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			failed = fmt.Errorf("reading frames: %w", err)
			break
		}
		watchdog.Reset(library.StallLimit)
		// Long gaps between keyframes repeat the same picture, and whoever
		// is in it is still on screen.
		h := fnv.New64a()
		h.Write(frame.Pix)
		if sum := h.Sum64(); sum == last {
			for _, t := range tracks {
				if t.frames[looked] {
					t.frames[i] = true
				}
			}
			continue
		}
		last, looked = h.Sum64(), i
		var buf bytes.Buffer
		jpeg.Encode(&buf, frame, &jpeg.Options{Quality: 90})
		found, err := detect(ctx, api, buf.Bytes())
		if err != nil {
			failed = err
			break
		}
		for _, d := range found {
			if dims == 0 {
				dims = len(d.vector)
			}
			if len(d.vector) != dims {
				failed = fmt.Errorf("%w: face signatures of different lengths from %s", errService, api.Host())
				break
			}
			if b, ok := d.box.inside(frame.Bounds()); ok && b.side() >= minSide {
				d.box = b
				follow(&tracks, d, i, frame)
			}
		}
	}
	if failed != nil {
		cmd.Process.Kill()
	}
	waited := cmd.Wait()
	switch {
	case ctx.Err() != nil: // stopped, so whatever failed after is no news
		return File{}, nil, context.Cause(ctx)
	case failed != nil:
		return File{}, nil, failed
	case waited != nil:
		return File{}, nil, fmt.Errorf("ffmpeg: %v: %s", waited, library.LastLine(stderr.String()))
	}

	kept := slices.DeleteFunc(merge(tracks), func(t *track) bool { return t.seen < minSeen && t.side < bigSide })
	if len(kept) > maxFaces {
		clearest := slices.Clone(kept)
		slices.SortFunc(clearest, func(a, b *track) int { return cmp.Compare(float64(b.seen)*b.best, float64(a.seen)*a.best) })
		keep := map[*track]bool{}
		for _, t := range clearest[:maxFaces] {
			keep[t] = true
		}
		kept = slices.DeleteFunc(kept, func(t *track) bool { return !keep[t] })
	}
	f := File{Version: version, Model: api.Model, Scan: randid.New(""), Faces: []Face{}}
	thumbs := make([]*image.RGBA, 0, len(kept))
	for _, t := range kept {
		f.Faces = append(f.Faces, Face{At: t.at, From: t.from, To: t.to, Spans: t.stretches(length), Seen: t.seen, Side: t.side, Vector: t.vec})
		thumbs = append(thumbs, t.thumb)
	}
	return f, thumbs, nil
}

// inside clips a box to the frame; false for one that isn't a real box.
func (b box) inside(r image.Rectangle) (box, bool) {
	for _, x := range []float64{b.X1, b.Y1, b.X2, b.Y2} {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return b, false
		}
	}
	c := box{max(b.X1, float64(r.Min.X)), max(b.Y1, float64(r.Min.Y)), min(b.X2, float64(r.Max.X)), min(b.Y2, float64(r.Max.Y))}
	return c, c.X2 > c.X1 && c.Y2 > c.Y1
}

// follow adds a sighting in frame i to the track of the same person, or
// starts one. Two faces in one frame are two people.
func follow(tracks *[]*track, d detection, i int, frame *image.RGBA) {
	at := float64(i * every)
	var t *track
	best := sameInVideo
	for _, c := range *tracks {
		if s := similarity(c.vec, d.vector); s >= best && !c.frames[i] {
			t, best = c, s
		}
	}
	if t == nil {
		if len(*tracks) >= maxTracks {
			return
		}
		t = &track{sum: make([]float32, len(d.vector)), from: at, frames: map[int]bool{}}
		*tracks = append(*tracks, t)
	}
	t.add(d.vector)
	t.frames[i] = true
	t.to, t.seen = at, t.seen+1
	if clear := d.score * d.box.side(); clear > t.best || t.thumb == nil {
		t.best, t.at, t.side = clear, at, int(d.box.side())
		t.thumb = crop(frame, d.box)
	}
}

// merge joins the tracks of one person that follow kept apart (a turned
// head, a blurry frame), never two seen in the same frame.
func merge(tracks []*track) []*track {
	for {
		a, b, best := -1, -1, sameInVideo
		for i := range tracks {
			for j := i + 1; j < len(tracks); j++ {
				if s := similarity(tracks[i].vec, tracks[j].vec); s >= best && !overlap(tracks[i], tracks[j]) {
					a, b, best = i, j, s
				}
			}
		}
		if a < 0 {
			return tracks
		}
		tracks[a].absorb(tracks[b])
		tracks = slices.Delete(tracks, b, b+1)
	}
}

func overlap(a, b *track) bool {
	for i := range a.frames {
		if b.frames[i] {
			return true
		}
	}
	return false
}

// readPPM reads one P6 image, as ffmpeg writes them.
func readPPM(r *bufio.Reader) (*image.RGBA, error) {
	var w, h, maxval int
	if _, err := fmt.Fscanf(r, "P6\n%d %d\n%d", &w, &h, &maxval); err != nil {
		if err == io.ErrUnexpectedEOF {
			err = io.EOF
		}
		return nil, err
	}
	if _, err := r.ReadByte(); err != nil || maxval != 255 || w <= 0 || h <= 0 || w*h > 1<<24 {
		return nil, fmt.Errorf("unexpected frame %dx%d/%d", w, h, maxval)
	}
	rgb := make([]byte, w*h*3)
	if _, err := io.ReadFull(r, rgb); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, j := 0, 0; i < len(rgb); i, j = i+3, j+4 {
		img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = rgb[i], rgb[i+1], rgb[i+2], 255
	}
	return img, nil
}
