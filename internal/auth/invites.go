package auth

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"mitube/internal/usererr"
)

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
		return "", InviteInfo{}, usererr.Error("Unknown role.")
	}
	if resetUserID != "" && st.userByID(resetUserID) == nil {
		return "", InviteInfo{}, usererr.Error("No such person.")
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
		st.signOut(u.ID) // old devices must sign in again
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
