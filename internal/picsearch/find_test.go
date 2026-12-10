package picsearch

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"mitube/internal/ai"
	"mitube/internal/library"
)

func TestMatchesClearThreeLines(t *testing.T) {
	videos := []*video{{id: "sea"}, {id: "boat"}, {id: "far"}, {id: "none"}}
	for _, c := range []struct {
		name   string
		scores []float32
		mean   float32
		want   string
	}{
		{"near misses below the best are a tail", []float32{0.30, 0.26, 0.24, -1}, 0.1, "[boat sea]"},
		{"words that score high against everything", []float32{0.21, 0.20, 0.19, 0.15}, 0.13, "[]"},
		{"words that score low against everything", []float32{0.19, 0.17, 0.12, 0.05}, 0.05, "[sea]"},
		{"nothing shows them", []float32{0.15, 0.14, 0.13, 0.12}, 0.03, "[]"},
	} {
		best := make([]library.Sighting, len(c.scores))
		for i, s := range c.scores {
			best[i] = library.Sighting{At: float64(i), Score: s}
		}
		var ids []string
		for id := range matches(videos, best, c.mean) {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		if got := fmt.Sprint(ids); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func randomVector(r *rand.Rand, dims int) []float32 {
	v := make([]float32, dims)
	for i := range v {
		v[i] = float32(r.NormFloat64())
	}
	return v
}

func cosine(a, b []float32) float64 {
	var ab, aa, bb float64
	for i := range a {
		ab += float64(a[i]) * float64(b[i])
		aa += float64(a[i]) * float64(a[i])
		bb += float64(b[i]) * float64(b[i])
	}
	return ab / math.Sqrt(aa*bb)
}

func TestFingerprintsKeepSimilarity(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	worst := 0.0
	for range 1000 {
		a, b := randomVector(r, 512), randomVector(r, 512)
		for i := range b[:300] { // alike, as words and the picture they describe are
			b[i] = a[i] + b[i]/2
		}
		fa, fb := fingerprintOf(a), fingerprintOf(b)
		worst = max(worst, math.Abs(float64(similarity(fa, fb.numbers, fb.scale))-cosine(a, b)))
	}
	if worst > 0.005 {
		t.Errorf("similarity of fingerprints is off by up to %.4f", worst)
	}
}

func TestWordsAreAskedOnce(t *testing.T) {
	lib := openLibrary(t, t.TempDir())
	var clip fakeCLIP
	s := open(t, lib, clip.serve(t), t.TempDir())
	var wg sync.WaitGroup
	for range 10 { // the list and the filters' counts ask at once
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Find(context.Background(), "red"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	found(t, s, "red")
	if _, words := clip.asked(); words != 1 {
		t.Errorf("the service was asked %d times for the same words", words)
	}
	if got := found(t, Off(lib), "red"); got != nil {
		t.Errorf("found with search by pictures off: %v", got)
	}
}

func TestServiceDown(t *testing.T) {
	var asked atomic.Int32
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Error(w, "restarting", 503)
	}))
	defer down.Close()
	s := open(t, openLibrary(t, t.TempDir()), ai.Endpoint{URL: down.URL, Model: "test-model"}, t.TempDir())
	for _, words := range []string{"red", "red", "blue"} {
		if _, err := s.Find(context.Background(), words); !errors.Is(err, errService) {
			t.Errorf("%s: %v, want the service's failure", words, err)
		}
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("searches right after a failure asked the service again: %d", n)
	}
}

// A library of 500,000 frames: some 25,000 videos of about three minutes.
func BenchmarkFind500kFrames(b *testing.B) {
	const dims, perVideo = 512, 20
	r := rand.New(rand.NewPCG(3, 4))
	videos := make([]*video, 500_000/perVideo)
	for i := range videos {
		v := &video{id: fmt.Sprint(i)}
		for j := range perVideo {
			v.add(float32(j*every), fingerprintOf(randomVector(r, dims)))
		}
		videos[i] = v
	}
	query := fingerprintOf(randomVector(r, dims))
	b.ResetTimer()
	for range b.N {
		best, mean := bestFrames(query, videos)
		matches(videos, best, mean)
	}
}
