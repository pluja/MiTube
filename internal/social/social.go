// Package social stores comments, likes and view counts in each video
// folder's comments.json, so they are archived with the video. Names are
// stored alongside user IDs so the file makes sense on its own.
package social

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
	"mitube/internal/usererr"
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

// load fails on a file it can't read or parse, and then caches nothing: an
// update would write over comments someone could still repair.
func (s *Store) load(dir string) (*Data, error) {
	if d, ok := s.cache[dir]; ok {
		return d, nil
	}
	d := &Data{}
	b, err := os.ReadFile(filepath.Join(dir, File))
	if err == nil {
		err = json.Unmarshal(b, d)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, File), err)
	}
	s.cache[dir] = d
	return d, nil
}

// Get shows nothing for a file that can't be read.
func (s *Store) Get(dir string) Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.load(dir)
	if err != nil {
		log.Print("social: ", err)
		return Data{}
	}
	return d.clone()
}

func (s *Store) Views(dir string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.load(dir)
	if err != nil {
		log.Print("social: ", err)
		return 0
	}
	return d.Views
}

// If fn fails, nothing changes.
func (s *Store) Update(dir string, fn func(*Data) error) (Data, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.load(dir)
	if err != nil {
		return Data{}, err
	}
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

func (s *Store) Forget(dir string) {
	s.mu.Lock()
	delete(s.cache, dir)
	s.mu.Unlock()
}

func (s *Store) Move(from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := atomicfile.Move(filepath.Join(from, File), filepath.Join(to, File))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	delete(s.cache, from)
	delete(s.cache, to)
	return nil
}

// Reindex reloads in the background so ByAuthor never has to read the disk.
func (s *Store) Reindex(dirs []string) {
	s.mu.Lock()
	s.cache = map[string]*Data{}
	s.mu.Unlock()
	go func() {
		for _, dir := range dirs {
			s.mu.Lock()
			if _, err := s.load(dir); err != nil {
				log.Print("social: ", err)
			}
			s.mu.Unlock()
		}
	}()
}

type Authored struct {
	Comment
	Dir string
}

// Only folders loaded so far are searched (all of them once Reindex is done).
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

// LikedBy are the folders of the videos the user likes. Only folders
// loaded so far are searched, as with ByAuthor.
func (s *Store) LikedBy(userID string) map[string]bool {
	liked := map[string]bool{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for dir, d := range s.cache {
		if slices.ContainsFunc(d.Likes, func(l Like) bool { return l.UserID == userID }) {
			liked[dir] = true
		}
	}
	return liked
}

var ErrNotFound = usererr.NotFound("Comment not found.")
