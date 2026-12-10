package picsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"slices"
	"time"
)

// errService marks a failure of the service, not of the video: the
// service may be restarting, so the video is worth trying again.
var errService = errors.New("the picture search service failed")

const (
	pictureTimeout = 2 * time.Minute  // the first call loads the model
	wordsTimeout   = 30 * time.Second // someone is waiting; the first call loads the model
)

// picturePrint asks the service for the fingerprint of a frame.
func (s *Service) picturePrint(ctx context.Context, jpeg []byte) ([]float32, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	entries, _ := json.Marshal(map[string]any{"clip": map[string]any{"visual": map[string]any{"modelName": s.api.Model}}})
	w.WriteField("entries", string(entries))
	part, _ := w.CreateFormFile("image", "frame.jpg")
	part.Write(jpeg)
	w.Close()
	ctx, cancel := context.WithTimeout(ctx, pictureTimeout)
	defer cancel()
	return s.predict(ctx, w.FormDataContentType(), &body)
}

// wordsPrint asks the service for the fingerprint of words. Models that
// need to be told the language (NLLB) get the library's.
func (s *Service) wordsPrint(ctx context.Context, words string) ([]float32, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	entries, _ := json.Marshal(map[string]any{"clip": map[string]any{"textual": map[string]any{
		"modelName": s.api.Model, "options": map[string]any{"language": s.lib.Language()}}}})
	w.WriteField("entries", string(entries))
	w.WriteField("text", words)
	w.Close()
	ctx, cancel := context.WithTimeout(ctx, wordsTimeout)
	defer cancel()
	return s.predict(ctx, w.FormDataContentType(), &body)
}

// predict sends Immich's machine-learning service a form, and reads the
// fingerprint it answers with.
func (s *Service) predict(ctx context.Context, contentType string, body io.Reader) ([]float32, error) {
	var out struct {
		Clip string `json:"clip"` // a JSON array inside a string
	}
	if err := s.api.Post(ctx, "/predict", contentType, body, &out); err != nil {
		return nil, fmt.Errorf("%w: %w", errService, err)
	}
	var v []float32
	if err := json.Unmarshal([]byte(out.Clip), &v); err != nil || len(v) < 64 || len(v) > 4096 ||
		slices.ContainsFunc(v, func(x float32) bool { return math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) }) {
		return nil, fmt.Errorf("%w: unreadable fingerprint from %s", errService, s.api.Host())
	}
	return v, nil
}

// fingerprint is a CLIP vector, normalized, as small whole numbers: a
// quarter of the size of floats and quicker to compare, for a change in
// similarity of about 0.001.
type fingerprint struct {
	scale   float32 // what one stands for
	numbers []int8
}

func fingerprintOf(v []float32) fingerprint {
	var sum float64
	var top float32
	for _, x := range v {
		sum += float64(x) * float64(x)
		top = max(top, x, -x)
	}
	f := fingerprint{numbers: make([]int8, len(v))}
	if top == 0 {
		return f
	}
	step := top / 127
	for i, x := range v {
		f.numbers[i] = int8(math.Round(float64(x / step)))
	}
	f.scale = step / float32(math.Sqrt(sum))
	return f
}

// similarity of two fingerprints, given as numbers and scale: 1 is the
// same, 0 unrelated.
func similarity(a fingerprint, b []int8, bScale float32) float32 {
	return float32(dot(a.numbers, b)) * a.scale * bScale
}

// dot of two lists as long as a. Four sums at once run faster, as a search
// goes through every frame of the library.
func dot(a, b []int8) int32 {
	b = b[:len(a)]
	var s0, s1, s2, s3 int32
	i := 0
	for ; i+4 <= len(a); i += 4 {
		s0 += int32(a[i]) * int32(b[i])
		s1 += int32(a[i+1]) * int32(b[i+1])
		s2 += int32(a[i+2]) * int32(b[i+2])
		s3 += int32(a[i+3]) * int32(b[i+3])
	}
	for ; i < len(a); i++ {
		s0 += int32(a[i]) * int32(b[i])
	}
	return s0 + s1 + s2 + s3
}
