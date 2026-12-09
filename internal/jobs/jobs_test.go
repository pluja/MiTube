package jobs

import (
	"errors"
	"strconv"
	"testing"
	"time"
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

func TestBatchSaysHowItGoes(t *testing.T) {
	gate := make(chan struct{})
	fail := map[string]bool{"bad": true}
	q := New("test", func(id string) (any, error) {
		<-gate
		if fail[id] {
			return nil, errors.New("no sound")
		}
		return nil, nil
	})
	for _, id := range []string{"a", "bad", "b"} {
		q.Add(id)
	}
	gate <- struct{}{} // a
	waitFor(t, func() bool { return q.Batch().Working == "bad" })
	if b := q.Batch(); b.Total != 3 || b.Done != 1 || len(b.Failed) != 0 {
		t.Errorf("while working: %+v", b)
	}
	gate <- struct{}{} // bad
	gate <- struct{}{} // b
	q.Wait()
	b := q.Batch()
	if b.Total != 3 || b.Done != 2 || b.Working != "" || b.Left != 0 ||
		len(b.Failed) != 1 || b.Failed[0] != (Failure{ID: "bad", Error: "no sound"}) {
		t.Errorf("when finished: %+v", b)
	}

	// Work added once all is done starts a new batch.
	fail["bad"] = false
	q.Add("bad")
	waitFor(t, func() bool { return q.Batch().Working == "bad" })
	if b := q.Batch(); b.Total != 1 || b.Done != 0 || len(b.Failed) != 0 {
		t.Errorf("a new batch: %+v", b)
	}
	close(gate)
	q.Wait()
}

func TestRetryingAFailureCountsItOnce(t *testing.T) {
	gate := make(chan struct{})
	tries := 0
	q := New("test", func(id string) (any, error) {
		<-gate
		if id == "flaky" {
			if tries++; tries == 1 {
				return nil, errors.New("timed out")
			}
		}
		return nil, nil
	})
	q.Add("flaky")
	q.Add("slow")
	gate <- struct{}{} // flaky fails
	waitFor(t, func() bool { return q.Batch().Working == "slow" })
	q.Add("flaky") // tried again while the batch still runs
	close(gate)
	q.Wait()
	if b := q.Batch(); b.Total != 2 || b.Done != 2 || len(b.Failed) != 0 {
		t.Errorf("after a retry: %+v", b)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}
