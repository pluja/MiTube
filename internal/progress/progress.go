// Package progress remembers where each person stopped watching, so they
// can continue on another device. Stored in data/progress/<user>.json.
package progress

import (
	"encoding/json"
	"errors"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mitube/internal/atomicfile"
)

type Entry struct {
	Time     float64   `json:"t"`
	Duration float64   `json:"d"`
	At       time.Time `json:"at"`
}

type Store struct {
	dir   string
	mu    sync.Mutex
	cache map[string]map[string]Entry
}

func Open(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, "progress")
	return &Store{dir: dir, cache: map[string]map[string]Entry{}}, os.MkdirAll(dir, 0o700)
}

// load fails on a file it can't read, so a later Set doesn't write over
// what someone could still repair.
func (s *Store) load(user string) (map[string]Entry, error) {
	if m, ok := s.cache[user]; ok {
		return m, nil
	}
	m := map[string]Entry{}
	b, err := os.ReadFile(filepath.Join(s.dir, user+".json"))
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	s.cache[user] = m
	return m, nil
}

func (s *Store) All(user string) map[string]Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.load(user)
	if err != nil {
		log.Printf("progress: %s: %v", user, err)
		return map[string]Entry{}
	}
	return maps.Clone(m)
}

// Positions near the start or end clear the entry.
func (s *Store) Set(user, video string, t, d float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.load(user)
	if err != nil {
		return err
	}
	if d <= 0 || t < 5 || t > d-5 {
		delete(m, video)
	} else {
		m[video] = Entry{t, d, time.Now().UTC()}
	}
	return atomicfile.WriteJSON(filepath.Join(s.dir, user+".json"), m, 0o600)
}
