// Package social stores comments, likes and view counts *inside each video
// folder* (comments.json), so they are archived together with the video.
// Names are stored alongside user IDs so the file makes sense on its own.
package social

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const File = "comments.json"

type Comment struct {
	ID       string     `json:"id"`
	Parent   string     `json:"parent,omitempty"` // replies: one level deep
	AuthorID string     `json:"authorId"`
	Author   string     `json:"author"`
	Text     string     `json:"text"`
	Created  time.Time  `json:"created"`
	Edited   *time.Time `json:"edited,omitempty"`
}

type Like struct {
	UserID string    `json:"userId"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
}

type Data struct {
	Comments []Comment `json:"comments"`
	Likes    []Like    `json:"likes"`
	Views    int       `json:"views"`
}

func (d *Data) clone() Data {
	c := *d
	c.Comments = append([]Comment{}, d.Comments...)
	c.Likes = append([]Like{}, d.Likes...)
	return c
}

type Store struct {
	mu    sync.Mutex
	cache map[string]*Data // key: video folder
}

func NewStore() *Store { return &Store{cache: map[string]*Data{}} }

func (s *Store) load(dir string) *Data {
	if d, ok := s.cache[dir]; ok {
		return d
	}
	d := &Data{}
	if b, err := os.ReadFile(filepath.Join(dir, File)); err == nil {
		json.Unmarshal(b, d)
	}
	s.cache[dir] = d
	return d
}

func (s *Store) Get(dir string) Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(dir).clone()
}

// Update applies fn and writes comments.json atomically. If fn fails,
// nothing changes.
func (s *Store) Update(dir string, fn func(*Data) error) (Data, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.load(dir)
	next := cur.clone()
	if err := fn(&next); err != nil {
		return cur.clone(), err
	}
	b, err := json.MarshalIndent(&next, "", "  ")
	if err != nil {
		return cur.clone(), err
	}
	tmp := filepath.Join(dir, "."+File+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return cur.clone(), err
	}
	if err := os.Rename(tmp, filepath.Join(dir, File)); err != nil {
		return cur.clone(), err
	}
	*cur = next
	return next.clone(), nil
}

// Forget drops cached data (after a rescan, folders may have moved).
func (s *Store) Forget() {
	s.mu.Lock()
	s.cache = map[string]*Data{}
	s.mu.Unlock()
}

var ErrNotFound = errors.New("comment not found")

func NewID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "c_" + hex.EncodeToString(b)
}
