package auth

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mitube/internal/randid"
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
	CreatedByID   string     `json:"createdById,omitempty"`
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
	SharedByID    string     `json:"-"`
	Revoked       bool       `json:"revoked"`
	Active        bool       `json:"active"`
	Views         int        `json:"views"`
	LastUsed      *time.Time `json:"lastUsed,omitempty"`
}

func (g *GuestLink) info() GuestLinkInfo {
	return GuestLinkInfo{ID: g.ID, VideoID: g.VideoID, PlaylistID: g.PlaylistID, Label: g.Label, HasPin: g.PinHash != "",
		AllowDownload: g.AllowDownload, Created: g.Created, Expires: g.Expires, CreatedBy: g.CreatedBy, SharedByID: g.CreatedByID,
		Revoked: g.Revoked, Active: g.Active(time.Now()), Views: g.Views, LastUsed: g.LastUsed}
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
	switch {
	case n.TTL < time.Hour:
		return "", GuestLinkInfo{}, usererr.Error("A link must last at least an hour.")
	case n.TTL > MaxGuestTTL:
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
	g := &GuestLink{ID: randid.New("g_"), TokenHash: hashToken(tok), VideoID: n.VideoID, PlaylistID: n.PlaylistID, Label: label,
		PinHash: pinHash, AllowDownload: n.AllowDownload, Created: now, Expires: now.Add(n.TTL), CreatedBy: by.Name, CreatedByID: by.ID}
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

// Revoking also cuts off guests who are already watching.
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

type GuestSession struct {
	Link    GuestLinkInfo
	Token   string // cookie value
	Expires time.Time
	New     bool // false when the guest's existing session was reused
}

// A guest with an existing session can reload without retyping the PIN.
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
// the link for a while. The slow hash runs without holding the lock, so
// each try is counted before it, or guesses sent all at once would get in
// while the first ones are being checked.
func (st *Store) checkPin(g *GuestLink, pin string) error {
	st.mu.Lock()
	hash, now := g.PinHash, time.Now()
	switch {
	case hash == "":
		st.mu.Unlock()
		return nil
	case now.Before(g.lockedUntil):
		st.mu.Unlock()
		return ErrPinLocked
	case pin == "":
		st.mu.Unlock()
		return ErrPinRequired
	}
	g.fails++
	lastTry := g.fails >= pinMaxFails
	if lastTry {
		g.fails, g.lockedUntil = 0, now.Add(pinLockout)
	}
	st.mu.Unlock()

	ok := checkSecret(hash, pin)

	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case ok:
		g.fails, g.lockedUntil = 0, time.Time{}
		return nil
	case lastTry:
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

// A playlist grant covers whatever the playlist holds at each request.
type Grant struct {
	VideoID, PlaylistID string
	AllowDownload       bool
	SharedByID          string // who made the link
}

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
			return Grant{g.VideoID, g.PlaylistID, g.AllowDownload, g.CreatedByID}, true
		}
	}
	return Grant{}, false
}
