// Package progress remembers where each person stopped watching, so they
// can continue on another device. Stored in data/progress/<user>.json.
package progress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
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

func (s *Store) load(user string) map[string]Entry {
	if m, ok := s.cache[user]; ok {
		return m
	}
	m := map[string]Entry{}
	if b, err := os.ReadFile(filepath.Join(s.dir, user+".json")); err == nil {
		json.Unmarshal(b, &m)
	}
	s.cache[user] = m
	return m
}

func (s *Store) All(user string) map[string]Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Entry{}
	for k, v := range s.load(user) {
		out[k] = v
	}
	return out
}

// Set records a position; positions near the start or end clear it.
func (s *Store) Set(user, video string, t, d float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.load(user)
	if d <= 0 || t < 5 || t > d-5 {
		delete(m, video)
	} else {
		m[video] = Entry{t, d, time.Now().UTC()}
	}
	b, _ := json.Marshal(m)
	tmp := filepath.Join(s.dir, "."+user+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, user+".json"))
}

// Recent returns video IDs with an unfinished position, newest first.
func (s *Store) Recent(user string, n int) []string {
	all := s.All(user)
	ids := make([]string, 0, len(all))
	for id := range all {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return all[ids[i]].At.After(all[ids[j]].At) })
	return ids[:min(n, len(ids))]
}
