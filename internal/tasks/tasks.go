// Package tasks runs the work admins start from the Tasks page. A run
// makes something (copies, subtitles, titles…) for a list of videos fixed
// when it starts, on the library's job queues. Runs, settings and how long
// past work took are kept in data/tasks.json, so an unfinished run goes on
// after a restart.
package tasks

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/faces"
	"mitube/internal/jobs"
	"mitube/internal/library"
	"mitube/internal/picsearch"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
)

// Services are what runs work with.
type Services struct {
	Library   *library.Library
	Subtitles *subtitles.Service
	Suggest   *suggest.Service
	Faces     *faces.Service
	Pictures  *picsearch.Service
	Rescan    func() error // reads the library from disk again
	OnChange  func()       // told when runs, queues or settings change; must return quickly
}

type Manager struct {
	file      string
	svc       Services
	jobs      *jobs.Scheduler
	kinds     []*kind
	minute    time.Duration // the unit of the new-file check's setting
	saveDelay time.Duration // progress is saved at most this often

	ctl         sync.Mutex // one change to runs at a time; taken before mu, never while holding it
	libraryRead bool       // run items may go in line; guarded by ctl

	mu     sync.Mutex
	state  stored
	saving *time.Timer // a save of progress, soon

	saveMu      sync.Mutex // one write of the file at a time, newest last
	settingsMu  sync.Mutex // one change of settings at a time, so the last stored is the one applied
	stop        chan struct{}
	settingsSet chan struct{}
}

// stored is tasks.json.
type stored struct {
	Settings Settings         `json:"settings"`
	Runs     []*Run           `json:"runs"`     // unfinished, oldest first
	History  []*Run           `json:"history"`  // finished, newest first
	Measured map[string]*Rate `json:"measured"` // how long past work took, by queue
}

const historyLength = 100

// Open reads the file, if there is one. Nothing runs before Start.
func Open(file string) (*Manager, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	m := &Manager{
		file: file, minute: time.Minute, saveDelay: 3 * time.Second,
		stop: make(chan struct{}), settingsSet: make(chan struct{}, 1),
		state: stored{Settings: defaults, Measured: map[string]*Rate{}},
	}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &m.state)
	}
	if err == nil {
		err = m.state.Settings.check()
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if m.state.Measured == nil {
		m.state.Measured = map[string]*Rate{}
	}
	for _, r := range m.state.Runs {
		r.left = make(map[string]bool, len(r.LeftIDs))
		for _, id := range r.LeftIDs {
			r.left[id] = true
		}
	}
	return m, nil
}

// Start puts the settings to use, goes on with the unfinished runs once
// the library has been read (a paused one stays paused) and starts
// looking for new files.
func (m *Manager) Start(svc Services) {
	m.svc, m.jobs = svc, svc.Library.Jobs()
	m.kinds = m.catalog()
	m.apply(m.state.Settings)
	m.jobs.Watch(m.noticed)

	m.ctl.Lock()
	m.mu.Lock()
	for _, r := range slices.Clone(m.state.Runs) {
		why := m.unavailable(r.Kind)
		switch {
		case why != "":
			r.Error = why
			m.finish(r, cancelled)
		case r.State != paused:
			r.State = queued
		}
	}
	m.mu.Unlock()
	m.ctl.Unlock()
	go m.watchFolders()
	if svc.Library.Loading() {
		go m.queueOnceRead()
		return
	}
	m.queueUnfinished()
}

// queueOnceRead waits for the library's first reading: until then it
// knows none of the runs' videos, and their work would find nothing to do.
func (m *Manager) queueOnceRead() {
	select {
	case <-m.stop:
	case <-m.svc.Library.Loaded():
		m.queueUnfinished()
	}
}

// queueUnfinished puts the items of the runs not paused in line, and those
// of runs started, resumed or retried from now on as they come.
func (m *Manager) queueUnfinished() {
	m.ctl.Lock()
	defer m.ctl.Unlock()
	m.libraryRead = true
	m.mu.Lock()
	var runs []*Run
	var left [][]string
	for _, r := range m.state.Runs {
		if r.State != paused {
			runs, left = append(runs, r), append(left, r.leftIDs())
		}
	}
	m.mu.Unlock()
	for i, r := range runs {
		m.queue(r, left[i])
	}
}

// Close stops looking for new files and saves how the runs are going.
func (m *Manager) Close() error {
	close(m.stop)
	return m.save()
}

// changed saves now, and tells. Caller holds neither lock but maybe ctl.
func (m *Manager) changed() {
	m.saveLogged()
	m.svc.OnChange()
}

// saveSoon: caller holds mu.
func (m *Manager) saveSoon() {
	if m.saving == nil {
		m.saving = time.AfterFunc(m.saveDelay, m.saveLogged)
	}
}

func (m *Manager) saveLogged() {
	if err := m.save(); err != nil {
		log.Printf("tasks: saving: %v", err)
	}
}

func (m *Manager) save() error {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	m.mu.Lock()
	if m.saving != nil {
		m.saving.Stop()
		m.saving = nil
	}
	for _, r := range m.state.Runs {
		r.leftIDs()
	}
	b, err := atomicfile.JSON(m.state)
	m.mu.Unlock()
	if err != nil {
		return err
	}
	return atomicfile.Write(m.file, b, 0o600)
}

// Rate is how long a queue's work took, so far.
type Rate struct {
	Seconds      float64 `json:"seconds"`      // spent on the work
	VideoSeconds float64 `json:"videoSeconds"` // the length of the videos it was done on
	Videos       int     `json:"videos"`
}

// rateMemory: past it, older work counts for less, as machines and
// services change.
const rateMemory = 200

func (r *Rate) add(seconds, length float64) {
	if r.Videos >= rateMemory {
		r.Seconds, r.VideoSeconds, r.Videos = r.Seconds/2, r.VideoSeconds/2, r.Videos/2
	}
	r.Seconds += seconds
	r.VideoSeconds += length
	r.Videos++
}

// perLength guesses the seconds work on videos this long takes; 0 until
// some was timed.
func (r Rate) perLength(length float64) int {
	if r.VideoSeconds == 0 {
		return 0
	}
	return int(length * r.Seconds / r.VideoSeconds)
}

// perVideo guesses the seconds work on this many videos takes; 0 until
// some was timed.
func (r Rate) perVideo(videos int) int {
	if r.Videos == 0 {
		return 0
	}
	return int(float64(videos) * r.Seconds / float64(r.Videos))
}

// leftAsItWas: the work found the video's subtitles fixed by hand and left
// them, at once, which says nothing of how long making them takes.
func leftAsItWas(result any) bool {
	made, ok := result.(subtitles.Made)
	return ok && made.KeptFixed
}

func (m *Manager) measure(c jobs.Change, v library.Video) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.state.Measured[c.Queue]
	if r == nil {
		r = &Rate{}
		m.state.Measured[c.Queue] = r
	}
	r.add(c.Took.Seconds(), v.Duration)
	m.saveSoon()
}
