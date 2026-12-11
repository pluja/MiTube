package tasks

import (
	"log"
	"slices"
	"time"

	"mitube/internal/jobs"
	"mitube/internal/randid"
	"mitube/internal/usererr"
)

// A run's states.
const (
	queued    = "queued" // waiting for its next item to start
	running   = "running"
	paused    = "paused"
	cancelled = "cancelled"
	done      = "done"
)

// Admin is who started a run, as they were called then.
type Admin struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RunInfo is what a run is and how it's going, as stored and shown.
type RunInfo struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Title       string    `json:"title"` // "Make subtitles · 1996 · Spanish"
	Scope       Scope     `json:"scope"`
	OnlyMissing bool      `json:"onlyMissing"`
	Options     Options   `json:"options"`
	By          Admin     `json:"by"`
	Started     time.Time `json:"started"`
	Finished    time.Time `json:"finished,omitzero"`
	State       string    `json:"state"` // queued | running | paused | cancelled | done
	Total       int       `json:"total"`
	Done        int       `json:"done"`
	Error       string    `json:"error,omitempty"` // of a run with no videos: looking for new files
}

// Run is a run as tasks.json keeps it.
type Run struct {
	RunInfo
	Failed  []Failure `json:"failed"`
	Notes   []Note    `json:"notes,omitempty"`
	LeftIDs []string  `json:"left"` // in line order; tidied from left before saving
	left    map[string]bool
}

type Failure struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"` // in answers only
	Error string `json:"error"`
}

// Note is what the admin should know about a video done.
type Note struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"` // in answers only
	Note  string `json:"note"`
}

// RunView is a run as the API shows it.
type RunView struct {
	RunInfo
	Left        int       `json:"left"`
	Failed      []Failure `json:"failed"` // the first shownFailures
	FailedCount int       `json:"failedCount"`
	Notes       []Note    `json:"notes"` // the first shownNotes
	NoteCount   int       `json:"noteCount"`
}

const shownFailures, shownNotes = 50, 50

// leftIDs: caller holds mu.
func (r *Run) leftIDs() []string {
	r.LeftIDs = slices.DeleteFunc(r.LeftIDs, func(id string) bool { return !r.left[id] })
	return slices.Clone(r.LeftIDs)
}

// take says whether id is one of the run's items still to finish, or one
// that failed and was tried again, and takes it out of those. Caller
// holds mu.
func (r *Run) take(id string) bool {
	if r.left[id] {
		delete(r.left, id)
		return true
	}
	if i := slices.IndexFunc(r.Failed, func(f Failure) bool { return f.ID == id }); i >= 0 {
		r.Failed = slices.Delete(r.Failed, i, i+1)
		return true
	}
	return false
}

func (r *Run) isFinished() bool { return r.State == cancelled || r.State == done }

// Begin starts a run of req, from an admin.
func (m *Manager) Begin(req Request, by Admin) (RunView, error) {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	sel, err := m.choose(req)
	if err != nil {
		return RunView{}, err
	}
	m.mu.Lock()
	busy := slices.ContainsFunc(m.state.Runs, func(r *Run) bool { return r.Kind == sel.kind.ID })
	m.mu.Unlock()
	switch {
	case sel.kind.direct != nil && busy:
		return RunView{}, usererr.Error("It's running already.")
	case sel.kind.direct == nil && len(sel.ids) == 0:
		return RunView{}, usererr.Error("No videos need this.")
	}
	r := &Run{
		RunInfo: RunInfo{ID: randid.New("run_"), Kind: sel.kind.ID, Title: sel.title(), Scope: sel.scope,
			OnlyMissing: sel.onlyMissing, Options: sel.options, By: by, Started: time.Now().UTC(), State: queued, Total: len(sel.ids)},
		// A save tidies LeftIDs in place, while sel.ids is still being queued.
		LeftIDs: slices.Clone(sel.ids), left: make(map[string]bool, len(sel.ids)),
	}
	for _, id := range sel.ids {
		r.left[id] = true
	}
	m.mu.Lock()
	m.state.Runs = append(m.state.Runs, r)
	view := m.view(r)
	m.mu.Unlock()
	m.changed()
	m.queue(r, sel.ids)
	return m.titled(view), nil
}

// queue puts a run's items in line, once the library has been read: until
// then they wait among the run's left. Its ID, kind and options never
// change, so they're read without mu; caller holds ctl.
func (m *Manager) queue(r *Run, ids []string) {
	if !m.libraryRead {
		return
	}
	k := m.kind(r.Kind)
	if k.direct != nil {
		go m.runDirect(r, k.direct)
		return
	}
	for _, id := range ids {
		if err := k.add(id, r.ID, r.Options); err != nil {
			m.noticed(jobs.Change{Queue: k.queue, ID: id, State: "failed", Error: err.Error(), Runs: []string{r.ID}})
		}
	}
}

func (m *Manager) runDirect(r *Run, do func() error) {
	m.mu.Lock()
	r.State = running
	m.mu.Unlock()
	m.svc.OnChange()
	err := do()
	if err != nil {
		log.Printf("tasks: %s: %v", r.Title, err)
	}
	m.mu.Lock()
	if err != nil {
		r.Error = err.Error()
	}
	m.finish(r, done)
	m.mu.Unlock()
	m.changed()
}

// noticed counts items finished for the runs they're in. Work on a video
// the library no longer knows found nothing to do: it was removed.
func (m *Manager) noticed(c jobs.Change) {
	if c.State == "done" {
		if v, ok := m.svc.Library.Find(c.ID); !ok {
			c.State, c.Error = "failed", "This video is no longer in the library."
		} else if !leftAsItWas(c.Result) {
			m.measure(c, v)
		}
	}
	if len(c.Runs) == 0 || c.State != "working" && c.State != "done" && c.State != "failed" {
		return
	}
	m.mu.Lock()
	counted, finished := false, false
	for _, id := range c.Runs {
		r := m.unfinished(id)
		if r == nil {
			counted = m.recountFinished(id, c) || counted
			continue
		}
		if r.State == queued {
			r.State, counted = running, true
		}
		if c.State == "working" || !r.take(c.ID) {
			continue
		}
		counted = true
		m.count(r, c)
		if len(r.left) == 0 {
			m.finish(r, done)
			finished = true
		}
	}
	if counted {
		m.saveSoon()
	}
	m.mu.Unlock()
	if finished {
		m.saveLogged()
	}
	if counted || finished {
		m.svc.OnChange()
	}
}

// count adds an item finished to its run's tally. Caller holds mu.
func (m *Manager) count(r *Run, c jobs.Change) {
	if c.State == "failed" {
		r.Failed = append(r.Failed, Failure{ID: c.ID, Error: c.Error})
		return
	}
	r.Done++
	if note := m.kind(r.Kind).noteOn(c.Result); note != "" {
		r.Notes = append(r.Notes, Note{ID: c.ID, Note: note})
	}
}

// recountFinished counts an item that failed in a finished run and was
// tried again from its queue. Caller holds mu.
func (m *Manager) recountFinished(id string, c jobs.Change) bool {
	i := slices.IndexFunc(m.state.History, func(r *Run) bool { return r.ID == id })
	if i < 0 || c.State == "working" || !m.state.History[i].take(c.ID) {
		return false
	}
	m.count(m.state.History[i], c)
	return true
}

// finish moves a run to the history. Caller holds mu.
func (m *Manager) finish(r *Run, state string) {
	r.State, r.Finished = state, time.Now().UTC()
	r.LeftIDs, r.left = nil, nil
	m.state.Runs = slices.DeleteFunc(m.state.Runs, func(x *Run) bool { return x == r })
	m.state.History = slices.Insert(m.state.History, 0, r)
	if len(m.state.History) > historyLength {
		m.state.History = m.state.History[:historyLength]
	}
}

// unfinished: caller holds mu.
func (m *Manager) unfinished(id string) *Run {
	for _, r := range m.state.Runs {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// Pause lets the run's items being worked on finish, and starts no other
// until Resume, even after a restart.
func (m *Manager) Pause(id string) (RunView, error) {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	m.mu.Lock()
	r, err := m.controllable(id, "paused")
	if err != nil {
		m.mu.Unlock()
		return RunView{}, err
	}
	wasPaused := r.State == paused
	r.State = paused
	view := m.view(r)
	m.mu.Unlock()
	if !wasPaused {
		m.jobs.CancelRun(id)
		m.changed()
	}
	return m.titled(view), nil
}

func (m *Manager) Resume(id string) (RunView, error) {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	m.mu.Lock()
	r, err := m.controllable(id, "resumed")
	if err != nil {
		m.mu.Unlock()
		return RunView{}, err
	}
	wasPaused := r.State == paused
	var ids []string
	if wasPaused {
		r.State, ids = queued, r.leftIDs()
	}
	view := m.view(r)
	m.mu.Unlock()
	if wasPaused {
		m.queue(r, ids)
		m.changed()
	}
	return m.titled(view), nil
}

// Cancel takes the run's waiting items out of line; those being worked on
// finish.
func (m *Manager) Cancel(id string) (RunView, error) {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	m.mu.Lock()
	r, err := m.controllable(id, "cancelled")
	if err != nil {
		m.mu.Unlock()
		return RunView{}, err
	}
	m.finish(r, cancelled)
	view := m.view(r)
	m.mu.Unlock()
	m.jobs.CancelRun(id)
	m.changed()
	return m.titled(view), nil
}

// controllable is the unfinished run id, if it can be paused, resumed or
// cancelled. Caller holds mu.
func (m *Manager) controllable(id, how string) (*Run, error) {
	r := m.unfinished(id)
	switch {
	case r == nil:
		return nil, usererr.NotFound("That task has finished, or never was.")
	case m.kind(r.Kind).direct != nil:
		return nil, usererr.Error("Looking for new files can't be " + how + ".")
	}
	return r, nil
}

// unavailable says why runs of a kind can't go on, as MiTube is set up
// now; empty if they can.
func (m *Manager) unavailable(kind string) string {
	k := m.kind(kind)
	switch {
	case k == nil:
		return "MiTube no longer knows this task."
	case !k.Available:
		return k.Unavailable
	}
	return ""
}

// Retry puts the run's failed items back in line, and the run back among
// the unfinished ones if it had finished.
func (m *Manager) Retry(id string) (RunView, error) {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	m.mu.Lock()
	r := m.unfinished(id)
	if r == nil {
		if i := slices.IndexFunc(m.state.History, func(x *Run) bool { return x.ID == id }); i >= 0 {
			r = m.state.History[i]
		}
	}
	switch {
	case r == nil:
		m.mu.Unlock()
		return RunView{}, usererr.NotFound("Task not found.")
	case r.State == cancelled:
		m.mu.Unlock()
		return RunView{}, usererr.Error("This task was cancelled. Start it again instead.")
	case len(r.Failed) == 0:
		m.mu.Unlock()
		return RunView{}, usererr.Error("Nothing failed.")
	}
	if why := m.unavailable(r.Kind); why != "" {
		m.mu.Unlock()
		return RunView{}, usererr.Error(why)
	}
	ids := make([]string, len(r.Failed))
	for i, f := range r.Failed {
		ids[i] = f.ID
	}
	r.Failed = nil
	if r.isFinished() {
		m.state.History = slices.DeleteFunc(m.state.History, func(x *Run) bool { return x == r })
		m.state.Runs = append(m.state.Runs, r)
		r.State, r.Finished, r.left = queued, time.Time{}, map[string]bool{}
	}
	for _, id := range ids {
		r.left[id] = true
	}
	r.LeftIDs = append(r.LeftIDs, ids...)
	isPaused := r.State == paused
	view := m.view(r)
	m.mu.Unlock()
	if !isPaused {
		m.queue(r, ids)
	}
	m.changed()
	return m.titled(view), nil
}

// view: caller holds mu.
func (m *Manager) view(r *Run) RunView {
	return RunView{RunInfo: r.RunInfo, Left: len(r.left), Failed: slices.Clone(r.Failed[:min(len(r.Failed), shownFailures)]),
		FailedCount: len(r.Failed), Notes: slices.Clone(r.Notes[:min(len(r.Notes), shownNotes)]), NoteCount: len(r.Notes)}
}

// titled names the failed and noted videos, as far as the library still
// knows them. Caller doesn't hold mu.
func (m *Manager) titled(v RunView) RunView {
	for i, f := range v.Failed {
		v.Failed[i].Title = m.videoTitle(f.ID)
	}
	for i, n := range v.Notes {
		v.Notes[i].Title = m.videoTitle(n.ID)
	}
	v.Failed, v.Notes = nonNil(v.Failed), nonNil(v.Notes)
	return v
}

// videoTitle: empty for a video the library no longer knows.
func (m *Manager) videoTitle(id string) string {
	video, _ := m.svc.Library.Find(id)
	return video.Title
}
