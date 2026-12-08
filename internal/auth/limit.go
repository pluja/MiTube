package auth

import (
	"sync"
	"time"
)

// Limiter slows down password, PIN and token guessing by counting tries
// per key (e.g. client IP) in a fixed window.
type Limiter struct {
	max    int
	window time.Duration
	mu     sync.Mutex
	hits   map[string]*bucket
}

type bucket struct {
	n     int
	reset time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, hits: map[string]*bucket{}}
}

// Take counts a try against key, or reports false when key has none left.
// The try is counted before it is checked, so many sent at once can't all
// get in while the slow hash runs; forgive gives back one that wasn't a
// wrong guess, to the window it was counted in.
func (l *Limiter) Take(key string) (forgive func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.hits) > 10_000 { // bound memory
		for k, b := range l.hits {
			if now.After(b.reset) {
				delete(l.hits, k)
			}
		}
	}
	b, ok := l.hits[key]
	if !ok || now.After(b.reset) {
		b = &bucket{reset: now.Add(l.window)}
		l.hits[key] = b
	}
	if b.n >= l.max {
		return nil, false
	}
	b.n++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		b.n--
	}, true
}
