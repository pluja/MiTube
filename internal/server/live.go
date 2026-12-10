package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"mitube/internal/auth"
	"mitube/internal/jobs"
)

// Live events tell open pages what changed, as Server-Sent Events, so they
// needn't ask again and again.
const (
	heartbeat       = 25 * time.Second // a comment, so proxies keep the stream open
	liveThrottle    = time.Second      // at most one round of events a second
	mostVideoEvents = 50               // past this, one library event says it all
)

// hub keeps track of what each open stream hasn't been told yet.
type hub struct {
	mu        sync.Mutex
	listeners map[*listener]bool
	closed    bool
	done      chan struct{} // closed on shutdown

	inboxChanges atomic.Uint64 // told so far; the Inbox's counts may differ after each
	inboxMu      sync.Mutex    // held while counting, so streams asking meanwhile wait for the count
	inboxCounted uint64        // inboxChanges as inboxJSON was counted
	inboxJSON    []byte
}

type listener struct {
	admin bool // as its session last said; only the stream's goroutine reads it again
	wake  chan struct{}

	mu   sync.Mutex
	news news
}

type news struct {
	library, tasks, inbox bool // tasks and inbox: for admins only
	videos                map[string]bool
}

func newHub() *hub { return &hub{listeners: map[*listener]bool{}, done: make(chan struct{})} }

func (h *hub) LibraryChanged() { h.tellInbox(func(n *news) { n.library = true }) }

func (h *hub) VideoChanged(id string) { h.tellInbox(func(n *news) { n.video(id) }) }

// jobChanged: work finished may change the Inbox's counts (a face scan
// adds faces to name), so the next count is made afresh; open pages aren't
// told of each.
func (h *hub) jobChanged(c jobs.Change) {
	if c.State == "done" || c.State == "failed" {
		h.inboxChanges.Add(1)
	}
	h.tell(func(n *news) { n.video(c.ID); n.tasks = true })
}

func (h *hub) tasksChanged() { h.tell(func(n *news) { n.tasks = true }) }

func (h *hub) inboxChanged() { h.tellInbox(func(*news) {}) }

// tellInbox tells of a change that may change the Inbox's counts.
func (h *hub) tellInbox(change func(*news)) {
	h.inboxChanges.Add(1)
	h.tell(func(n *news) { change(n); n.inbox = true })
}

// countedInbox is the Inbox's counts as JSON, counted once after each
// change however many admins' streams ask.
func (h *hub) countedInbox(count func() inboxCounts) ([]byte, error) {
	h.inboxMu.Lock()
	defer h.inboxMu.Unlock()
	changes := h.inboxChanges.Load()
	if h.inboxJSON != nil && h.inboxCounted == changes {
		return h.inboxJSON, nil
	}
	b, err := json.Marshal(count())
	if err != nil {
		return nil, err
	}
	h.inboxJSON, h.inboxCounted = b, changes
	return b, nil
}

func (n *news) video(id string) {
	if len(n.videos) >= mostVideoEvents {
		n.library = true
		return
	}
	if n.videos == nil {
		n.videos = map[string]bool{}
	}
	n.videos[id] = true
}

func (h *hub) tell(change func(*news)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for l := range h.listeners {
		l.mu.Lock()
		change(&l.news)
		l.mu.Unlock()
		l.nudge()
	}
}

func (l *listener) nudge() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *listener) take() news {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.news
	l.news = news{}
	return n
}

// listen is false once the hub is closed. Admins are told how tasks and
// the Inbox stand right away.
func (h *hub) listen(admin bool) (*listener, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, false
	}
	l := &listener{admin: admin, wake: make(chan struct{}, 1), news: news{tasks: admin, inbox: admin}}
	if admin {
		l.nudge()
	}
	h.listeners[l] = true
	return l, true
}

func (h *hub) leave(l *listener) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.listeners, l)
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		h.closed = true
		close(h.done)
	}
}

// CloseStreams ends the live event streams, which would otherwise keep a
// shutdown waiting.
func (s *Server) CloseStreams() { s.live.close() }

func (s *Server) liveEvents(w http.ResponseWriter, r *http.Request, u *auth.User) {
	l, ok := s.live.listen(u.IsAdmin())
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "MiTube is shutting down.")
		return
	}
	defer s.live.leave(l)
	rc := http.NewResponseController(w)
	// A stream lasts as long as the page is open; where writes can't have
	// a deadline, there's none to lift.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no") // or nginx holds the events back
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, "retry: 5000\n\n"); err != nil || rc.Flush() != nil {
		return
	}

	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	var throttle <-chan time.Time // while set, news waits
	var inbox []byte              // as last sent
	for {
		wake := l.wake
		if throttle != nil {
			wake = nil
		}
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-s.live.done:
			return
		case <-throttle:
			throttle = nil
			continue
		case <-beat.C:
			if !s.stillSignedIn(r, l) {
				return
			}
			_, err = io.WriteString(w, ": still here\n\n")
		case <-wake:
			if !s.stillSignedIn(r, l) {
				return
			}
			err = s.tellNews(w, l, &inbox)
			throttle = time.After(liveThrottle)
		}
		if err != nil || rc.Flush() != nil {
			return
		}
	}
}

// stillSignedIn reads the stream's session again: a person removed or
// signed out since is told nothing more, and one no longer an admin only
// what family members are.
func (s *Server) stillSignedIn(r *http.Request, l *listener) bool {
	u := s.currentUser(r)
	l.admin = u.IsAdmin()
	return u != nil
}

// tellNews writes what l hasn't been told: inbox only when its counts
// changed since they were last sent.
func (s *Server) tellNews(w io.Writer, l *listener, inbox *[]byte) error {
	n := l.take()
	type event struct {
		name string
		data any
	}
	var events []event
	if n.library {
		events = append(events, event{"library", struct{}{}})
	}
	for _, id := range slices.Sorted(maps.Keys(n.videos)) {
		// The IDs of source videos not shown hold their file names.
		if _, shown := s.lib.Get(id); shown || l.admin {
			events = append(events, event{"video", map[string]string{"id": id}})
		}
	}
	if l.admin && n.tasks {
		events = append(events, event{"tasks", s.tasks.Live()})
	}
	if l.admin && n.inbox {
		counts, err := s.live.countedInbox(s.inboxCounts)
		if err != nil {
			return err
		}
		if !bytes.Equal(counts, *inbox) {
			*inbox = counts
			events = append(events, event{"inbox", json.RawMessage(counts)})
		}
	}
	for _, e := range events {
		b, err := json.Marshal(e.data)
		if err == nil {
			_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.name, b)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
