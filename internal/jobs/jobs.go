// Package jobs runs slow work one item at a time in the background and
// reports how each item is doing.
package jobs

import (
	"log"
	"sync"
	"time"
)

type Status struct {
	State    string  `json:"state"` // queued | working | failed | done
	Error    string  `json:"error,omitempty"`
	Progress float64 `json:"progress,omitempty"` // 0..1 while working, if run reports it
	Result   any     `json:"result,omitempty"`
}

type Queue struct {
	name string
	run  func(id string) (any, error)
	idle sync.WaitGroup // one per item waiting or being worked on
	wake chan struct{}

	mu      sync.Mutex
	waiting []string
	status  map[string]*Status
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

func (q *Queue) set(id string, st Status) {
	q.mu.Lock()
	q.status[id] = &st
	q.mu.Unlock()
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
			q.set(id, Status{State: "failed", Error: err.Error()})
		} else {
			if took := time.Since(start); took >= time.Second {
				log.Printf("%s: %s done in %s", q.name, id, took.Round(time.Second))
			}
			q.set(id, Status{State: "done", Result: result})
		}
		q.idle.Done()
	}
}
