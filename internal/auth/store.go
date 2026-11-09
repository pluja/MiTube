// Package auth holds family accounts, sessions, invites and guest links.
// Everything is kept in one small JSON file (data/auth.json, mode 0600).
// Secrets (passwords, PINs, tokens) are only ever stored hashed.
package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"mitube/internal/atomicfile"
)

type Role string

const (
	Admin  Role = "admin"
	Family Role = "family"
)

const (
	SessionTTL      = 90 * 24 * time.Hour
	InviteTTL       = 7 * 24 * time.Hour
	GuestSessionTTL = 24 * time.Hour
	MaxGuestTTL     = 366 * 24 * time.Hour
	pinMaxFails     = 5
	pinLockout      = 15 * time.Minute
)

// UserError carries a message that is safe to show to the person.
type UserError string

func (e UserError) Error() string { return string(e) }

var (
	ErrInvalid     = UserError("This link is no longer valid.")
	ErrLogin       = UserError("Wrong name or password.")
	ErrPinRequired = UserError("PIN required.")
	ErrPinWrong    = UserError("Wrong PIN.")
	ErrPinLocked   = UserError("Too many wrong PINs. Try again in 15 minutes.")
)

type state struct {
	Users         []*User                  `json:"users"`
	Sessions      map[string]*session      `json:"sessions"` // key: token hash
	Invites       []*Invite                `json:"invites"`
	GuestLinks    []*GuestLink             `json:"guestLinks"`
	GuestSessions map[string]*guestSession `json:"guestSessions"`
}

type Store struct {
	path       string
	mu         sync.Mutex
	s          state
	setupToken string
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	st := &Store{path: filepath.Join(dataDir, "auth.json")}
	b, err := os.ReadFile(st.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &st.s); err != nil {
			return nil, err
		}
	}
	if st.s.Sessions == nil {
		st.s.Sessions = map[string]*session{}
	}
	if st.s.GuestSessions == nil {
		st.s.GuestSessions = map[string]*guestSession{}
	}
	if len(st.s.Users) == 0 {
		st.setupToken = newToken()
	}
	return st, nil
}

// SetupToken is non-empty until the first (admin) account exists.
func (st *Store) SetupToken() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.setupToken
}

func (st *Store) save() error {
	now := time.Now()
	for k, s := range st.s.Sessions {
		if now.After(s.Expires) {
			delete(st.s.Sessions, k)
		}
	}
	for k, s := range st.s.GuestSessions {
		if now.After(s.Expires) {
			delete(st.s.GuestSessions, k)
		}
	}
	// Forget used or expired invites after a month, expired guest links after a year.
	st.s.Invites = slices.DeleteFunc(st.s.Invites, func(i *Invite) bool { return now.Sub(i.Expires) > 30*24*time.Hour })
	st.s.GuestLinks = slices.DeleteFunc(st.s.GuestLinks, func(g *GuestLink) bool { return now.Sub(g.Expires) > 365*24*time.Hour })

	return atomicfile.WriteJSON(st.path, &st.s, 0o600)
}

// Path is the location of auth.json (for backups and tests).
func (st *Store) Path() string { return st.path }
