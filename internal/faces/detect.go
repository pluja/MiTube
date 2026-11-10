package faces

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime/multipart"
	"slices"
	"time"

	"mitube/internal/ai"
)

const (
	minScore    = 0.7 // Immich's default: lower finds faces in wallpaper and knots in wood
	maxPerFrame = 50  // a crowd: the faces beyond are too small to tell apart anyway
)

type detection struct {
	box    box
	score  float64
	vector vector
}

type box struct{ X1, Y1, X2, Y2 float64 }

func (b box) side() float64 { return min(b.X2-b.X1, b.Y2-b.Y1) }

// errService marks a failure of the face service, not of the video: the
// service may be restarting, so the video is worth trying again.
var errService = errors.New("the face service failed")

// detect finds the faces in one frame, with Immich's machine-learning
// service: an Immich install's own (immich-machine-learning, port 3003) or
// one run just for MiTube.
func detect(ctx context.Context, api ai.Endpoint, jpeg []byte) ([]detection, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	slot := func(opts any) map[string]any { return map[string]any{"modelName": api.Model, "options": opts} }
	entries, _ := json.Marshal(map[string]any{"facial-recognition": map[string]any{
		"detection":   slot(map[string]any{"minScore": minScore}),
		"recognition": slot(map[string]any{}),
	}})
	w.WriteField("entries", string(entries))
	part, _ := w.CreateFormFile("image", "frame.jpg")
	part.Write(jpeg)
	w.Close()

	var out struct {
		Faces []struct {
			Box       box     `json:"boundingBox"`
			Score     float64 `json:"score"`
			Embedding string  `json:"embedding"` // a JSON array inside a string
		} `json:"facial-recognition"`
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute) // the first call loads the model
	defer cancel()
	if err := api.Post(ctx, "/predict", w.FormDataContentType(), &body, &out); err != nil {
		return nil, fmt.Errorf("%w: %w", errService, err)
	}
	found := make([]detection, 0, len(out.Faces))
	for _, f := range out.Faces[:min(len(out.Faces), maxPerFrame)] {
		var v []float32
		if err := json.Unmarshal([]byte(f.Embedding), &v); err != nil || len(v) < 64 || len(v) > 4096 ||
			slices.ContainsFunc(v, func(x float32) bool { return math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) }) {
			return nil, fmt.Errorf("%w: unreadable face signature from %s", errService, api.Host())
		}
		found = append(found, detection{box: f.Box, score: f.Score, vector: normalized(v)})
	}
	return found, nil
}

func normalized(v []float32) vector {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	n := float32(1 / math.Sqrt(max(sum, 1e-12)))
	out := make(vector, len(v))
	for i, x := range v {
		out[i] = x * n
	}
	return out
}

// similarity of two normalized vectors: 1 is the same face, around 0 strangers.
func similarity(a, b vector) float64 {
	n := min(len(a), len(b))
	a, b = a[:n], b[:n]
	var s0, s1, s2, s3 float32 // four sums: faster, as this runs millions of times
	i := 0
	for ; i+4 <= n; i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	for ; i < n; i++ {
		s0 += a[i] * b[i]
	}
	return float64(s0 + s1 + s2 + s3)
}
