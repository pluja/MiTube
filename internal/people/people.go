// Package people keeps profiles for the names in meta.json "people". They
// live in the library so they are archived with the videos:
//
//	library/people.json        profiles, by name
//	library/people/maya.jpg    photos
//
// A profile linked to a family account shows its photo on that account's
// comments and likes, and its owner may edit it.
package people

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"mitube/internal/atomicfile"
	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

const File = "people.json"

var errNotYours = usererr.Forbidden("You can only edit your own profile.")

type Person struct {
	Name        string    `json:"name"` // as tagged in videos
	Bio         string    `json:"bio,omitempty"`
	Birthday    string    `json:"birthday,omitempty"`    // YYYY-MM-DD
	Photo       string    `json:"photo,omitempty"`       // file in library/, e.g. people/maya.jpg
	AccountID   string    `json:"accountId,omitempty"`   // linked family account…
	AccountName string    `json:"accountName,omitempty"` // …and its name, readable without the app
	Updated     time.Time `json:"updated"`
}

func (p Person) EditableBy(u *auth.User) bool {
	return u.IsAdmin() || p.AccountID != "" && p.AccountID == u.ID
}

type Store struct {
	root string // library root
	mu   sync.Mutex
	list []Person
}

func Open(libraryRoot string) (*Store, error) {
	st := &Store{root: libraryRoot}
	b, err := os.ReadFile(filepath.Join(libraryRoot, File))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	return st, json.Unmarshal(b, &st.list)
}

func (st *Store) All() []Person {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.list)
}

// Names match case-insensitively, like tags. A person without a profile
// yet comes back empty but named.
// Birthdays are by name, for those who have one.
func (st *Store) Birthdays() map[string]string {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := map[string]string{}
	for _, p := range st.list {
		if p.Birthday != "" {
			out[p.Name] = p.Birthday
		}
	}
	return out
}

func (st *Store) Get(name string) Person {
	st.mu.Lock()
	defer st.mu.Unlock()
	if i := st.index(name); i >= 0 {
		return st.list[i]
	}
	return Person{Name: name}
}

func (st *Store) PhotoFile(p Person) string {
	if p.Photo == "" {
		return ""
	}
	return filepath.Join(st.root, p.Photo)
}

type Profile struct {
	Bio      string `json:"bio"`
	Birthday string `json:"birthday"`
}

func (st *Store) SetProfile(name string, pr Profile, u *auth.User) (Person, error) {
	pr.Bio = strings.TrimSpace(pr.Bio)
	if utf8.RuneCountInString(pr.Bio) > 1000 {
		return Person{}, usererr.Error("Keep the bio under 1000 characters.")
	}
	if pr.Birthday != "" {
		d, err := time.Parse(time.DateOnly, pr.Birthday)
		if err != nil || d.After(time.Now()) {
			return Person{}, usererr.Error("Use a birthday like 2021-05-05, not in the future.")
		}
	}
	return st.update(name, u, func(p *Person) error {
		p.Bio, p.Birthday = pr.Bio, pr.Birthday
		return nil
	})
}

// SetPhoto makes the picture before taking the lock: reading a slow upload
// and running ffmpeg would stall everyone looking at a profile.
func (st *Store) SetPhoto(name string, r io.Reader, u *auth.User) (Person, error) {
	name, err := library.CleanName(name)
	if err != nil {
		return Person{}, err
	}
	if !st.Get(name).EditableBy(u) {
		return Person{}, errNotYours
	}
	if err := os.MkdirAll(filepath.Join(st.root, "people"), 0o755); err != nil {
		return Person{}, err
	}
	rel := st.photoPath(name)
	if err := library.SaveImage(r, filepath.Join(st.root, rel), library.Square); err != nil {
		return Person{}, err
	}
	return st.update(name, u, func(p *Person) error {
		p.Photo = rel
		return nil
	})
}

// photoPath is people/<name>.jpg, or with a number when another person's
// name makes the same file name ("Mary Ann" and "Mary-Ann").
func (st *Store) photoPath(name string) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	base := library.Slug(name)
	for i := 1; ; i++ {
		rel := "people/" + base + ".jpg"
		if i > 1 {
			rel = fmt.Sprintf("people/%s-%d.jpg", base, i)
		}
		if !slices.ContainsFunc(st.list, func(p Person) bool { return p.Photo == rel && !strings.EqualFold(p.Name, name) }) {
			return rel
		}
	}
}

// An account belongs to at most one person; accountID "" unlinks.
func (st *Store) Link(name, accountID, accountName string, u *auth.User) (Person, error) {
	if !u.IsAdmin() {
		return Person{}, usererr.Forbidden("Only admins can link accounts.")
	}
	return st.update(name, u, func(p *Person) error {
		for i := range st.list { // update holds the lock
			if accountID != "" && st.list[i].AccountID == accountID && !strings.EqualFold(st.list[i].Name, p.Name) {
				st.list[i].AccountID, st.list[i].AccountName = "", ""
			}
		}
		p.AccountID, p.AccountName = accountID, accountName
		return nil
	})
}

// The profile is created on first edit.
func (st *Store) update(name string, u *auth.User, fn func(*Person) error) (Person, error) {
	name, err := library.CleanName(name)
	if err != nil {
		return Person{}, err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(name)
	p := Person{Name: name}
	if i >= 0 {
		p = st.list[i]
	}
	if !p.EditableBy(u) {
		return Person{}, errNotYours
	}
	if err := fn(&p); err != nil {
		return Person{}, err
	}
	p.Updated = time.Now().UTC()
	if i >= 0 {
		st.list[i] = p
	} else {
		st.list = append(st.list, p)
	}
	return p, atomicfile.WriteJSON(filepath.Join(st.root, File), st.list, 0o644)
}

func (st *Store) index(name string) int {
	return slices.IndexFunc(st.list, func(p Person) bool { return strings.EqualFold(p.Name, name) })
}
