// Package people keeps profiles for the people in the videos (the names in
// meta.json "people"): a photo, a short bio and a birthday. They live in the
// library so they are archived with the memories:
//
//	library/people.json        profiles, by name
//	library/people/maya.jpg    photos
//
// A profile can be linked to a family account, so that person's comments
// and likes show their photo, and they can edit their own profile.
package people

import (
	"encoding/json"
	"errors"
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

type Person struct {
	Name        string    `json:"name"` // as tagged in videos
	Bio         string    `json:"bio,omitempty"`
	Birthday    string    `json:"birthday,omitempty"`    // YYYY-MM-DD
	Photo       string    `json:"photo,omitempty"`       // file in library/, e.g. people/maya.jpg
	AccountID   string    `json:"accountId,omitempty"`   // linked family account…
	AccountName string    `json:"accountName,omitempty"` // …and its name, readable without the app
	Updated     time.Time `json:"updated"`
}

// EditableBy: admins edit anyone; people edit their own linked profile.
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

// Get finds a profile by name (case-insensitive, like tags). A person
// without a profile yet comes back empty but named.
func (st *Store) Get(name string) Person {
	st.mu.Lock()
	defer st.mu.Unlock()
	if i := st.index(name); i >= 0 {
		return st.list[i]
	}
	return Person{Name: name}
}

// PhotoFile is the absolute path of a person's photo, or "".
func (st *Store) PhotoFile(p Person) string {
	if p.Photo == "" {
		return ""
	}
	return filepath.Join(st.root, p.Photo)
}

// Profile is what people can change about themselves.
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

// SetPhoto stores an uploaded picture as a square JPEG.
func (st *Store) SetPhoto(name string, r io.Reader, u *auth.User) (Person, error) {
	return st.update(name, u, func(p *Person) error {
		dir := filepath.Join(st.root, "people")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		rel := filepath.Join("people", library.Slug(p.Name)+".jpg")
		if err := library.SaveImage(r, filepath.Join(st.root, rel), library.Square); err != nil {
			return err
		}
		p.Photo = filepath.ToSlash(rel)
		return nil
	})
}

// Link connects a person to a family account (admins only). An account
// belongs to at most one person; accountID "" unlinks.
func (st *Store) Link(name, accountID, accountName string, u *auth.User) (Person, error) {
	if !u.IsAdmin() {
		return Person{}, usererr.Forbidden("Only admins can link accounts.")
	}
	st.mu.Lock()
	for i := range st.list {
		if accountID != "" && st.list[i].AccountID == accountID {
			st.list[i].AccountID, st.list[i].AccountName = "", ""
		}
	}
	st.mu.Unlock()
	return st.update(name, u, func(p *Person) error {
		p.AccountID, p.AccountName = accountID, accountName
		return nil
	})
}

// update applies fn to a profile (created on first edit) if v may edit it.
func (st *Store) update(name string, u *auth.User, fn func(*Person) error) (Person, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return Person{}, usererr.NotFound("Person not found.")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(name)
	p := Person{Name: name}
	if i >= 0 {
		p = st.list[i]
	}
	if !p.EditableBy(u) {
		return Person{}, usererr.Forbidden("You can only edit your own profile.")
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
