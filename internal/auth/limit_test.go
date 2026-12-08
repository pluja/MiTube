package auth

import (
	"testing"
	"time"
)

// A try given back after its window ended must not free one in the next.
func TestForgiveStaysInItsWindow(t *testing.T) {
	l := NewLimiter(2, 50*time.Millisecond)
	forgive, _ := l.Take("ip")
	time.Sleep(60 * time.Millisecond)
	l.Take("ip")
	l.Take("ip")
	forgive()
	if _, ok := l.Take("ip"); ok {
		t.Fatal("a third try got in")
	}
}
