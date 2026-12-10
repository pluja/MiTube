package tasks

import (
	"slices"

	"mitube/internal/library"
	"mitube/internal/usererr"
)

// Undo puts back what a finished run changed in videos' details, such as
// the titles an AI wrote, as changes by by. What was changed again since
// is left as it is.
func (m *Manager) Undo(id string, by library.Author) (library.Undone, error) {
	m.mu.Lock()
	unfinished := m.unfinished(id) != nil
	known := slices.ContainsFunc(m.state.History, func(r *Run) bool { return r.ID == id })
	m.mu.Unlock()
	switch {
	case unfinished:
		return library.Undone{}, usererr.Error("This task hasn't finished. Cancel it, or wait until it's done.")
	case !known:
		return library.Undone{}, usererr.NotFound("Task not found.")
	}
	return m.svc.Library.UndoRun(id, by), nil
}
