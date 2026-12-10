// Package jobs runs slow work in the background: a queue per kind of work,
// each working on one item at a time, and a scheduler that shares a few
// slots among all its queues, so a big import never swamps a small home
// server.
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
	s     *Scheduler
	name  string
	class Class
	run   func(id string) (any, error)
	idle  sync.WaitGroup // one per item waiting or being worked on

	// Guarded by s.mu.
	lines   [priorities][]ticket // waiting items by priority, oldest first
	items   map[string]*item     // waiting, being worked on, or finished and not forgotten
	working *item
	queued  int
	paused  bool
	why     string // paused by its own work (PauseFor): why
	batch   Batch
	started time.Time // the batch's
}

type item struct {
	id     string
	status Status
	place
	runs []string // the task runs it counts for
	own  bool     // asked for outside any run too
	// waited for slots for its heavy steps, while being worked on; only
	// the goroutine working on it uses it.
	waited time.Duration
}

// ticket is an item's place in a line. A raised or cancelled item leaves
// its old ticket behind, which no longer matches it and is skipped.
type ticket struct {
	id  string
	seq uint64
}

// New makes a light queue with a scheduler of its own.
func New(name string, run func(id string) (any, error)) *Queue {
	return NewScheduler().New(name, Light, run)
}

func (q *Queue) Name() string { return q.name }

// Add queues upkeep: automatic work nobody is waiting for. It never blocks,
// however many items wait, and returns false if the item is already queued
// or being worked on.
func (q *Queue) Add(id string) bool { return q.AddAt(id, PriorityUpkeep) }

// AddAt is Add at priority p. An item already waiting at a lower priority
// is raised to p.
func (q *Queue) AddAt(id string, p Priority) bool { return q.enqueue(id, p, "") }

// AddForRun queues the item for an admin's task run. If it's already
// waiting or being worked on, how it ends counts for the run too.
func (q *Queue) AddForRun(id, run string) bool { return q.enqueue(id, PriorityBatch, run) }

func (q *Queue) enqueue(id string, p Priority, run string) bool {
	q.s.mu.Lock()
	added := q.add(id, p, run)
	q.s.dispatch()
	q.s.mu.Unlock()
	if added {
		q.s.notify(Change{Queue: q.name, ID: id, State: "queued"})
	}
	return added
}

// add reports whether the item is new in line. Caller holds s.mu.
func (q *Queue) add(id string, p Priority, run string) bool {
	if it := q.items[id]; it != nil && it.active() {
		it.join(run)
		if it.status.State == "queued" && p > it.priority {
			q.line(it, p)
		}
		return false
	}
	switch i := slices.IndexFunc(q.batch.Failed, func(f Failure) bool { return f.ID == id }); {
	case q.queued == 0 && q.working == nil:
		q.batch, q.started = Batch{Total: 1}, time.Now()
	case i >= 0: // tried again: still the one item
		q.batch.Failed = slices.Delete(q.batch.Failed, i, i+1)
	default:
		q.batch.Total++
	}
	it := &item{id: id, status: Status{State: "queued"}}
	it.join(run)
	q.items[id] = it
	q.queued++
	q.idle.Add(1)
	q.line(it, p)
	return true
}

func (it *item) join(run string) {
	if run == "" {
		it.own = true
	} else if !slices.Contains(it.runs, run) {
		it.runs = append(it.runs, run)
	}
}

// line puts the item at the end of priority p's line. Caller holds s.mu.
func (q *Queue) line(it *item, p Priority) {
	q.s.seq++
	it.priority, it.seq = p, q.s.seq
	q.lines[p] = append(q.lines[p], ticket{it.id, it.seq})
}

func (it *item) active() bool {
	return it.status.State == "queued" || it.status.State == "working"
}

// current says whether t is still its item's place in line p. Caller
// holds s.mu.
func (q *Queue) current(t ticket, p Priority) bool {
	it := q.items[t.id]
	return it != nil && it.status.State == "queued" && it.priority == p && it.seq == t.seq
}

// head is the item to start next, if the queue may start one; held says
// quiet hours keep one back. Caller holds s.mu.
func (q *Queue) head(now time.Time) (next *item, held bool) {
	if q.working != nil || q.paused || q.s.paused {
		return nil, false
	}
	for p := PriorityWaiting; p >= PriorityBatch; p-- {
		line := q.lines[p]
		for len(line) > 0 && !q.current(line[0], p) {
			line = line[1:]
		}
		q.lines[p] = line
		switch {
		case len(line) == 0:
			continue
		case p == PriorityBatch && !q.s.quiet.allows(now):
			return nil, true
		}
		return q.items[line[0].id], false
	}
	return nil, false
}

// start: next is the queue's head. Caller holds s.mu.
func (q *Queue) start(next *item) {
	q.lines[next.priority] = q.lines[next.priority][1:]
	q.queued--
	next.status = Status{State: "working"}
	q.working = next
	q.batch.Working = next.id
	go q.work(next, slices.Clone(next.runs))
}

func (q *Queue) work(it *item, runs []string) {
	q.s.notify(Change{Queue: q.name, ID: it.id, State: "working", Runs: runs})
	start := time.Now()
	result, err := q.run(it.id)
	took := time.Since(start) - it.waited
	st := Status{State: "done", Result: result}
	if err != nil {
		log.Printf("%s: %s: %v", q.name, it.id, err)
		st = Status{State: "failed", Error: err.Error()}
	} else if took >= time.Second {
		log.Printf("%s: %s done in %s", q.name, it.id, took.Round(time.Second))
	}

	q.s.mu.Lock()
	it.status = st
	q.working = nil
	q.batch.Working = ""
	if err != nil {
		q.batch.Failed = append(q.batch.Failed, Failure{it.id, st.Error})
	} else {
		q.batch.Done++
	}
	q.s.used[q.class]--
	runs = slices.Clone(it.runs)
	q.s.dispatch()
	q.s.mu.Unlock()
	q.s.notify(Change{Queue: q.name, ID: it.id, State: st.State, Error: st.Error, Runs: runs, Took: took, Result: st.Result})
	q.idle.Done()
}

// Heavy runs step, a part of a light queue's item, in a heavy slot; the
// item gives its light slot up meanwhile. A heavy queue's item holds one
// already. Only the queue's run function may call it.
func (q *Queue) Heavy(step func() error) error {
	if q.class == Heavy {
		return step()
	}
	q.s.mu.Lock()
	it := q.working
	q.s.used[Light]--
	ready := q.s.wait(Heavy, it)
	q.s.mu.Unlock()
	it.waited += timeUntil(ready)
	err := step()
	q.s.mu.Lock()
	q.s.used[Heavy]--
	ready = q.s.wait(Light, it)
	q.s.mu.Unlock()
	it.waited += timeUntil(ready)
	return err
}

func timeUntil(ready <-chan struct{}) time.Duration {
	start := time.Now()
	<-ready
	return time.Since(start)
}

// Wait returns once nothing is queued or being worked on.
func (q *Queue) Wait() { q.idle.Wait() }

// Status is nil for items never added, already forgotten or cancelled.
func (q *Queue) Status(id string) *Status {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	if it := q.items[id]; it != nil {
		c := it.status
		return &c
	}
	return nil
}

// Priority is how urgent the item waiting or being worked on is, so the
// work it leads to can be as urgent; PriorityUpkeep if there's no such item.
func (q *Queue) Priority(id string) Priority {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	if it := q.items[id]; it != nil && it.active() {
		return it.priority
	}
	return PriorityUpkeep
}

// Runs are the task runs the item waiting or being worked on counts for,
// so what it changes can say so.
func (q *Queue) Runs(id string) []string {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	if it := q.items[id]; it != nil && it.active() {
		return slices.Clone(it.runs)
	}
	return nil
}

func (q *Queue) Forget(id string) {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	if it := q.items[id]; it != nil && !it.active() {
		delete(q.items, id)
	}
}

// Progress is for run to report how far along the item is.
func (q *Queue) Progress(id string, p float64) {
	q.s.mu.Lock()
	it := q.items[id]
	working := it != nil && it.status.State == "working"
	if working {
		it.status.Progress = p
	}
	q.s.mu.Unlock()
	if working {
		q.s.notify(Change{Queue: q.name, ID: id, State: "working"})
	}
}

func (q *Queue) Pending() int {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.pending()
}

func (q *Queue) pending() int {
	if q.working != nil {
		return q.queued + 1
	}
	return q.queued
}

func (q *Queue) Batch() Batch {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.report()
}

// report: caller holds s.mu.
func (q *Queue) report() Batch {
	b := q.batch
	b.Failed = slices.Clone(b.Failed)
	if finished := b.Done + len(b.Failed); finished > 0 && finished < b.Total {
		b.Left = int(time.Since(q.started).Seconds() / float64(finished) * float64(b.Total-finished))
	}
	return b
}

// Pause lets the item being worked on finish, and starts no other until
// Resume.
func (q *Queue) Pause() {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	q.paused, q.why = true, ""
}

func (q *Queue) Resume() {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	q.paused, q.why = false, ""
	q.s.dispatch()
}

// PauseFor is Pause by the queue's own work, as when a service it needs
// stops answering, rather than each item waiting failing in turn. why
// tells people.
func (q *Queue) PauseFor(why string) {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	q.paused, q.why = true, why
}

// EndPauseFor resumes the queue if its work paused it; a person's pause
// is theirs to end.
func (q *Queue) EndPauseFor() {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	if q.paused && q.why != "" {
		q.paused, q.why = false, ""
		q.s.dispatch()
	}
}

func (q *Queue) Paused() bool {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.paused
}

// Cancel takes every waiting item out of line; the one being worked on
// finishes. It returns how many it took out.
func (q *Queue) Cancel() int {
	q.s.mu.Lock()
	dropped := q.drop(func(*item) bool { return true })
	q.s.mu.Unlock()
	q.s.notify(dropped...)
	return len(dropped)
}

// drop takes the waiting items cancel says to out of line. Caller holds s.mu.
func (q *Queue) drop(cancel func(*item) bool) []Change {
	var dropped []Change
	for p := range q.lines {
		q.lines[p] = slices.DeleteFunc(q.lines[p], func(t ticket) bool {
			if !q.current(t, Priority(p)) {
				return true
			}
			if !cancel(q.items[t.id]) {
				return false
			}
			delete(q.items, t.id)
			dropped = append(dropped, Change{Queue: q.name, ID: t.id, State: "cancelled"})
			return true
		})
	}
	q.queued -= len(dropped)
	q.batch.Total -= len(dropped)
	for range dropped {
		q.idle.Done()
	}
	return dropped
}

// Retry puts the items that failed in the current batch back in line, as
// they were asked for, and returns how many.
func (q *Queue) Retry() int {
	q.s.mu.Lock()
	var again []Change
	for _, f := range slices.Clone(q.batch.Failed) {
		old := q.items[f.ID]
		if old == nil || old.status.State != "failed" {
			continue
		}
		if old.own {
			q.add(f.ID, old.priority, "")
		}
		for _, run := range old.runs {
			q.add(f.ID, PriorityBatch, run)
		}
		again = append(again, Change{Queue: q.name, ID: f.ID, State: "queued"})
	}
	q.s.dispatch()
	q.s.mu.Unlock()
	q.s.notify(again...)
	return len(again)
}

// Report is how a queue is doing, for people to see.
type Report struct {
	Name     string
	Heavy    bool
	Paused   bool
	Why      string // paused by its own work: why
	Working  string // the item being worked on
	Progress float64
	Waiting  int
	Batch    Batch
}

func (q *Queue) Report() Report {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	r := Report{Name: q.name, Heavy: q.class == Heavy, Paused: q.paused, Why: q.why, Waiting: q.queued, Batch: q.report()}
	if q.working != nil {
		r.Working, r.Progress = q.working.id, q.working.status.Progress
	}
	return r
}
