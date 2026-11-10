// Package playlists keeps playlists ("Summer 2026", "Leo's favourites") in
// one readable file, library/playlists.json, so they are archived with the
// videos. Videos are referenced by folder name.
//
// Anyone can make playlists. A playlist is private (only its owner sees
// it) or family (everyone signed in sees it). Owners edit their own; admins
// may also edit family playlists, but never see someone's private ones.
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
	"mitube/internal/auth"
	"mitube/internal/usererr"
)

const File = "playlists.json"

const (
	Private = "private"
	Family  = "family"
)

var (
	ErrNotFound = usererr.NotFound("Playlist not found.")
	ErrNotYours = usererr.Forbidden("Only the playlist's owner can change it.")
)

type Playlist struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Visibility  string    `json:"visibility"` // private | family
	Videos      []string  `json:"videos"`     // video folder names, in play order
	OwnerID     string    `json:"ownerId,omitempty"`
	CreatedBy   string    `json:"createdBy"` // owner's name, readable without the app
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
}

func (p Playlist) VisibleTo(u *auth.User) bool { return p.Visibility == Family || p.OwnerID == u.ID }

func (p Playlist) EditableBy(u *auth.User) bool {
	return p.OwnerID == u.ID || u.IsAdmin() && p.Visibility == Family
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
	if err := json.Unmarshal(b, &st.lists); err != nil {
		return nil, err
	}
	for i := range st.lists { // playlists from before visibility existed were family-wide
		if st.lists[i].Visibility == "" {
			st.lists[i].Visibility = Family
		}
	}
	return st, nil
}

// Visible lists the playlists v may see: their own, then family ones.
func (st *Store) Visible(u *auth.User) []Playlist {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []Playlist
	for _, p := range st.lists {
		if p.VisibleTo(u) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b Playlist) int {
		return boolToInt(b.OwnerID == u.ID) - boolToInt(a.OwnerID == u.ID)
	})
	return out
}

// Get returns a playlist regardless of who asks (e.g. for guest links).
func (st *Store) Get(id string) (Playlist, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(id)
	if i < 0 {
		return Playlist{}, false
	}
	return st.lists[i], true
}

// GetFor returns a playlist only if v may see it (else ErrNotFound, so
// private playlists don't reveal that they exist).
func (st *Store) GetFor(id string, u *auth.User) (Playlist, error) {
	p, ok := st.Get(id)
	if !ok || !p.VisibleTo(u) {
		return Playlist{}, ErrNotFound
	}
	return p, nil
}

// Edit is what people can change about a playlist.
type Edit struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Visibility  string   `json:"visibility"`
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
	case e.Visibility != Private && e.Visibility != Family:
		return usererr.Error("Choose who can see the playlist.")
	}
	seen := map[string]bool{}
	e.Videos = slices.DeleteFunc(slices.Clone(e.Videos), func(id string) bool {
		dup := seen[id]
		seen[id] = true
		return dup || id == ""
	})
	if e.Videos == nil {
		e.Videos = []string{}
	}
	return nil
}

func (st *Store) Create(e Edit, ownerID, ownerName string) (Playlist, error) {
	if err := e.clean(); err != nil {
		return Playlist{}, err
	}
	b := make([]byte, 6)
	rand.Read(b)
	now := time.Now().UTC()
	p := Playlist{ID: "pl_" + hex.EncodeToString(b), Title: e.Title, Description: e.Description,
		Visibility: e.Visibility, Videos: e.Videos, OwnerID: ownerID, CreatedBy: ownerName, Created: now, Updated: now}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.lists = append(st.lists, p)
	return p, st.save()
}

func (st *Store) Update(id string, e Edit, u *auth.User) (Playlist, error) {
	if err := e.clean(); err != nil {
		return Playlist{}, err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	p, err := st.editable(id, u)
	if err != nil {
		return Playlist{}, err
	}
	// Only the owner decides who may see their playlist.
	if p.OwnerID != u.ID {
		e.Visibility = p.Visibility
	}
	p.Title, p.Description, p.Visibility, p.Videos, p.Updated = e.Title, e.Description, e.Visibility, e.Videos, time.Now().UTC()
	return *p, st.save()
}

func (st *Store) Delete(id string, u *auth.User) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, err := st.editable(id, u); err != nil {
		return err
	}
	i := st.index(id)
	st.lists = slices.Delete(st.lists, i, i+1)
	return st.save()
}

// ReplaceVideo points every playlist at a video's new ID (after an import).
func (st *Store) ReplaceVideo(from, to string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	changed := false
	for i := range st.lists {
		if j := slices.Index(st.lists[i].Videos, from); j >= 0 {
			st.lists[i].Videos[j] = to
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return st.save()
}

// editable finds a playlist v may change. Caller holds st.mu.
func (st *Store) editable(id string, u *auth.User) (*Playlist, error) {
	i := st.index(id)
	if i < 0 || !st.lists[i].VisibleTo(u) {
		return nil, ErrNotFound
	}
	if !st.lists[i].EditableBy(u) {
		return nil, ErrNotYours
	}
	return &st.lists[i], nil
}

func (st *Store) index(id string) int {
	return slices.IndexFunc(st.lists, func(p Playlist) bool { return p.ID == id })
}

func (st *Store) save() error { return atomicfile.WriteJSON(st.path, st.lists, 0o644) }

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
