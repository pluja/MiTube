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
	"slices"
	"sync"
	"time"

	"mitube/internal/atomicfile"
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
	if err := atomicfile.WriteJSON(filepath.Join(dir, File), &next, 0o644); err != nil {
		return cur.clone(), err
	}
	*cur = next
	return next.clone(), nil
}

// Forget drops one folder's cached data (its video was moved away).
func (s *Store) Forget(dir string) {
	s.mu.Lock()
	delete(s.cache, dir)
	s.mu.Unlock()
}

// Move moves a video's comments to its new folder (after an import).
func (s *Store) Move(from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Rename(filepath.Join(from, File), filepath.Join(to, File))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	delete(s.cache, from)
	delete(s.cache, to)
	return nil
}

// Reindex forgets everything (after a rescan, folders may have moved) and
// reloads the given folders' comments in the background, so ByAuthor
// never has to read the disk.
func (s *Store) Reindex(dirs []string) {
	s.mu.Lock()
	s.cache = map[string]*Data{}
	s.mu.Unlock()
	go func() {
		for _, dir := range dirs {
			s.mu.Lock()
			s.load(dir)
			s.mu.Unlock()
		}
	}()
}

// Authored is a comment and the video folder it belongs to.
type Authored struct {
	Comment
	Dir string
}

// ByAuthor returns someone's n newest comments, across the folders loaded
// so far (all of them, once Reindex is done).
func (s *Store) ByAuthor(authorID string, n int) []Authored {
	var out []Authored
	s.mu.Lock()
	for dir, d := range s.cache {
		for _, c := range d.Comments {
			if c.AuthorID == authorID {
				out = append(out, Authored{c, dir})
			}
		}
	}
	s.mu.Unlock()
	slices.SortFunc(out, func(a, b Authored) int { return b.Created.Compare(a.Created) })
	return out[:min(n, len(out))]
}

var ErrNotFound = errors.New("comment not found")

func NewID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "c_" + hex.EncodeToString(b)
}
