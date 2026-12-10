package jobs

import (
	"fmt"
	"slices"
	"sync"
	"time"
)

// Class says which slots a queue's items take.
type Class int

const (
	Light Class = iota // reading files, asking services: a few at once
	Heavy              // local ffmpeg work: as many at once as the setting allows
)

// Priority orders the waiting items, highest first; first come, first
// served within one.
type Priority int

const (
	PriorityBatch   Priority = iota // an admin's task run: may wait for quiet hours
	PriorityUpkeep                  // automatic work, on videos new to the library
	PriorityWaiting                 // someone is waiting for it
	priorities
)

const lightSlots = 2

// QuietHours is a daily window, in minutes after local midnight, in which
// PriorityBatch items may start; it may cross midnight. From == To means
// there are none, and they start any time.
type QuietHours struct{ From, To int }

func (q QuietHours) allows(t time.Time) bool {
	m := t.Hour()*60 + t.Minute()
	switch {
	case q.From == q.To:
		return true
	case q.From < q.To:
		return m >= q.From && m < q.To
	}
	return m >= q.From || m < q.To
}

// Change is an item's new state, as watchers hear of it.
type Change struct {
	Queue  string
	ID     string
	State  string // queued | working (also as progress is made) | done | failed | cancelled
	Error  string
	Runs   []string      // the task runs it counts for, once it starts
	Took   time.Duration // once done or failed; not counting waits for slots
	Result any           // once done: what the work gave
}

// Scheduler shares its slots among its queues: each slot goes to the most
// urgent item waiting in any of them.
type Scheduler struct {
	now func() time.Time // for quiet hours

	mu       sync.Mutex
	queues   []*Queue
	limit    [2]int // by Class
	used     [2]int
	steps    []*step
	paused   bool
	quiet    QuietHours
	seq      uint64
	watchers []func(Change)
	recheck  *time.Timer // while quiet hours hold work back
}

// step is an item already started asking for a slot for part of its work.
type step struct {
	class Class
	place
	ready chan struct{}
}

// place is where an item stands in line, across all queues.
type place struct {
	priority Priority
	seq      uint64
}

func (a place) before(b place) bool {
	return a.priority > b.priority || a.priority == b.priority && a.seq < b.seq
}

func NewScheduler() *Scheduler {
	s := &Scheduler{now: time.Now}
	s.limit[Light], s.limit[Heavy] = lightSlots, 1
	return s
}

func (s *Scheduler) New(name string, class Class, run func(id string) (any, error)) *Queue {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := &Queue{s: s, name: name, class: class, run: run, items: map[string]*item{}}
	s.queues = append(s.queues, q)
	return q
}

// Queue is the last one added with that name, or nil.
func (s *Scheduler) Queue(name string) *Queue {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range slices.Backward(s.queues) {
		if q.name == name {
			return q
		}
	}
	return nil
}

func (s *Scheduler) Queues() []*Queue {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.queues)
}

// Watch has fn told of every change, after it's made, in the goroutine that
// made it: fn must return quickly, and may call the scheduler.
func (s *Scheduler) Watch(fn func(Change)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watchers = append(s.watchers, fn)
}

func (s *Scheduler) notify(changes ...Change) {
	if len(changes) == 0 {
		return
	}
	s.mu.Lock()
	watchers := s.watchers
	s.mu.Unlock()
	for _, fn := range watchers {
		for _, c := range changes {
			fn(c)
		}
	}
}

// SetHeavyLimit: n heavy items at most run at once, n ≥ 1.
func (s *Scheduler) SetHeavyLimit(n int) {
	if n < 1 {
		panic(fmt.Sprintf("jobs: a heavy limit of %d would stop all heavy work", n))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit[Heavy] = n
	s.dispatch()
}

func (s *Scheduler) SetQuietHours(q QuietHours) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quiet = q
	s.dispatch()
}

// Pause lets the items being worked on finish, and starts no other in any
// queue until Resume.
func (s *Scheduler) Pause() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = true
}

func (s *Scheduler) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = false
	s.dispatch()
}

func (s *Scheduler) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// CancelRun takes a task run's items out of line in every queue, except
// those something else asked for too, and returns how many it took out.
// Items being worked on finish.
func (s *Scheduler) CancelRun(run string) int {
	s.mu.Lock()
	var dropped []Change
	for _, q := range s.queues {
		dropped = append(dropped, q.drop(func(it *item) bool {
			it.runs = slices.DeleteFunc(it.runs, func(r string) bool { return r == run })
			return len(it.runs) == 0 && !it.own
		})...)
	}
	s.mu.Unlock()
	s.notify(dropped...)
	return len(dropped)
}

// wait asks for a slot for part of an item's work. Caller holds s.mu.
func (s *Scheduler) wait(class Class, it *item) <-chan struct{} {
	st := &step{class: class, place: it.place, ready: make(chan struct{})}
	s.steps = append(s.steps, st)
	s.dispatch()
	return st.ready
}

// dispatch hands out the free slots. Caller holds s.mu.
func (s *Scheduler) dispatch() {
	now := s.now()
	held := false
	for _, class := range []Class{Heavy, Light} {
		for s.used[class] < s.limit[class] {
			granted, waiting := s.grant(class, now)
			held = held || waiting
			if !granted {
				break
			}
		}
	}
	if held && s.recheck == nil {
		s.recheck = time.AfterFunc(time.Minute, s.wake)
	}
}

func (s *Scheduler) wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recheck = nil
	s.dispatch()
}

// grant gives a slot of class to the most urgent step or queue item. Steps
// go first among equals: they finish work already started. Caller holds
// s.mu.
func (s *Scheduler) grant(class Class, now time.Time) (granted, held bool) {
	var queue *Queue
	var next *item
	for _, q := range s.queues {
		if q.class != class {
			continue
		}
		it, waiting := q.head(now)
		held = held || waiting
		if it != nil && (next == nil || it.before(next.place)) {
			queue, next = q, it
		}
	}
	var first *step
	at := -1
	for i, st := range s.steps {
		if st.class == class && (first == nil || st.before(first.place)) {
			first, at = st, i
		}
	}
	switch {
	case first != nil && (next == nil || first.priority >= next.priority):
		s.steps = slices.Delete(s.steps, at, at+1)
		close(first.ready)
	case next != nil:
		queue.start(next)
	default:
		return false, held
	}
	s.used[class]++
	return true, held
}
