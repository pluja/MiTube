// Package server exposes the library as a small JSON API, streams media
// with HTTP range support, and serves the embedded Svelte app.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/progress"
	"mitube/internal/social"
)

const (
	sessionCookie = "mitube_session"
	guestCookie   = "mitube_guest"
)

type Options struct {
	// TrustProxy: honour X-Forwarded-For / X-Forwarded-Proto. Only enable
	// behind a reverse proxy, otherwise clients can spoof their IP.
	TrustProxy bool
}

type Server struct {
	lib      *library.Library
	auth     *auth.Store
	social   *social.Store
	progress *progress.Store
	web      fs.FS
	mux      *http.ServeMux
	opt      Options

	loginLimit *auth.Limiter // wrong passwords
	tokenLimit *auth.Limiter // wrong invite/guest tokens and PINs

	viewsMu sync.Mutex
	views   map[string]time.Time // recent viewer+video, to count a view once
}

func New(lib *library.Library, st *auth.Store, prog *progress.Store, web fs.FS, opt Options) *Server {
	s := &Server{
		lib: lib, auth: st, social: social.NewStore(), progress: prog, web: web,
		mux: http.NewServeMux(), opt: opt,
		loginLimit: auth.NewLimiter(10, 15*time.Minute),
		tokenLimit: auth.NewLimiter(20, 15*time.Minute),
		views:      map[string]time.Time{},
	}
	m := s.mux

	// Accounts
	m.HandleFunc("GET /api/auth/me", s.me)
	m.HandleFunc("POST /api/auth/login", s.login)
	m.HandleFunc("POST /api/auth/logout", s.logout)
	m.HandleFunc("POST /api/auth/setup", s.setup)
	m.HandleFunc("GET /api/auth/invite/{token}", s.checkInvite)
	m.HandleFunc("POST /api/auth/join", s.join)

	// Guests
	m.HandleFunc("POST /api/guest/open", s.guestOpen)

	// Library (family)
	m.HandleFunc("GET /api/videos", s.user(s.listVideos))
	m.HandleFunc("GET /api/videos/{id}", s.user(s.getVideo))
	m.HandleFunc("GET /api/facets", s.user(s.facets))
	m.HandleFunc("GET /api/continue", s.user(s.continueWatching))
	m.HandleFunc("GET /api/progress", s.user(s.getProgress))
	m.HandleFunc("PUT /api/progress/{id}", s.user(s.putProgress))

	// Social (family)
	m.HandleFunc("GET /api/videos/{id}/comments", s.user(s.listComments))
	m.HandleFunc("POST /api/videos/{id}/comments", s.user(s.addComment))
	m.HandleFunc("PATCH /api/videos/{id}/comments/{cid}", s.user(s.editComment))
	m.HandleFunc("DELETE /api/videos/{id}/comments/{cid}", s.user(s.deleteComment))
	m.HandleFunc("PUT /api/videos/{id}/like", s.user(s.setLike))
	m.HandleFunc("POST /api/videos/{id}/view", s.user(s.addView))

	// Admin
	m.HandleFunc("POST /api/rescan", s.admin(s.rescan))
	m.HandleFunc("GET /api/admin/users", s.admin(s.listUsers))
	m.HandleFunc("DELETE /api/admin/users/{id}", s.admin(s.removeUser))
	m.HandleFunc("GET /api/admin/invites", s.admin(s.listInvites))
	m.HandleFunc("POST /api/admin/invites", s.admin(s.createInvite))
	m.HandleFunc("DELETE /api/admin/invites/{id}", s.admin(s.revokeInvite))
	m.HandleFunc("GET /api/admin/guest-links", s.admin(s.listGuestLinks))
	m.HandleFunc("POST /api/admin/guest-links", s.admin(s.createGuestLink))
	m.HandleFunc("DELETE /api/admin/guest-links/{id}", s.admin(s.revokeGuestLink))

	// Authoring (admin)
	m.HandleFunc("POST /api/admin/uploads", s.admin(s.startUpload))
	m.HandleFunc("GET /api/admin/uploads/{id}", s.admin(s.uploadStatus))
	m.HandleFunc("PUT /api/admin/uploads/{id}", s.admin(s.uploadChunk))
	m.HandleFunc("DELETE /api/admin/uploads/{id}", s.admin(s.cancelUpload))
	m.HandleFunc("POST /api/admin/uploads/{id}/finish", s.admin(s.finishUpload))
	m.HandleFunc("PATCH /api/admin/videos/{id}", s.admin(s.editVideo))
	m.HandleFunc("DELETE /api/admin/videos/{id}", s.admin(s.trashVideo))
	m.HandleFunc("POST /api/admin/videos/{id}/thumbnail", s.admin(s.thumbFromFrame))
	m.HandleFunc("PUT /api/admin/videos/{id}/thumbnail", s.admin(s.thumbFromImage))
	m.HandleFunc("POST /api/admin/videos/{id}/web-copy", s.admin(s.retryWebCopy))

	// Media: family, or a guest whose link covers this video
	m.HandleFunc("GET /media/{id}/video", s.videoFile)
	m.HandleFunc("GET /media/{id}/original", s.originalFile)
	m.HandleFunc("GET /media/{id}/thumb", s.thumbFile)

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "Not found.") })
	m.HandleFunc("/", s.app)
	return s
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self'; manifest-src 'self'; " +
	"worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("Referrer-Policy", "no-referrer") // never leak guest/invite tokens
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

	// CSRF: state-changing requests must come from our own pages.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			writeErr(w, http.StatusForbidden, "Cross-site request blocked.")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err != nil || u.Host != r.Host {
				writeErr(w, http.StatusForbidden, "Cross-site request blocked.")
				return
			}
		}
	}
	s.mux.ServeHTTP(w, r)
}

// ---- identity -----------------------------------------------------------------

func (s *Server) currentUser(r *http.Request) *auth.User {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	return s.auth.UserForSession(c.Value)
}

type userHandler func(http.ResponseWriter, *http.Request, *auth.User)

func (s *Server) user(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.currentUser(r)
		if u == nil {
			writeErr(w, http.StatusUnauthorized, "Please sign in.")
			return
		}
		h(w, r, u)
	}
}

func (s *Server) admin(h userHandler) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, u *auth.User) {
		if !u.IsAdmin() {
			writeErr(w, http.StatusForbidden, "Only admins can do that.")
			return
		}
		h(w, r, u)
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.opt.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) isHTTPS(r *http.Request) bool {
	return r.TLS != nil || s.opt.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https"
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, name, value string, expires time.Time, same http.SameSite) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", Expires: expires,
		HttpOnly: true, Secure: s.isHTTPS(r), SameSite: same,
	})
}

// ---- library --------------------------------------------------------------------

// card is a video plus its social counters, for lists.
type card struct {
	library.Video
	Views int `json:"views"`
}

func (s *Server) cards(vs []library.Video) []card {
	out := make([]card, len(vs))
	for i, v := range vs {
		out[i] = card{v, s.social.Get(v.Dir()).Views}
	}
	return out
}

func (s *Server) listVideos(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	items, total := s.lib.List(library.Query{
		Q: q.Get("q"), Tag: q.Get("tag"), Person: q.Get("person"), Year: q.Get("year"),
		Offset: offset, Limit: limit,
	})
	writeJSON(w, map[string]any{"items": s.cards(items), "total": total})
}

type socialSummary struct {
	Views    int      `json:"views"`
	Likes    []string `json:"likes"` // names
	Liked    bool     `json:"liked"`
	Comments int      `json:"comments"`
}

func summarize(d social.Data, u *auth.User) socialSummary {
	sum := socialSummary{Views: d.Views, Likes: []string{}, Comments: len(d.Comments)}
	for _, l := range d.Likes {
		sum.Likes = append(sum.Likes, l.Name)
		sum.Liked = sum.Liked || l.UserID == u.ID
	}
	return sum
}

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request, u *auth.User) {
	v, ok := s.lib.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "Video not found.")
		return
	}
	writeJSON(w, map[string]any{
		"video":   v,
		"social":  summarize(s.social.Get(v.Dir()), u),
		"related": s.cards(s.lib.Related(v, 20)),
	})
}

func (s *Server) facets(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	writeJSON(w, s.lib.Facets())
}

func (s *Server) rescan(w http.ResponseWriter, r *http.Request, _ *auth.User) {
	if err := s.lib.Scan(); err != nil {
		writeErr(w, http.StatusInternalServerError, "Rescan failed.")
		log.Printf("rescan: %v", err)
		return
	}
	s.social.Forget()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getProgress(w http.ResponseWriter, r *http.Request, u *auth.User) {
	writeJSON(w, s.progress.All(u.ID))
}

func (s *Server) putProgress(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var body struct{ T, D float64 }
	if !readJSON(w, r, &body) {
		return
	}
	if _, ok := s.lib.Get(r.PathValue("id")); !ok {
		writeErr(w, http.StatusNotFound, "Video not found.")
		return
	}
	if err := s.progress.Set(u.ID, r.PathValue("id"), body.T, body.D); err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save progress.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) continueWatching(w http.ResponseWriter, r *http.Request, u *auth.User) {
	var items []library.Video
	for _, id := range s.progress.Recent(u.ID, 12) {
		if v, ok := s.lib.Get(id); ok {
			items = append(items, v)
		}
	}
	writeJSON(w, map[string]any{"items": s.cards(items)})
}

// ---- media ------------------------------------------------------------------------

// mediaAccess: family members see everything; guests only their video,
// and only download it if the link allows that.
func (s *Server) mediaAccess(r *http.Request, download bool) (library.Video, bool) {
	v, ok := s.lib.Get(r.PathValue("id"))
	if !ok {
		return v, false
	}
	if s.currentUser(r) != nil {
		return v, true
	}
	if c, err := r.Cookie(guestCookie); err == nil {
		if id, dl := s.auth.GuestVideo(c.Value); id == v.ID && (dl || !download) {
			return v, true
		}
	}
	return v, false
}

// videoFile streams the original file; http.ServeContent handles Range
// requests, so seeking works and only what is watched gets transferred.
// Streams the web copy when there is one (e.g. for iPhone HEVC), else the original.
func (s *Server) videoFile(w http.ResponseWriter, r *http.Request) {
	v, ok := s.mediaAccess(r, false)
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, v.PlayFile(), "private, max-age=3600")
}

// originalFile is the untouched original, as a download named after the title.
func (s *Server) originalFile(w http.ResponseWriter, r *http.Request) {
	v, ok := s.mediaAccess(r, true)
	if !ok {
		http.NotFound(w, r)
		return
	}
	name := v.ID + filepath.Ext(v.Video)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	serveFile(w, r, v.VideoFile(), "private, max-age=3600")
}

func (s *Server) thumbFile(w http.ResponseWriter, r *http.Request) {
	v, ok := s.mediaAccess(r, false)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// The URL carries ?v=<mtime>, so the browser can keep it.
	serveFile(w, r, v.ThumbFile(), "private, max-age=31536000, immutable")
}

func serveFile(w http.ResponseWriter, r *http.Request, name, cache string) {
	f, err := os.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "read error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

// app serves the built Svelte app. Unknown paths get index.html so the
// client-side router can handle them.
func (s *Server) app(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	if fi, err := fs.Stat(s.web, p); err != nil || fi.IsDir() {
		if path.Ext(p) != "" {
			http.NotFound(w, r)
			return
		}
		p = "index.html"
	}
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.web, p)
}

// ---- helpers ------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("server: encode: %v", err)
	}
}

func writeBody(w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("server: encode: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// writeAuthErr shows UserError messages; anything else is logged.
func writeAuthErr(w http.ResponseWriter, code int, err error) {
	var ue auth.UserError
	if errors.As(err, &ue) {
		writeErr(w, code, ue.Error())
		return
	}
	log.Printf("server: %v", err)
	writeErr(w, http.StatusInternalServerError, "Something went wrong.")
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid request.")
		return false
	}
	return true
}
