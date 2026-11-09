package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mitube/internal/atomicfile"
)

// Console recovery for when nobody can sign in (e.g. the only admin forgot
// their password): `mitube reset-password NAME` writes a one-hour reset
// token (hashed) to data/recovery.json. The running server accepts it like
// a reset invite, then deletes the file. Needs shell access to the server,
// which is exactly the right person.

const recoveryTTL = time.Hour

type recovery struct {
	UserID    string    `json:"userId"`
	TokenHash string    `json:"tokenHash"`
	Expires   time.Time `json:"expires"`
}

func recoveryPath(dataDir string) string { return filepath.Join(dataDir, "recovery.json") }

// CreateRecovery returns a reset token for the named person.
func CreateRecovery(dataDir, name string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dataDir, "auth.json"))
	if err != nil {
		return "", errors.New("no accounts yet: start the server and use the setup link")
	}
	var s state
	if err := json.Unmarshal(b, &s); err != nil {
		return "", err
	}
	for _, u := range s.Users {
		if strings.EqualFold(u.Name, strings.TrimSpace(name)) {
			tok := newToken()
			r := recovery{u.ID, hashToken(tok), time.Now().Add(recoveryTTL)}
			return tok, atomicfile.WriteJSON(recoveryPath(dataDir), r, 0o600)
		}
	}
	names := []string{}
	for _, u := range s.Users {
		names = append(names, u.Name)
	}
	return "", errors.New("no one called " + name + " (accounts: " + strings.Join(names, ", ") + ")")
}

// recoveryInvite checks the console recovery token. Caller holds st.mu.
func (st *Store) recoveryInvite(tok string) *Invite {
	b, err := os.ReadFile(recoveryPath(filepath.Dir(st.path)))
	if err != nil {
		return nil
	}
	var r recovery
	if json.Unmarshal(b, &r) != nil || time.Now().After(r.Expires) || !subtleEq(r.TokenHash, hashToken(tok)) {
		return nil
	}
	u := st.userByID(r.UserID)
	if u == nil {
		return nil
	}
	return &Invite{ID: "recovery", TokenHash: r.TokenHash, Role: u.Role, ResetUserID: u.ID,
		Created: r.Expires.Add(-recoveryTTL), Expires: r.Expires, CreatedBy: "the server console"}
}
