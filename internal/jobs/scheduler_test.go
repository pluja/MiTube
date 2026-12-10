package jobs

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// journal records the order items ran in, across queues.
type journal struct {
	mu  sync.Mutex
	ids []string
}

func (j *journal) add(id string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ids = append(j.ids, id)
}

func (j *journal) String() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return fmt.Sprint(j.ids)
}

func TestSlotLimitsHoldAcrossQueues(t *testing.T) {
	for _, c := range []struct {
		class   Class
		setting int // heavy jobs at once
		want    int32
	}{{Heavy, 1, 1}, {Heavy, 2, 2}, {Light, 1, lightSlots}} {
		s := NewScheduler()
		s.SetHeavyLimit(c.setting)
		var running, most atomic.Int32
		work := func(string) (any, error) {
			n := running.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			time.Sleep(2 * time.Millisecond)
			running.Add(-1)
			return nil, nil
		}
		var queues []*Queue
		for i := range 4 {
			queues = append(queues, s.New(strconv.Itoa(i), c.class, work))
		}
		for _, q := range queues {
			for j := range 5 {
				q.Add(strconv.Itoa(j))
			}
		}
		for _, q := range queues {
			q.Wait()
		}
		if most.Load() != c.want {
			t.Errorf("class %d, setting %d: %d ran at once, want %d", c.class, c.setting, most.Load(), c.want)
		}
	}
}

func TestMostUrgentFirst(t *testing.T) {
	s := NewScheduler()
	gate := make(chan struct{})
	var order journal
	run := func(id string) (any, error) {
		if id == "first" {
			<-gate
		}
		order.add(id)
		return nil, nil
	}
	busy, upkeep, urgent := s.New("busy", Heavy, run), s.New("upkeep", Heavy, run), s.New("urgent", Heavy, run)
	busy.Add("first")
	waitFor(t, func() bool { return busy.Report().Working == "first" })
	busy.AddForRun("batch", "run1")
	busy.Add("upkeep1")
	upkeep.Add("upkeep2") // in another queue, after upkeep1
	urgent.AddAt("waiting", PriorityWaiting)
	busy.Add("upkeep3")
	close(gate)
	for _, q := range []*Queue{busy, upkeep, urgent} {
		q.Wait()
	}
	if got := order.String(); got != "[first waiting upkeep1 upkeep2 upkeep3 batch]" {
		t.Errorf("order: %s", got)
	}
}

func TestRaisingAnItem(t *testing.T) {
	s := NewScheduler()
	gate := make(chan struct{})
	var order journal
	q := s.New("q", Light, func(id string) (any, error) {
		if id == "first" {
			<-gate
		}
		order.add(id)
		return nil, nil
	})
	var finished []Change
	var mu sync.Mutex
	s.Watch(func(c Change) {
		if c.State == "done" {
			mu.Lock()
			finished = append(finished, c)
			mu.Unlock()
		}
	})
	q.Add("first")
	waitFor(t, func() bool { return q.Report().Working == "first" })
	q.AddForRun("x", "run1")
	q.Add("y")
	if q.AddAt("x", PriorityWaiting) {
		t.Error("an item already waiting was added twice")
	}
	if p := q.Priority("x"); p != PriorityWaiting {
		t.Errorf("raised to %d", p)
	}
	close(gate)
	q.Wait()
	if got := order.String(); got != "[first x y]" {
		t.Errorf("order: %s", got)
	}
	mu.Lock()
	defer mu.Unlock()
	i := slices.IndexFunc(finished, func(c Change) bool { return c.ID == "x" })
	if i < 0 || fmt.Sprint(finished[i].Runs) != "[run1]" {
		t.Errorf("x still counts for its run: %+v", finished)
	}
}

func TestWatchersHearWhatTheWorkGave(t *testing.T) {
	s := NewScheduler()
	q := s.New("q", Light, func(id string) (any, error) { return "made " + id, nil })
	heard := make(chan Change, 4)
	s.Watch(func(c Change) {
		if c.State == "done" {
			heard <- c
		}
	})
	q.AddForRun("x", "run1")
	q.Wait()
	if c := <-heard; c.Result != "made x" || fmt.Sprint(c.Runs) != "[run1]" {
		t.Errorf("heard %+v", c)
	}
}

func TestPausing(t *testing.T) {
	s := NewScheduler()
	gate := make(chan struct{})
	q := s.New("q", Heavy, func(id string) (any, error) {
		if id == "first" {
			<-gate
		}
		return nil, nil
	})
	other := s.New("other", Light, func(string) (any, error) { return nil, nil })

	q.Pause()
	q.Add("a")
	other.Add("b")
	other.Wait() // other queues go on
	assertState(t, q, "a", "queued")
	q.Resume()
	q.Wait()
	assertState(t, q, "a", "done")

	q.Add("first")
	waitFor(t, func() bool { return q.Report().Working == "first" })
	s.Pause()
	q.Add("c")
	other.Add("d")
	close(gate) // the item being worked on finishes
	waitFor(t, func() bool { return q.Status("first").State == "done" })
	time.Sleep(20 * time.Millisecond)
	assertState(t, q, "c", "queued")
	assertState(t, other, "d", "queued")
	s.Resume()
	q.Wait()
	other.Wait()
	assertState(t, q, "c", "done")
	assertState(t, other, "d", "done")
}

// Work can pause its own queue, saying why, as when a service it needs
// stops answering: what waits stays waiting rather than failing in turn.
func TestPausingForAReason(t *testing.T) {
	var q *Queue
	q = New("q", func(id string) (any, error) {
		if id == "a" {
			q.PauseFor("The service doesn't answer.")
			return nil, errors.New("no answer")
		}
		return nil, nil
	})
	q.Add("a")
	q.Add("b")
	waitFor(t, func() bool { return q.Status("a").State == "failed" })
	time.Sleep(20 * time.Millisecond)
	assertState(t, q, "b", "queued")
	if r := q.Report(); !r.Paused || r.Why != "The service doesn't answer." {
		t.Errorf("paused by its work: %+v", r)
	}

	q.Pause() // a person's pause is theirs to end
	q.EndPauseFor()
	if r := q.Report(); !r.Paused || r.Why != "" {
		t.Errorf("paused by a person: %+v", r)
	}
	q.PauseFor("The service doesn't answer.")
	q.EndPauseFor()
	q.Wait()
	assertState(t, q, "b", "done")
	if r := q.Report(); r.Paused || r.Why != "" {
		t.Errorf("resumed: %+v", r)
	}
}

func TestCancelling(t *testing.T) {
	s := NewScheduler()
	gate := make(chan struct{})
	q := s.New("q", Heavy, func(id string) (any, error) {
		if id == "first" {
			<-gate
		}
		return nil, nil
	})
	q.Add("first")
	waitFor(t, func() bool { return q.Report().Working == "first" })
	q.Add("a")
	q.AddForRun("b", "run1")
	q.AddForRun("c", "run1")
	q.Add("c") // asked for outside the run too
	q.AddForRun("d", "run2")

	if n := s.CancelRun("run1"); n != 1 {
		t.Errorf("cancelling run1 took out %d", n)
	}
	if q.Status("b") != nil || q.Status("c") == nil {
		t.Errorf("after cancelling run1: b %v, c %v", q.Status("b"), q.Status("c"))
	}
	if n := q.Cancel(); n != 3 {
		t.Errorf("cancelling the queue took out %d", n)
	}
	if got := q.Pending(); got != 1 {
		t.Errorf("pending %d, want the one being worked on", got)
	}
	close(gate)
	q.Wait()
	if b := q.Batch(); b.Total != 1 || b.Done != 1 {
		t.Errorf("batch after cancelling: %+v", b)
	}
}

func TestRetrying(t *testing.T) {
	s := NewScheduler()
	var tries atomic.Int32
	q := s.New("q", Light, func(id string) (any, error) {
		if id == "flaky" && tries.Add(1) == 1 {
			return nil, errors.New("timed out")
		}
		return nil, nil
	})
	q.Pause() // or flaky may be done before fine is added, and start a batch of its own
	q.AddAt("flaky", PriorityWaiting)
	q.Add("fine")
	q.Resume()
	q.Wait()
	if b := q.Batch(); len(b.Failed) != 1 {
		t.Fatalf("first try: %+v", b)
	}
	if n := q.Retry(); n != 1 {
		t.Errorf("retried %d", n)
	}
	q.Wait()
	assertState(t, q, "flaky", "done")
	if b := q.Batch(); len(b.Failed) != 0 || b.Done != 1 {
		t.Errorf("after the retry: %+v", b)
	}
}

func TestQuietHours(t *testing.T) {
	at := func(hour, minute int) int64 {
		return time.Date(2026, 12, 10, hour, minute, 0, 0, time.Local).UnixNano()
	}
	for _, c := range []struct {
		quiet QuietHours
		hour  int
		want  bool
	}{
		{QuietHours{60, 420}, 0, false},
		{QuietHours{60, 420}, 1, true},
		{QuietHours{60, 420}, 7, false},
		{QuietHours{23 * 60, 7 * 60}, 23, true},
		{QuietHours{23 * 60, 7 * 60}, 3, true},
		{QuietHours{23 * 60, 7 * 60}, 12, false},
		{QuietHours{}, 12, true},
	} {
		if got := c.quiet.allows(time.Unix(0, at(c.hour, 0))); got != c.want {
			t.Errorf("%+v at %d:00: %v", c.quiet, c.hour, got)
		}
	}

	var clock atomic.Int64
	clock.Store(at(12, 0))
	s := NewScheduler()
	s.now = func() time.Time { return time.Unix(0, clock.Load()) }
	s.SetQuietHours(QuietHours{From: 60, To: 420})
	q := s.New("q", Heavy, func(string) (any, error) { return nil, nil })
	q.AddForRun("night", "run1")
	q.Add("day")
	waitFor(t, func() bool { return q.Status("day").State == "done" })
	time.Sleep(20 * time.Millisecond)
	assertState(t, q, "night", "queued")

	clock.Store(at(1, 30))
	s.wake()
	q.Wait()
	assertState(t, q, "night", "done")
}

func TestHeavyStepOfALightItem(t *testing.T) {
	s := NewScheduler()
	gate := make(chan struct{})
	var order journal
	copies := s.New("copies", Heavy, func(string) (any, error) {
		<-gate
		order.add("copy")
		return nil, nil
	})
	subtitles := s.New("subtitles", Light, nil)
	subtitles.run = func(string) (any, error) {
		order.add("light part")
		return nil, subtitles.Heavy(func() error { order.add("heavy part"); return nil })
	}
	copies.Add("a")
	waitFor(t, func() bool { return copies.Report().Working == "a" })
	subtitles.Add("b")
	waitFor(t, func() bool { return order.String() == "[light part]" })
	time.Sleep(20 * time.Millisecond)
	if got := order.String(); got != "[light part]" {
		t.Errorf("the heavy part ran while the heavy slot was taken: %s", got)
	}
	close(gate)
	subtitles.Wait()
	if got := order.String(); got != "[light part copy heavy part]" {
		t.Errorf("order: %s", got)
	}
}

// How long an item took leaves out its wait for a heavy slot, which says
// nothing of how long such work takes.
func TestTookLeavesOutWaits(t *testing.T) {
	s := NewScheduler()
	gate := make(chan struct{})
	copies := s.New("copies", Heavy, func(string) (any, error) { <-gate; return nil, nil })
	subtitles := s.New("subtitles", Light, nil)
	subtitles.run = func(string) (any, error) { return nil, subtitles.Heavy(func() error { return nil }) }
	took := make(chan time.Duration, 1)
	s.Watch(func(c Change) {
		if c.Queue == "subtitles" && c.State == "done" {
			took <- c.Took
		}
	})
	copies.Add("a")
	waitFor(t, func() bool { return copies.Report().Working == "a" })
	subtitles.Add("b")
	waitFor(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.steps) == 1
	})
	const waited = 200 * time.Millisecond
	time.Sleep(waited)
	close(gate)
	subtitles.Wait()
	if got := <-took; got >= waited/2 {
		t.Errorf("took %s, with its wait for a heavy slot", got)
	}
}

func assertState(t *testing.T, q *Queue, id, want string) {
	t.Helper()
	if st := q.Status(id); st == nil || st.State != want {
		t.Errorf("%s: %+v, want %s", id, st, want)
	}
}
