package auth

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mitube/internal/usererr"
)

type GuestLink struct {
	ID            string     `json:"id"`
	TokenHash     string     `json:"tokenHash"`
	VideoID       string     `json:"videoId,omitempty"`    // a link shares one video…
	PlaylistID    string     `json:"playlistId,omitempty"` // …or one playlist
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

type GuestLinkInfo struct {
	ID            string     `json:"id"`
	VideoID       string     `json:"videoId,omitempty"`    // a link shares one video…
	PlaylistID    string     `json:"playlistId,omitempty"` // …or one playlist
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
	return GuestLinkInfo{g.ID, g.VideoID, g.PlaylistID, g.Label, g.PinHash != "", g.AllowDownload, g.Created, g.Expires,
		g.CreatedBy, g.Revoked, g.Active(time.Now()), g.Views, g.LastUsed}
}

type NewGuestLink struct {
	VideoID       string // set exactly one of VideoID and PlaylistID
	PlaylistID    string
	Label         string
	Pin           string
	AllowDownload bool
	TTL           time.Duration
}

func (st *Store) CreateGuestLink(by *User, n NewGuestLink) (string, GuestLinkInfo, error) {
	if (n.VideoID == "") == (n.PlaylistID == "") {
		return "", GuestLinkInfo{}, usererr.Error("Share either a video or a playlist.")
	}
	label := strings.TrimSpace(n.Label)
	if utf8.RuneCountInString(label) > 80 {
		return "", GuestLinkInfo{}, usererr.Error("Keep the label under 80 characters.")
	}
	if n.TTL < time.Hour || n.TTL > MaxGuestTTL {
		return "", GuestLinkInfo{}, usererr.Error("Links must expire within a year.")
	}
	var pinHash string
	if n.Pin != "" {
		if len(n.Pin) < 4 || len(n.Pin) > 8 || strings.Trim(n.Pin, "0123456789") != "" {
			return "", GuestLinkInfo{}, usererr.Error("The PIN must be 4 to 8 digits.")
		}
		pinHash = hashSecret(n.Pin)
	}
	tok := newToken()
	now := time.Now().UTC()
	g := &GuestLink{ID: newID("g_"), TokenHash: hashToken(tok), VideoID: n.VideoID, PlaylistID: n.PlaylistID, Label: label,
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
	return usererr.Error("No such link.")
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

// GuestSession is what a guest gets after opening a link.
type GuestSession struct {
	Link    GuestLinkInfo
	Token   string // cookie value
	Expires time.Time
	New     bool // false when the guest's existing session was reused
}

// OpenGuestLink validates a guest link (and PIN) and starts a short guest
// session scoped to that one video. A guest who already entered the PIN
// (existing session) can reload the page without retyping it.
func (st *Store) OpenGuestLink(tok, pin, existing string) (GuestSession, error) {
	g, reused, err := st.findGuestLink(tok, existing)
	switch {
	case err != nil:
		return GuestSession{}, err
	case reused != nil:
		return *reused, nil
	}
	if err := st.checkPin(g, pin); err != nil {
		return GuestSession{}, err
	}
	return st.startGuestSession(g)
}

// findGuestLink returns the active link for tok, plus the guest's existing
// session if it is still valid for that link.
func (st *Store) findGuestLink(tok, existing string) (*GuestLink, *GuestSession, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	g := st.guestByToken(tok)
	if g == nil || !g.Active(now) {
		return nil, nil, ErrInvalid
	}
	if s, ok := st.s.GuestSessions[hashToken(existing)]; existing != "" && ok && s.LinkID == g.ID && now.Before(s.Expires) {
		return g, &GuestSession{Link: g.info(), Token: existing, Expires: s.Expires}, nil
	}
	return g, nil, nil
}

// checkPin verifies the PIN, if the link has one. Too many wrong tries lock
// the link for a while. The slow hash runs without holding the lock.
func (st *Store) checkPin(g *GuestLink, pin string) error {
	st.mu.Lock()
	hash, locked := g.PinHash, time.Now().Before(g.lockedUntil)
	st.mu.Unlock()
	switch {
	case hash == "":
		return nil
	case locked:
		return ErrPinLocked
	case pin == "":
		return ErrPinRequired
	}
	ok := checkSecret(hash, pin)

	st.mu.Lock()
	defer st.mu.Unlock()
	if ok {
		g.fails = 0
		return nil
	}
	if g.fails++; g.fails >= pinMaxFails {
		g.fails, g.lockedUntil = 0, time.Now().Add(pinLockout)
		return ErrPinLocked
	}
	return ErrPinWrong
}

func (st *Store) startGuestSession(g *GuestLink) (GuestSession, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	if !g.Active(now) { // switched off while the PIN was being checked
		return GuestSession{}, ErrInvalid
	}
	s := GuestSession{Token: newToken(), Expires: now.Add(GuestSessionTTL), New: true}
	if g.Expires.Before(s.Expires) {
		s.Expires = g.Expires
	}
	st.s.GuestSessions[hashToken(s.Token)] = &guestSession{LinkID: g.ID, Expires: s.Expires}
	g.Views++
	used := now.UTC()
	g.LastUsed = &used
	s.Link = g.info()
	return s, st.save()
}

// Grant is what a guest session may access: one video, or one playlist's
// videos (whatever the playlist holds at the moment of each request).
type Grant struct {
	VideoID, PlaylistID string
	AllowDownload       bool
}

// GuestGrant returns what a guest session may access, or false if the
// session (or its link) is no longer valid. Checked on every request.
func (st *Store) GuestGrant(sess string) (Grant, bool) {
	if sess == "" {
		return Grant{}, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.s.GuestSessions[hashToken(sess)]
	now := time.Now()
	if !ok || now.After(s.Expires) {
		return Grant{}, false
	}
	for _, g := range st.s.GuestLinks {
		if g.ID == s.LinkID && g.Active(now) {
			return Grant{g.VideoID, g.PlaylistID, g.AllowDownload}, true
		}
	}
	return Grant{}, false
}

func constantEq(a, b string) bool { return subtleEq(a, b) }
