// Package playlists keeps curated lists ("Summer 2026") in one readable
// file, library/playlists.json, so they are archived with the videos. Videos
// are referenced by folder name.
package playlists

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"mitube/internal/atomicfile"
	"mitube/internal/usererr"
)

const File = "playlists.json"

var ErrNotFound = usererr.NotFound("Playlist not found.")

type Playlist struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Videos      []string  `json:"videos"` // video folder names, in play order
	CreatedBy   string    `json:"createdBy"`
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
}

type Store struct {
	path  string
	mu    sync.Mutex
	lists []Playlist
}

func Open(libraryRoot string) (*Store, error) {
	st := &Store{path: filepath.Join(libraryRoot, File)}
	b, err := os.ReadFile(st.path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	return st, json.Unmarshal(b, &st.lists)
}

func (st *Store) All() []Playlist {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.lists)
}

func (st *Store) Get(id string) (Playlist, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(id)
	if i < 0 {
		return Playlist{}, false
	}
	return st.lists[i], true
}

// Edit is what people can change about a playlist.
type Edit struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Videos      []string `json:"videos"`
}

func (e *Edit) clean() error {
	e.Title = strings.Join(strings.Fields(e.Title), " ")
	e.Description = strings.TrimSpace(e.Description)
	switch {
	case e.Title == "":
		return usererr.Error("Give the playlist a name.")
	case utf8.RuneCountInString(e.Title) > 100:
		return usererr.Error("Keep the name under 100 characters.")
	case utf8.RuneCountInString(e.Description) > 2000:
		return usererr.Error("The description is too long.")
	}
	seen := map[string]bool{}
	e.Videos = slices.DeleteFunc(slices.Clone(e.Videos), func(id string) bool {
		dup := seen[id]
		seen[id] = true
		return dup || id == ""
	})
	return nil
}

func (st *Store) Create(e Edit, by string) (Playlist, error) {
	if err := e.clean(); err != nil {
		return Playlist{}, err
	}
	b := make([]byte, 6)
	rand.Read(b)
	now := time.Now().UTC()
	p := Playlist{ID: "pl_" + hex.EncodeToString(b), Title: e.Title, Description: e.Description,
		Videos: e.Videos, CreatedBy: by, Created: now, Updated: now}
	if p.Videos == nil {
		p.Videos = []string{}
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.lists = append(st.lists, p)
	return p, st.save()
}

func (st *Store) Update(id string, e Edit) (Playlist, error) {
	if err := e.clean(); err != nil {
		return Playlist{}, err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(id)
	if i < 0 {
		return Playlist{}, ErrNotFound
	}
	p := &st.lists[i]
	p.Title, p.Description, p.Videos, p.Updated = e.Title, e.Description, e.Videos, time.Now().UTC()
	return *p, st.save()
}

func (st *Store) Delete(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(id)
	if i < 0 {
		return ErrNotFound
	}
	st.lists = slices.Delete(st.lists, i, i+1)
	return st.save()
}

func (st *Store) index(id string) int {
	return slices.IndexFunc(st.lists, func(p Playlist) bool { return p.ID == id })
}

func (st *Store) save() error { return atomicfile.WriteJSON(st.path, st.lists, 0o644) }
