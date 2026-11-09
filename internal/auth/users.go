package auth

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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

// signOut ends all of a person's sessions (after a reset or removal).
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

// Setup creates the first admin account using the one-time setup token.
func (st *Store) Setup(token, name, password string) (*User, string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.setupToken == "" || !subtleEq(token, st.setupToken) {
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
		return nil, usererr.Error("Someone already uses that name. Try adding an initial.")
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
