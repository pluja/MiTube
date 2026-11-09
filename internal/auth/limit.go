package auth

import (
	"sync"
	"time"
)

// Limiter counts failures per key (e.g. client IP) in a fixed window.
// It slows down password, PIN and token guessing.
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

// Blocked reports whether key has used up its failures for this window.
func (l *Limiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.hits[key]
	return ok && time.Now().Before(b.reset) && b.n >= l.max
}

func (l *Limiter) Fail(key string) {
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
	b.n++
}
