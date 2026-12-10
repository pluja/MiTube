package picsearch

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"slices"
	"sync"
	"time"

	"mitube/internal/library"
)

// A video matches when its best frame clears three lines, tuned on home
// movies with XLM-Roberta-Base-ViT-B-32: there, words score about 0.1
// against frames they don't describe, and 0.19 to 0.25 against those they
// do.
const (
	// lift: above the words' average over all frames. Some words ("bus",
	// a name) score higher against everything, so one line for all words
	// would find those in any picture.
	lift = 0.09
	// floor: words that score low against everything still need this.
	floor = 0.18
	// margin: further below the best match is a long tail of near misses.
	margin = 0.05
)

// Find is, for each video whose pictures show what the words describe,
// its frame most like them. Nothing is found with the service off, or
// without words.
func (s *Service) Find(ctx context.Context, words string) (map[string]library.Sighting, error) {
	if !s.Enabled() || words == "" {
		return nil, nil
	}
	query, err := s.recent.print(ctx, words)
	if err != nil {
		return nil, err
	}
	videos, dims := s.snapshot()
	if dims != 0 && len(query.numbers) != dims {
		return nil, fmt.Errorf("%w: the words' fingerprint has %d numbers, the pictures' %d", errService, len(query.numbers), dims)
	}
	best, mean := bestFrames(query, videos)
	return matches(videos, best, mean), nil
}

// bestFrames is each video's frame most like the query, and the average
// score of all frames. The videos are shared out among the processors: a
// big library has a million frames.
func bestFrames(query fingerprint, videos []*video) (best []library.Sighting, mean float32) {
	best = make([]library.Sighting, len(videos))
	workers := min(runtime.GOMAXPROCS(0), 1+len(videos)/256)
	sums := make([]float64, workers)
	frames := make([]int, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var sum float64
			n := 0
			for i := w; i < len(videos); i += workers {
				var total float32
				best[i], total = videos[i].best(query)
				sum += float64(total)
				n += len(videos[i].at)
			}
			sums[w], frames[w] = sum, n
		}()
	}
	wg.Wait()
	var sum float64
	n := 0
	for w := range workers {
		sum += sums[w]
		n += frames[w]
	}
	return best, float32(sum / float64(max(1, n)))
}

// best is the frame most like the query, with a score of -1 without
// frames, and the sum of all frames' scores.
func (v *video) best(query fingerprint) (found library.Sighting, sum float32) {
	dims := len(query.numbers)
	found.Score = -1
	for i := range v.at {
		score := similarity(query, v.numbers[i*dims:(i+1)*dims], v.scale[i])
		sum += score
		if score > found.Score {
			found = library.Sighting{At: float64(v.at[i]), Score: score}
		}
	}
	return found, sum
}

// matches are the videos whose best frame clears the lines: see lift,
// floor and margin.
func matches(videos []*video, best []library.Sighting, mean float32) map[string]library.Sighting {
	top := float32(0)
	for _, b := range best {
		top = max(top, b.Score)
	}
	line := max(floor, mean+lift, top-margin)
	out := map[string]library.Sighting{}
	for i, b := range best {
		if b.Score >= line {
			out[videos[i].id] = b
		}
	}
	return out
}

// recentWords remembers the fingerprints of words searched for lately:
// paging through results, and the filters' counts, ask for the same words
// again, and the service takes a moment to answer.
type recentWords struct {
	fetch func(ctx context.Context, words string) ([]float32, error)

	mu         sync.Mutex
	asked      map[string]*asked
	order      []string // of asked, oldest first
	quietUntil time.Time
}

type asked struct {
	ready chan struct{}
	print fingerprint
	err   error
}

const (
	remembered = 500
	// After the service fails, searches don't wait for it for this long:
	// each would wait until it timed out.
	quietFor = time.Minute
)

// print is the fingerprint of the words, asked of the service once however
// many searches want it at the same time.
func (r *recentWords) print(ctx context.Context, words string) (fingerprint, error) {
	r.mu.Lock()
	a := r.asked[words]
	if a == nil {
		if time.Now().Before(r.quietUntil) {
			r.mu.Unlock()
			return fingerprint{}, fmt.Errorf("%w a moment ago", errService)
		}
		a = &asked{ready: make(chan struct{})}
		r.remember(words, a)
		go r.ask(words, a)
	}
	r.mu.Unlock()
	select {
	case <-a.ready:
		return a.print, a.err
	case <-ctx.Done():
		return fingerprint{}, ctx.Err()
	}
}

// ask: a search that gives up doesn't stop it, as others may be waiting.
func (r *recentWords) ask(words string, a *asked) {
	numbers, err := r.fetch(context.Background(), words)
	if err == nil {
		a.print = fingerprintOf(numbers)
	} else {
		log.Printf("picsearch: %v", err)
		a.err = err
		r.mu.Lock()
		if r.asked[words] == a {
			delete(r.asked, words)
			r.order = slices.DeleteFunc(r.order, func(w string) bool { return w == words })
		}
		r.quietUntil = time.Now().Add(quietFor)
		r.mu.Unlock()
	}
	close(a.ready)
}

// remember: caller holds mu.
func (r *recentWords) remember(words string, a *asked) {
	if r.asked == nil {
		r.asked = map[string]*asked{}
	}
	r.asked[words] = a
	r.order = append(r.order, words)
	if len(r.order) > remembered {
		delete(r.asked, r.order[0])
		r.order = slices.Delete(r.order, 0, 1)
	}
}
