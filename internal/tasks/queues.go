package tasks

import (
	"cmp"
	"slices"

	"mitube/internal/faces"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/picsearch"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
	"mitube/internal/usererr"
)

var queueTitles = map[string]string{
	library.ProbeQueue:      "Reading new videos",
	library.WebCopyQueue:    "Web copies",
	library.SmallCopyQueue:  "Small copies",
	library.StoryboardQueue: "Seek previews",
	library.ChecksumQueue:   "Fingerprints and checks",
	faces.QueueName:         "Finding faces",
	subtitles.QueueName:     "Subtitles",
	suggest.SuggestQueue:    "AI suggestions",
	suggest.ApplyQueue:      "AI titles",
	picsearch.QueueName:     "Indexing pictures",
}

// QueueView is a job queue as the API shows it.
type QueueView struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Heavy   bool     `json:"heavy"`
	Paused  bool     `json:"paused"`
	Why     string   `json:"why,omitempty"` // paused by its own work, not a person: why
	Working *Working `json:"working"`       // null when idle
	Waiting int      `json:"waiting"`
	Failed  int      `json:"failed"` // since the queue was last idle
	Left    int      `json:"left"`   // seconds, guessed from its work so far; 0 when unknown
}

type Working struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Progress float64 `json:"progress"` // 0..1, when known
}

// Live is what changes as work goes on.
type Live struct {
	Runs   []RunView   `json:"runs"` // unfinished, oldest first
	Queues []QueueView `json:"queues"`
	Paused bool        `json:"paused"` // all queues
}

type Overview struct {
	Catalog []Kind `json:"catalog"`
	Live
	History  []RunView `json:"history"` // newest first
	Settings Settings  `json:"settings"`
}

func (m *Manager) Overview() Overview {
	m.mu.Lock()
	history := make([]RunView, len(m.state.History))
	for i, r := range m.state.History {
		history[i] = m.view(r)
	}
	settings := m.state.Settings
	m.mu.Unlock()
	for i := range history {
		history[i] = m.titled(history[i])
	}
	return Overview{Catalog: m.Catalog(), Live: m.Live(), History: history, Settings: settings}
}

func (m *Manager) Live() Live {
	m.mu.Lock()
	runs := make([]RunView, len(m.state.Runs))
	for i, r := range m.state.Runs {
		runs[i] = m.view(r)
	}
	m.mu.Unlock()
	for i := range runs {
		runs[i] = m.titled(runs[i])
	}
	var queues []QueueView
	for _, q := range m.jobs.Queues() {
		report := q.Report()
		v := QueueView{Name: report.Name, Title: cmp.Or(queueTitles[report.Name], report.Name), Heavy: report.Heavy,
			Paused: report.Paused, Why: report.Why, Waiting: report.Waiting, Failed: len(report.Batch.Failed), Left: report.Batch.Left}
		if report.Working != "" {
			v.Working = &Working{ID: report.Working, Title: report.Working, Progress: report.Progress}
			if video, ok := m.svc.Library.Find(report.Working); ok {
				v.Working.Title = video.Title
			}
		}
		queues = append(queues, v)
	}
	return Live{Runs: runs, Queues: queues, Paused: m.jobs.Paused()}
}

func (m *Manager) named(name string) (*jobs.Queue, error) {
	if q := m.jobs.Queue(name); q != nil {
		return q, nil
	}
	return nil, usererr.NotFound("There's no such queue.")
}

func (m *Manager) PauseQueue(name string) error {
	q, err := m.named(name)
	if err != nil {
		return err
	}
	q.Pause()
	m.svc.OnChange()
	return nil
}

func (m *Manager) ResumeQueue(name string) error {
	q, err := m.named(name)
	if err != nil {
		return err
	}
	q.Resume()
	m.svc.OnChange()
	return nil
}

// CancelQueue takes everything waiting in the queue out of line, and so
// cancels the runs whose items wait in it; paused ones have none there.
func (m *Manager) CancelQueue(name string) error {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	q, err := m.named(name)
	if err != nil {
		return err
	}
	m.mu.Lock()
	var runs []string
	for _, r := range slices.Clone(m.state.Runs) {
		if m.kind(r.Kind).queue == name && r.State != paused {
			m.finish(r, cancelled)
			runs = append(runs, r.ID)
		}
	}
	m.mu.Unlock()
	for _, id := range runs {
		m.jobs.CancelRun(id)
	}
	q.Cancel()
	m.changed()
	return nil
}

// RetryQueue puts what failed since the queue was last idle back in line.
func (m *Manager) RetryQueue(name string) error {
	q, err := m.named(name)
	if err != nil {
		return err
	}
	q.Retry()
	m.svc.OnChange()
	return nil
}

func (m *Manager) PauseAll() {
	m.jobs.Pause()
	m.svc.OnChange()
}

func (m *Manager) ResumeAll() {
	m.jobs.Resume()
	m.svc.OnChange()
}
