package faces

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Endpoint is Immich's machine-learning service: an Immich install's own
// (immich-machine-learning, port 3003) or one run just for MiTube.
type Endpoint struct {
	URL   string
	Model string // e.g. buffalo_l, Immich's default
}

func (e Endpoint) Enabled() bool { return e.URL != "" }

func (e Endpoint) Host() string {
	if u, err := url.Parse(e.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return e.URL
}

const (
	minScore    = 0.7 // Immich's default: lower finds faces in wallpaper and knots in wood
	maxPerFrame = 50  // a crowd: the faces beyond are too small to tell apart anyway
)

var client = &http.Client{Timeout: 2 * time.Minute} // the first call loads the model

type detection struct {
	box    box
	score  float64
	vector vector
}

type box struct{ X1, Y1, X2, Y2 float64 }

func (b box) side() float64 { return min(b.X2-b.X1, b.Y2-b.Y1) }

func (e Endpoint) ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimSuffix(e.URL, "/")+"/ping", nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", e.Host(), res.Status)
	}
	return nil
}

func (e Endpoint) detect(ctx context.Context, jpeg []byte) ([]detection, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	slot := func(opts any) map[string]any { return map[string]any{"modelName": e.Model, "options": opts} }
	entries, _ := json.Marshal(map[string]any{"facial-recognition": map[string]any{
		"detection":   slot(map[string]any{"minScore": minScore}),
		"recognition": slot(map[string]any{}),
	}})
	w.WriteField("entries", string(entries))
	part, _ := w.CreateFormFile("image", "frame.jpg")
	part.Write(jpeg)
	w.Close()

	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimSuffix(e.URL, "/")+"/predict", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s: %.200s", e.Host(), res.Status, b)
	}
	var out struct {
		Faces []struct {
			Box       box     `json:"boundingBox"`
			Score     float64 `json:"score"`
			Embedding string  `json:"embedding"` // a JSON array inside a string
		} `json:"facial-recognition"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", e.Host(), err)
	}
	found := make([]detection, 0, len(out.Faces))
	for _, f := range out.Faces[:min(len(out.Faces), maxPerFrame)] {
		var v []float32
		if err := json.Unmarshal([]byte(f.Embedding), &v); err != nil || len(v) < 64 || len(v) > 4096 ||
			slices.ContainsFunc(v, func(x float32) bool { return math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) }) {
			return nil, fmt.Errorf("%s: unreadable face signature", e.Host())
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
