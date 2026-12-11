package library

import (
	"errors"
	"strings"
)

// WithName lists the videos whose people or authors include name, whatever
// its case: those waiting in the Inbox or hidden too.
func (l *Library) WithName(name string) []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var ids []string
	for _, videos := range []map[string]*Video{l.byID, l.held} {
		for _, v := range videos {
			if ContainsFold(v.People, name) || ContainsFold(v.Authors, name) {
				ids = append(ids, v.ID)
			}
		}
	}
	return ids
}

// RenamePerson puts to wherever from is among the people and authors of
// the videos ids, once: a video that has both keeps one. Each change is in
// the video's history as by's. It answers the videos changed and those that
// couldn't be; run again, it does only what's left.
func (l *Library) RenamePerson(ids []string, from, to string, by Author) (changed []string, failed map[string]error) {
	updated, failed := l.EditMetas(ids, by, func(_ string, m *Meta) error {
		m.People = RenamedIn(m.People, from, to)
		m.Authors = RenamedIn(m.Authors, from, to)
		return nil
	})
	for id, err := range failed {
		if errors.Is(err, ErrNotFound) { // moved to the trash meanwhile, name and all
			delete(failed, id)
		}
	}
	for id := range updated {
		changed = append(changed, id)
	}
	return changed, failed
}

// RenamedIn is names with from replaced by to, each name once.
func RenamedIn(names []string, from, to string) []string {
	if names == nil {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if strings.EqualFold(name, from) {
			name = to
		}
		if !ContainsFold(out, name) {
			out = append(out, name)
		}
	}
	return out
}
