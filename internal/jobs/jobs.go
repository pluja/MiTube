// Package jobs runs slow work one item at a time in the background and
// reports how each item is doing.
package jobs

import (
	"log"
	"slices"
	"sync"
	"time"
)

type Status struct {
	State    string  `json:"state"` // queued | working | failed | done
	Error    string  `json:"error,omitempty"`
	Progress float64 `json:"progress,omitempty"` // 0..1 while working, if run reports it
	Result   any     `json:"result,omitempty"`
}

// Batch is how the work added since the queue was last idle is going.
type Batch struct {
	Total   int       `json:"total"`
	Done    int       `json:"done"`
	Failed  []Failure `json:"failed,omitempty"`
	Working string    `json:"working,omitempty"` // the item being worked on
	Left    int       `json:"left,omitempty"`    // seconds, guessed from the items finished so far
}

type Failure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

type Queue struct {
	name string
	run  func(id string) (any, error)
	idle sync.WaitGroup // one per item waiting or being worked on
	wake chan struct{}

	mu      sync.Mutex
	waiting []string
	status  map[string]*Status
	batch   Batch
	started time.Time // the batch's
}

func New(name string, run func(id string) (any, error)) *Queue {
	q := &Queue{name: name, run: run, wake: make(chan struct{}, 1), status: map[string]*Status{}}
	go q.worker()
	return q
}

func (q *Queue) active(id string) bool {
	st := q.status[id]
	return st != nil && (st.State == "queued" || st.State == "working")
}

// Add never blocks, however many items wait. It returns false if the item
// is already queued or being worked on.
func (q *Queue) Add(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.active(id) {
		return false
	}
	switch i := slices.IndexFunc(q.batch.Failed, func(f Failure) bool { return f.ID == id }); {
	case len(q.waiting) == 0 && q.batch.Working == "":
		q.batch, q.started = Batch{Total: 1}, time.Now()
	case i >= 0: // tried again: still the one item
		q.batch.Failed = slices.Delete(q.batch.Failed, i, i+1)
	default:
		q.batch.Total++
	}
	q.status[id] = &Status{State: "queued"}
	q.waiting = append(q.waiting, id)
	q.idle.Add(1)
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return true
}

// Wait returns once nothing is queued or being worked on.
func (q *Queue) Wait() { q.idle.Wait() }

// Status is nil for items never added or already forgotten.
func (q *Queue) Status(id string) *Status {
	q.mu.Lock()
	defer q.mu.Unlock()
	if st := q.status[id]; st != nil {
		c := *st
		return &c
	}
	return nil
}

func (q *Queue) Forget(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.active(id) {
		delete(q.status, id)
	}
}

// Progress is for run to report how far along the item is.
func (q *Queue) Progress(id string, p float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if st := q.status[id]; st != nil && st.State == "working" {
		st.Progress = p
	}
}

func (q *Queue) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for id := range q.status {
		if q.active(id) {
			n++
		}
	}
	return n
}

func (q *Queue) Batch() Batch {
	q.mu.Lock()
	defer q.mu.Unlock()
	b := q.batch
	b.Failed = slices.Clone(b.Failed)
	if finished := b.Done + len(b.Failed); finished > 0 && finished < b.Total {
		b.Left = int(time.Since(q.started).Seconds() / float64(finished) * float64(b.Total-finished))
	}
	return b
}

func (q *Queue) finish(id string, st Status) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.status[id] = &st
	q.batch.Working = ""
	if st.State == "failed" {
		q.batch.Failed = append(q.batch.Failed, Failure{id, st.Error})
	} else {
		q.batch.Done++
	}
}

func (q *Queue) next() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.waiting) == 0 {
		return "", false
	}
	id := q.waiting[0]
	q.waiting = q.waiting[1:]
	q.status[id] = &Status{State: "working"}
	q.batch.Working = id
	return id, true
}

func (q *Queue) worker() {
	for {
		id, ok := q.next()
		if !ok {
			<-q.wake
			continue
		}
		start := time.Now()
		result, err := q.run(id)
		if err != nil {
			log.Printf("%s: %s: %v", q.name, id, err)
			q.finish(id, Status{State: "failed", Error: err.Error()})
		} else {
			if took := time.Since(start); took >= time.Second {
				log.Printf("%s: %s done in %s", q.name, id, took.Round(time.Second))
			}
			q.finish(id, Status{State: "done", Result: result})
		}
		q.idle.Done()
	}
}
