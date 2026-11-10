// Package jobs runs slow work, like asking an AI service about a video,
// one item at a time in the background, and tells how each one is doing.
package jobs

import (
	"log"
	"sync"
	"time"
)

// Status of an item: queued, working, failed, or done (with a result).
type Status struct {
	State  string `json:"state"` // queued | working | failed | done
	Error  string `json:"error,omitempty"`
	Result any    `json:"result,omitempty"`
}

type Queue struct {
	name   string
	run    func(id string) (any, error)
	ch     chan string
	mu     sync.Mutex
	status map[string]*Status
}

// New starts a queue that calls run for each item added, one at a time.
func New(name string, run func(id string) (any, error)) *Queue {
	q := &Queue{name: name, run: run, ch: make(chan string, 1<<16), status: map[string]*Status{}}
	go q.worker()
	return q
}

// Add queues an item; false if it's already queued or being worked on.
func (q *Queue) Add(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if st := q.status[id]; st != nil && (st.State == "queued" || st.State == "working") {
		return false
	}
	q.status[id] = &Status{State: "queued"}
	q.ch <- id
	return true
}

// Status of an item; nil if it was never added (or was forgotten).
func (q *Queue) Status(id string) *Status {
	q.mu.Lock()
	defer q.mu.Unlock()
	if st := q.status[id]; st != nil {
		c := *st
		return &c
	}
	return nil
}

// Forget drops an item's finished status.
func (q *Queue) Forget(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if st := q.status[id]; st != nil && st.State != "queued" && st.State != "working" {
		delete(q.status, id)
	}
}

// Pending counts items queued or being worked on.
func (q *Queue) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, st := range q.status {
		if st.State == "queued" || st.State == "working" {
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

func (q *Queue) worker() {
	for id := range q.ch {
		q.set(id, Status{State: "working"})
		start := time.Now()
		result, err := q.run(id)
		if err != nil {
			log.Printf("%s: %s: %v", q.name, id, err)
			q.set(id, Status{State: "failed", Error: err.Error()})
			continue
		}
		log.Printf("%s: %s done in %s", q.name, id, time.Since(start).Round(time.Second))
		q.set(id, Status{State: "done", Result: result})
	}
}
