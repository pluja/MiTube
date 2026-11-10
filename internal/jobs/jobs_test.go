package jobs

import (
	"strconv"
	"testing"
)

func TestAddNeverBlocks(t *testing.T) {
	gate := make(chan struct{})
	q := New("test", func(id string) (any, error) { <-gate; return id, nil })
	const n = 1 << 17 // more than any fixed buffer would hold
	for i := range n {
		if !q.Add(strconv.Itoa(i)) {
			t.Fatalf("item %d refused", i)
		}
	}
	if q.Add("0") {
		t.Error("an item already waiting was added twice")
	}
	if got := q.Pending(); got != n {
		t.Errorf("pending %d, want %d", got, n)
	}
	close(gate)
	q.Wait()
	if st := q.Status("0"); st == nil || st.State != "done" {
		t.Errorf("status after waiting: %+v", st)
	}
}
