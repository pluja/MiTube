package auth

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mitube/internal/randid"
	"mitube/internal/usererr"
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
		return "", usererr.Error("Pick a name between 1 and 40 characters.")
	}
	return name, nil
}

func validPassword(p string) error {
	if utf8.RuneCountInString(p) < 8 {
		return usererr.Error("Use a password of at least 8 characters.")
	}
	if len(p) > 256 {
		return usererr.Error("That password is too long.")
	}
	return nil
}

func (st *Store) newSession(u *User) (string, error) {
	tok := newToken()
	st.s.Sessions[hashToken(tok)] = &session{UserID: u.ID, Expires: time.Now().Add(SessionTTL)}
	return tok, st.save()
}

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

// Each use slides the session's expiry forward.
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

func (st *Store) signOut(userID string) {
	for k, s := range st.s.Sessions {
		if s.UserID == userID {
			delete(st.s.Sessions, k)
		}
	}
}

func (st *Store) Logout(tok string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.s.Sessions, hashToken(tok))
	st.save()
}

// passwordHash checks the password and hashes it. The hashing is slow, so
// it runs before the store is locked: sign-ups mustn't stall everyone else.
func passwordHash(password string) (string, error) {
	if err := validPassword(password); err != nil {
		return "", err
	}
	return hashSecret(password), nil
}

func (st *Store) Setup(token, name, password string) (*User, string, error) {
	valid := func() bool {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.setupToken != "" && subtleEq(token, st.setupToken)
	}
	if !valid() {
		return nil, "", ErrInvalid
	}
	hash, err := passwordHash(password)
	if err != nil {
		return nil, "", err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.setupToken == "" || !subtleEq(token, st.setupToken) { // someone else finished first
		return nil, "", ErrInvalid
	}
	u, err := st.addUser(name, hash, Admin)
	if err != nil {
		return nil, "", err
	}
	st.setupToken = ""
	tok, err := st.newSession(u)
	return u, tok, err
}

// addUser: caller holds st.mu, and has hashed the password.
func (st *Store) addUser(name, passHash string, role Role) (*User, error) {
	name, err := validName(name)
	if err != nil {
		return nil, err
	}
	if st.userByName(name) != nil {
		return nil, usererr.Error("Someone already uses that name. Try adding an initial.")
	}
	u := &User{ID: randid.New("u_"), Name: name, Role: role, PassHash: passHash, Created: time.Now().UTC()}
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

// Their comments stay in the archive under their name.
func (st *Store) RemoveUser(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	u := st.userByID(id)
	if u == nil {
		return usererr.Error("No such person.")
	}
	if u.Role == Admin && st.adminCount() == 1 {
		return usererr.Error("You can't remove the last admin.")
	}
	st.s.Users = slices.DeleteFunc(st.s.Users, func(x *User) bool { return x.ID == id })
	st.signOut(id)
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
