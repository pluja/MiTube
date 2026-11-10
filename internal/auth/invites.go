package auth

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"mitube/internal/randid"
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

// The plain token is returned once and cannot be retrieved later.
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
	inv := &Invite{ID: randid.New("i_"), TokenHash: hashToken(tok), Role: role, ResetUserID: resetUserID,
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
	n := len(st.s.Invites)
	st.s.Invites = slices.DeleteFunc(st.s.Invites, func(i *Invite) bool { return i.ID == id })
	if len(st.s.Invites) == n {
		return usererr.Error("No such invite.")
	}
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

// CheckInvite does not use up the invite.
func (st *Store) CheckInvite(tok string) (InviteInfo, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.validInvite(tok)
	if i == nil {
		return InviteInfo{}, ErrInvalid
	}
	return st.inviteInfo(i), nil
}

func (st *Store) Join(tok, name, password string) (*User, string, error) {
	if _, err := st.CheckInvite(tok); err != nil {
		return nil, "", err
	}
	hash, err := passwordHash(password)
	if err != nil {
		return nil, "", err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.validInvite(tok)
	if i == nil { // used up meanwhile
		return nil, "", ErrInvalid
	}
	var u *User
	if i.ResetUserID != "" {
		if u = st.userByID(i.ResetUserID); u == nil {
			return nil, "", ErrInvalid
		}
		u.PassHash = hash
		st.signOut(u.ID) // old devices must sign in again
	} else if u, err = st.addUser(name, hash, i.Role); err != nil {
		return nil, "", err
	}
	i.UsedBy = u.Name
	if i.ID == "recovery" {
		os.Remove(recoveryPath(filepath.Dir(st.path)))
	}
	tok, err = st.newSession(u)
	return u, tok, err
}
