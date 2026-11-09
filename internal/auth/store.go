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
	"strings"
	"sync"
	"time"
	"unicode/utf8"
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

type User struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Role     Role      `json:"role"`
	PassHash string    `json:"passHash"`
	Created  time.Time `json:"created"`
}

func (u *User) IsAdmin() bool { return u != nil && u.Role == Admin }

type session struct {
	UserID  string    `json:"userId"`
	Expires time.Time `json:"expires"`
}

// Invite is a single-use link. With ResetUserID set it resets that
// person's password instead of creating a new account.
type Invite struct {
	ID          string    `json:"id"`
	TokenHash   string    `json:"tokenHash"`
	Role        Role      `json:"role"`
	ResetUserID string    `json:"resetUserId,omitempty"`
	Created     time.Time `json:"created"`
	Expires     time.Time `json:"expires"`
	CreatedBy   string    `json:"createdBy"`
	UsedBy      string    `json:"usedBy,omitempty"`
}

type GuestLink struct {
	ID            string     `json:"id"`
	TokenHash     string     `json:"tokenHash"`
	VideoID       string     `json:"videoId"`
	Label         string     `json:"label"`
	PinHash       string     `json:"pinHash,omitempty"`
	AllowDownload bool       `json:"allowDownload"`
	Created       time.Time  `json:"created"`
	Expires       time.Time  `json:"expires"`
	CreatedBy     string     `json:"createdBy"`
	Revoked       bool       `json:"revoked"`
	Views         int        `json:"views"`
	LastUsed      *time.Time `json:"lastUsed,omitempty"`

	fails       int
	lockedUntil time.Time
}

func (g *GuestLink) Active(now time.Time) bool { return !g.Revoked && now.Before(g.Expires) }

type guestSession struct {
	LinkID  string    `json:"linkId"`
	Expires time.Time `json:"expires"`
}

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

	b, err := json.MarshalIndent(&st.s, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

// ---- users & sessions -------------------------------------------------------

func (st *Store) userByID(id string) *User {
	for _, u := range st.s.Users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func (st *Store) userByName(name string) *User {
	for _, u := range st.s.Users {
		if strings.EqualFold(u.Name, name) {
			return u
		}
	}
	return nil
}

func validName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 {
		return "", UserError("Pick a name between 1 and 40 characters.")
	}
	return name, nil
}

func validPassword(p string) error {
	if utf8.RuneCountInString(p) < 8 {
		return UserError("Use a password of at least 8 characters.")
	}
	if len(p) > 256 {
		return UserError("That password is too long.")
	}
	return nil
}

func (st *Store) newSession(u *User) (string, error) {
	tok := newToken()
	st.s.Sessions[hashToken(tok)] = &session{UserID: u.ID, Expires: time.Now().Add(SessionTTL)}
	return tok, st.save()
}

// Login checks name and password and returns a new session token.
func (st *Store) Login(name, password string) (*User, string, error) {
	st.mu.Lock()
	u := st.userByName(strings.Join(strings.Fields(name), " "))
	var hash string
	if u != nil {
		hash = u.PassHash
	}
	st.mu.Unlock()
	// Always run the slow hash so timing does not reveal which names exist.
	if hash == "" {
		hash = dummyHash
	}
	if !checkSecret(hash, password) || u == nil {
		return nil, "", ErrLogin
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	tok, err := st.newSession(u)
	return u, tok, err
}

var dummyHash = hashSecret("not-a-real-password")

// UserForSession resolves a session cookie, sliding its expiry forward.
func (st *Store) UserForSession(tok string) *User {
	if tok == "" {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.s.Sessions[hashToken(tok)]
	if !ok || time.Now().After(s.Expires) {
		return nil
	}
	u := st.userByID(s.UserID)
	if u == nil {
		return nil
	}
	if time.Until(s.Expires) < SessionTTL-24*time.Hour {
		s.Expires = time.Now().Add(SessionTTL)
		st.save()
	}
	c := *u
	return &c
}

func (st *Store) Logout(tok string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.s.Sessions, hashToken(tok))
	st.save()
}

// Setup creates the first admin account using the one-time setup token.
func (st *Store) Setup(token, name, password string) (*User, string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.setupToken == "" || !constantEq(token, st.setupToken) {
		return nil, "", ErrInvalid
	}
	u, err := st.addUser(name, password, Admin)
	if err != nil {
		return nil, "", err
	}
	st.setupToken = ""
	tok, err := st.newSession(u)
	return u, tok, err
}

func (st *Store) addUser(name, password string, role Role) (*User, error) {
	name, err := validName(name)
	if err != nil {
		return nil, err
	}
	if err := validPassword(password); err != nil {
		return nil, err
	}
	if st.userByName(name) != nil {
		return nil, UserError("Someone already uses that name. Try adding an initial.")
	}
	u := &User{ID: newID("u_"), Name: name, Role: role, PassHash: hashSecret(password), Created: time.Now().UTC()}
	st.s.Users = append(st.s.Users, u)
	return u, nil
}

type UserInfo struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Role    Role      `json:"role"`
	Created time.Time `json:"created"`
}

func (st *Store) Users() []UserInfo {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]UserInfo, len(st.s.Users))
	for i, u := range st.s.Users {
		out[i] = UserInfo{u.ID, u.Name, u.Role, u.Created}
	}
	return out
}

// RemoveUser deletes an account and signs it out everywhere. Their
// comments stay in the archive under their name.
func (st *Store) RemoveUser(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	u := st.userByID(id)
	if u == nil {
		return UserError("No such person.")
	}
	if u.Role == Admin && st.adminCount() == 1 {
		return UserError("You can't remove the last admin.")
	}
	st.s.Users = slices.DeleteFunc(st.s.Users, func(x *User) bool { return x.ID == id })
	for k, s := range st.s.Sessions {
		if s.UserID == id {
			delete(st.s.Sessions, k)
		}
	}
	return st.save()
}

func (st *Store) adminCount() int {
	n := 0
	for _, u := range st.s.Users {
		if u.Role == Admin {
			n++
		}
	}
	return n
}

// ---- invites ------------------------------------------------------------------

type InviteInfo struct {
	ID        string    `json:"id"`
	Role      Role      `json:"role"`
	ResetFor  string    `json:"resetFor,omitempty"` // name of the person whose password is reset
	Created   time.Time `json:"created"`
	Expires   time.Time `json:"expires"`
	CreatedBy string    `json:"createdBy"`
	UsedBy    string    `json:"usedBy,omitempty"`
}

// CreateInvite returns the plain token; it is not retrievable later.
func (st *Store) CreateInvite(by *User, role Role, resetUserID string) (string, InviteInfo, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if role != Admin && role != Family {
		return "", InviteInfo{}, UserError("Unknown role.")
	}
	if resetUserID != "" && st.userByID(resetUserID) == nil {
		return "", InviteInfo{}, UserError("No such person.")
	}
	tok := newToken()
	now := time.Now().UTC()
	inv := &Invite{ID: newID("i_"), TokenHash: hashToken(tok), Role: role, ResetUserID: resetUserID,
		Created: now, Expires: now.Add(InviteTTL), CreatedBy: by.Name}
	st.s.Invites = append(st.s.Invites, inv)
	return tok, st.inviteInfo(inv), st.save()
}

func (st *Store) inviteInfo(i *Invite) InviteInfo {
	info := InviteInfo{ID: i.ID, Role: i.Role, Created: i.Created, Expires: i.Expires, CreatedBy: i.CreatedBy, UsedBy: i.UsedBy}
	if u := st.userByID(i.ResetUserID); u != nil {
		info.ResetFor = u.Name
	}
	return info
}

func (st *Store) Invites() []InviteInfo {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []InviteInfo{}
	for _, i := range st.s.Invites {
		out = append(out, st.inviteInfo(i))
	}
	return out
}

func (st *Store) RevokeInvite(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.s.Invites = slices.DeleteFunc(st.s.Invites, func(i *Invite) bool { return i.ID == id })
	return st.save()
}

func (st *Store) validInvite(tok string) *Invite {
	h := hashToken(tok)
	for _, i := range st.s.Invites {
		if subtleEq(i.TokenHash, h) && i.UsedBy == "" && time.Now().Before(i.Expires) {
			return i
		}
	}
	return st.recoveryInvite(tok)
}

// CheckInvite reports what an invite link is for, without using it.
func (st *Store) CheckInvite(tok string) (InviteInfo, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.validInvite(tok)
	if i == nil {
		return InviteInfo{}, ErrInvalid
	}
	return st.inviteInfo(i), nil
}

// Join redeems an invite: creates the account (or resets the password)
// and signs the person in.
func (st *Store) Join(tok, name, password string) (*User, string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.validInvite(tok)
	if i == nil {
		return nil, "", ErrInvalid
	}
	var u *User
	if i.ResetUserID != "" {
		if u = st.userByID(i.ResetUserID); u == nil {
			return nil, "", ErrInvalid
		}
		if err := validPassword(password); err != nil {
			return nil, "", err
		}
		u.PassHash = hashSecret(password)
		for k, s := range st.s.Sessions { // sign out old devices
			if s.UserID == u.ID {
				delete(st.s.Sessions, k)
			}
		}
	} else {
		var err error
		if u, err = st.addUser(name, password, i.Role); err != nil {
			return nil, "", err
		}
	}
	i.UsedBy = u.Name
	if i.ID == "recovery" {
		os.Remove(recoveryPath(filepath.Dir(st.path)))
	}
	tok, err := st.newSession(u)
	return u, tok, err
}

// ---- guest links ----------------------------------------------------------------

type GuestLinkInfo struct {
	ID            string     `json:"id"`
	VideoID       string     `json:"videoId"`
	Label         string     `json:"label"`
	HasPin        bool       `json:"hasPin"`
	AllowDownload bool       `json:"allowDownload"`
	Created       time.Time  `json:"created"`
	Expires       time.Time  `json:"expires"`
	CreatedBy     string     `json:"createdBy"`
	Revoked       bool       `json:"revoked"`
	Active        bool       `json:"active"`
	Views         int        `json:"views"`
	LastUsed      *time.Time `json:"lastUsed,omitempty"`
}

func (g *GuestLink) info() GuestLinkInfo {
	return GuestLinkInfo{g.ID, g.VideoID, g.Label, g.PinHash != "", g.AllowDownload, g.Created, g.Expires,
		g.CreatedBy, g.Revoked, g.Active(time.Now()), g.Views, g.LastUsed}
}

type NewGuestLink struct {
	VideoID       string
	Label         string
	Pin           string
	AllowDownload bool
	TTL           time.Duration
}

func (st *Store) CreateGuestLink(by *User, n NewGuestLink) (string, GuestLinkInfo, error) {
	label := strings.TrimSpace(n.Label)
	if utf8.RuneCountInString(label) > 80 {
		return "", GuestLinkInfo{}, UserError("Keep the label under 80 characters.")
	}
	if n.TTL < time.Hour || n.TTL > MaxGuestTTL {
		return "", GuestLinkInfo{}, UserError("Links must expire within a year.")
	}
	var pinHash string
	if n.Pin != "" {
		if len(n.Pin) < 4 || len(n.Pin) > 8 || strings.Trim(n.Pin, "0123456789") != "" {
			return "", GuestLinkInfo{}, UserError("The PIN must be 4 to 8 digits.")
		}
		pinHash = hashSecret(n.Pin)
	}
	tok := newToken()
	now := time.Now().UTC()
	g := &GuestLink{ID: newID("g_"), TokenHash: hashToken(tok), VideoID: n.VideoID, Label: label,
		PinHash: pinHash, AllowDownload: n.AllowDownload, Created: now, Expires: now.Add(n.TTL), CreatedBy: by.Name}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.s.GuestLinks = append(st.s.GuestLinks, g)
	return tok, g.info(), st.save()
}

func (st *Store) GuestLinks() []GuestLinkInfo {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []GuestLinkInfo{}
	for _, g := range slices.Backward(st.s.GuestLinks) {
		out = append(out, g.info())
	}
	return out
}

// RevokeGuestLink disables a link immediately, including for guests
// already watching.
func (st *Store) RevokeGuestLink(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, g := range st.s.GuestLinks {
		if g.ID == id {
			g.Revoked = true
			return st.save()
		}
	}
	return UserError("No such link.")
}

func (st *Store) guestByToken(tok string) *GuestLink {
	h := hashToken(tok)
	for _, g := range st.s.GuestLinks {
		if subtleEq(g.TokenHash, h) {
			return g
		}
	}
	return nil
}

// OpenGuestLink validates a guest link (and PIN) and starts a short guest
// session scoped to that one video. existingSession lets a guest who
// already entered the PIN reload the page without retyping it.
func (st *Store) OpenGuestLink(tok, pin, existingSession string) (GuestLinkInfo, string, error) {
	st.mu.Lock()
	g := st.guestByToken(tok)
	now := time.Now()
	if g == nil || !g.Active(now) {
		st.mu.Unlock()
		return GuestLinkInfo{}, "", ErrInvalid
	}
	if s, ok := st.s.GuestSessions[hashToken(existingSession)]; existingSession != "" && ok && s.LinkID == g.ID && now.Before(s.Expires) {
		info := g.info()
		st.mu.Unlock()
		return info, existingSession, nil
	}
	if g.PinHash != "" {
		if now.Before(g.lockedUntil) {
			st.mu.Unlock()
			return GuestLinkInfo{}, "", ErrPinLocked
		}
		if pin == "" {
			st.mu.Unlock()
			return GuestLinkInfo{}, "", ErrPinRequired
		}
		hash := g.PinHash
		st.mu.Unlock()
		ok := checkSecret(hash, pin) // slow; don't hold the lock
		st.mu.Lock()
		if !ok {
			g.fails++
			if g.fails >= pinMaxFails {
				g.fails, g.lockedUntil = 0, now.Add(pinLockout)
				st.mu.Unlock()
				return GuestLinkInfo{}, "", ErrPinLocked
			}
			st.mu.Unlock()
			return GuestLinkInfo{}, "", ErrPinWrong
		}
		g.fails = 0
	}
	defer st.mu.Unlock()
	if !g.Active(time.Now()) { // revoked while we were checking the PIN
		return GuestLinkInfo{}, "", ErrInvalid
	}
	sess := newToken()
	exp := now.Add(GuestSessionTTL)
	if g.Expires.Before(exp) {
		exp = g.Expires
	}
	st.s.GuestSessions[hashToken(sess)] = &guestSession{LinkID: g.ID, Expires: exp}
	g.Views++
	t := now.UTC()
	g.LastUsed = &t
	return g.info(), sess, st.save()
}

// GuestVideo returns the video a guest session may watch, or "" if the
// session (or its link) is no longer valid. Checked on every request.
func (st *Store) GuestVideo(sess string) (videoID string, allowDownload bool) {
	if sess == "" {
		return "", false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.s.GuestSessions[hashToken(sess)]
	now := time.Now()
	if !ok || now.After(s.Expires) {
		return "", false
	}
	for _, g := range st.s.GuestLinks {
		if g.ID == s.LinkID && g.Active(now) {
			return g.VideoID, g.AllowDownload
		}
	}
	return "", false
}

func constantEq(a, b string) bool { return subtleEq(a, b) }

// Path is the location of auth.json (for backups and tests).
func (st *Store) Path() string { return st.path }
