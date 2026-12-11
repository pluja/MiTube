// Package server exposes the library as a small JSON API, streams media
// with HTTP range support, and serves the embedded Svelte app.
package server

import (
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"mitube/internal/ai"
	"mitube/internal/auth"
	"mitube/internal/faces"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/picsearch"
	"mitube/internal/playlists"
	"mitube/internal/progress"
	"mitube/internal/social"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
	"mitube/internal/tasks"
)

const (
	sessionCookie = "mitube_session"
	guestCookie   = "mitube_guest"
)

type Options struct {
	// Honours X-Forwarded-For/-Proto: only enable behind a reverse proxy,
	// or clients can spoof their IP.
	TrustProxy bool
}

type Deps struct {
	Library   *library.Library
	Auth      *auth.Store
	Social    *social.Store
	Progress  *progress.Store
	Playlists *playlists.Store
	People    *people.Store
	Suggest   *suggest.Service   // its suggestions are reviewed even without its AI
	Subtitles *subtitles.Service // optional AI: each works only if configured
	Faces     *faces.Service
	Pictures  *picsearch.Service
	Tasks     *tasks.Manager // opened, not started
	Web       fs.FS          // the built frontend
}

type Server struct {
	lib       *library.Library
	auth      *auth.Store
	social    *social.Store
	progress  *progress.Store
	playlists *playlists.Store
	people    *people.Store
	subtitles *subtitles.Service
	suggest   *suggest.Service
	faces     *faces.Service
	pictures  *picsearch.Service
	tasks     *tasks.Manager
	live      *hub
	web       fs.FS
	mux       *http.ServeMux
	opt       Options

	loginLimit *auth.Limiter // wrong passwords
	tokenLimit *auth.Limiter // wrong invite/guest tokens and PINs

	viewsMu sync.Mutex
	views   map[string]time.Time // recent viewer+video, to count a view once
}

func New(d Deps, opt Options) *Server {
	s := &Server{
		lib: d.Library, auth: d.Auth, social: d.Social, progress: d.Progress, playlists: d.Playlists, people: d.People,
		subtitles: d.Subtitles, suggest: d.Suggest, faces: d.Faces, pictures: d.Pictures, tasks: d.Tasks, live: newHub(),
		web: d.Web, mux: http.NewServeMux(), opt: opt,
		loginLimit: auth.NewLimiter(10, 15*time.Minute),
		tokenLimit: auth.NewLimiter(20, 15*time.Minute),
		views:      map[string]time.Time{},
	}
	if s.social == nil {
		s.social = social.NewStore()
	}
	if s.subtitles == nil {
		s.subtitles = subtitles.New(d.Library, ai.Endpoint{}, nil)
	}
	if s.faces == nil {
		s.faces = faces.New(d.Library, ai.Endpoint{}, nil)
	}
	if s.pictures == nil {
		s.pictures = picsearch.Off(d.Library)
	}
	s.lib.Watch(s.live)
	s.lib.Jobs().Watch(s.live.jobChanged)
	s.suggest.WatchReviews(s.live.inboxChanged)
	s.tasks.Start(tasks.Services{Library: s.lib, Subtitles: s.subtitles, Suggest: s.suggest, Faces: s.faces,
		Pictures: s.pictures, Rescan: s.Scan, OnChange: s.live.tasksChanged})
	m := s.mux

	m.HandleFunc("GET /api/auth/me", s.me)
	m.HandleFunc("POST /api/auth/login", s.login)
	m.HandleFunc("POST /api/auth/logout", s.logout)
	m.HandleFunc("POST /api/auth/setup", s.setup)
	m.HandleFunc("GET /api/auth/invite/{token}", s.checkInvite)
	m.HandleFunc("POST /api/auth/join", s.join)

	m.HandleFunc("POST /api/guest/open", s.guestOpen)

	m.HandleFunc("GET /api/videos", s.user(s.listVideos))
	m.HandleFunc("GET /api/videos/{id}", s.user(s.getVideo))
	m.HandleFunc("GET /api/facets", s.user(s.facets))
	m.HandleFunc("GET /api/progress", s.user(s.getProgress))
	m.HandleFunc("PUT /api/progress/{id}", s.user(s.putProgress))
	m.HandleFunc("GET /api/home", s.user(s.home))
	m.HandleFunc("GET /api/live", s.user(s.liveEvents))
	m.HandleFunc("GET /api/events", s.user(s.listEvents))
	m.HandleFunc("GET /api/events/{id}", s.user(s.getEvent))
	m.HandleFunc("GET /api/playlists", s.user(s.listPlaylists))
	m.HandleFunc("GET /api/playlists/{id}", s.user(s.getPlaylist))
	m.HandleFunc("GET /api/people", s.user(s.listPeople))
	m.HandleFunc("GET /api/people/{name}", s.user(s.getPerson))
	m.HandleFunc("GET /api/people/{name}/comments", s.user(s.personComments))
	m.HandleFunc("PUT /api/people/{name}", s.user(s.setPersonProfile))
	m.HandleFunc("PUT /api/people/{name}/photo", s.user(s.setPersonPhoto))
	m.HandleFunc("PUT /api/admin/people/{name}/account", s.admin(s.linkPerson))
	m.HandleFunc("POST /api/admin/people/{name}/rename", s.admin(s.renamePerson))
	m.HandleFunc("POST /api/playlists", s.user(s.createPlaylist))
	m.HandleFunc("PUT /api/playlists/{id}", s.user(s.updatePlaylist))
	m.HandleFunc("DELETE /api/playlists/{id}", s.user(s.deletePlaylist))

	m.HandleFunc("GET /api/videos/{id}/comments", s.user(s.listComments))
	m.HandleFunc("POST /api/videos/{id}/comments", s.user(s.addComment))
	m.HandleFunc("PATCH /api/videos/{id}/comments/{cid}", s.user(s.editComment))
	m.HandleFunc("DELETE /api/videos/{id}/comments/{cid}", s.user(s.deleteComment))
	m.HandleFunc("PUT /api/videos/{id}/like", s.user(s.setLike))
	m.HandleFunc("POST /api/videos/{id}/view", s.user(s.addView))
	m.HandleFunc("GET /api/videos/{id}/transcript", s.user(s.transcript))

	m.HandleFunc("GET /api/admin/users", s.admin(s.listUsers))
	m.HandleFunc("DELETE /api/admin/users/{id}", s.admin(s.removeUser))
	m.HandleFunc("GET /api/admin/invites", s.admin(s.listInvites))
	m.HandleFunc("POST /api/admin/invites", s.admin(s.createInvite))
	m.HandleFunc("DELETE /api/admin/invites/{id}", s.admin(s.revokeInvite))
	m.HandleFunc("GET /api/admin/guest-links", s.admin(s.listGuestLinks))
	m.HandleFunc("POST /api/admin/guest-links", s.admin(s.createGuestLink))
	m.HandleFunc("DELETE /api/admin/guest-links/{id}", s.admin(s.revokeGuestLink))

	m.HandleFunc("POST /api/admin/uploads", s.admin(s.startUpload))
	m.HandleFunc("GET /api/admin/uploads/{id}", s.admin(s.uploadStatus))
	m.HandleFunc("PUT /api/admin/uploads/{id}", s.admin(s.uploadChunk))
	m.HandleFunc("DELETE /api/admin/uploads/{id}", s.admin(s.cancelUpload))
	m.HandleFunc("POST /api/admin/uploads/{id}/finish", s.admin(s.finishUpload))
	m.HandleFunc("PATCH /api/admin/videos/{id}", s.admin(s.editVideo))
	m.HandleFunc("DELETE /api/admin/videos/{id}", s.admin(s.trashVideo))
	m.HandleFunc("GET /api/admin/videos/{id}/history", s.admin(s.videoHistory))
	m.HandleFunc("POST /api/admin/videos/{id}/history/{change}/restore", s.admin(s.restoreChange))
	m.HandleFunc("POST /api/admin/videos/{id}/thumbnail", s.admin(s.thumbFromFrame))
	m.HandleFunc("PUT /api/admin/videos/{id}/thumbnail", s.admin(s.thumbFromImage))
	m.HandleFunc("POST /api/admin/videos/{id}/web-copy", s.admin(s.retryWebCopy))
	m.HandleFunc("POST /api/admin/videos/{id}/import", s.admin(s.importVideo))
	m.HandleFunc("GET /api/admin/videos/{id}/subtitles", s.admin(s.subtitleStatus))
	m.HandleFunc("POST /api/admin/videos/{id}/subtitles", s.admin(s.requestSubtitles))
	m.HandleFunc("PATCH /api/admin/videos/{id}/transcript", s.admin(s.fixTranscript))
	m.HandleFunc("GET /api/admin/videos/{id}/suggest", s.admin(s.suggestStatus))
	m.HandleFunc("POST /api/admin/videos/{id}/suggest", s.admin(s.requestSuggestion))
	m.HandleFunc("GET /api/admin/faces", s.admin(s.facesOverview))
	m.HandleFunc("GET /api/admin/faces/review", s.admin(s.facesReview))
	m.HandleFunc("POST /api/admin/faces/decide", s.admin(s.decideFaces))
	m.HandleFunc("GET /api/admin/videos/{id}/faces", s.admin(s.videoFaces))
	m.HandleFunc("GET /api/admin/videos/{id}/checksum", s.admin(s.checksumStatus))
	m.HandleFunc("POST /api/admin/videos/{id}/checksum/accept", s.admin(s.acceptFile))

	m.HandleFunc("GET /api/admin/tasks", s.admin(s.tasksOverview))
	m.HandleFunc("POST /api/admin/tasks", s.admin(s.startTask))
	m.HandleFunc("POST /api/admin/tasks/estimate", s.admin(s.estimateTask))
	m.HandleFunc("PUT /api/admin/tasks/settings", s.admin(s.setTaskSettings))
	m.HandleFunc("POST /api/admin/tasks/pause", s.admin(s.pauseAllTasks))
	m.HandleFunc("POST /api/admin/tasks/resume", s.admin(s.resumeAllTasks))
	m.HandleFunc("POST /api/admin/tasks/runs/{id}/{action}", s.admin(s.controlRun))
	m.HandleFunc("POST /api/admin/tasks/runs/{id}/undo", s.admin(s.undoRun))
	m.HandleFunc("POST /api/admin/tasks/queues/{name}/{action}", s.admin(s.controlQueue))

	m.HandleFunc("GET /api/admin/inbox", s.admin(s.inbox))
	m.HandleFunc("POST /api/admin/inbox/split", s.admin(s.splitFolder))
	m.HandleFunc("POST /api/admin/inbox/decide", s.admin(s.decide))
	m.HandleFunc("GET /api/admin/inbox/duplicates", s.admin(s.duplicates))
	m.HandleFunc("GET /api/admin/inbox/suggestions", s.admin(s.listSuggestions))
	m.HandleFunc("POST /api/admin/inbox/suggestions/accept", s.admin(s.acceptSuggestions))
	m.HandleFunc("POST /api/admin/inbox/suggestions/{id}/accept", s.admin(s.acceptSuggestion))
	m.HandleFunc("POST /api/admin/inbox/suggestions/{id}/reject", s.admin(s.rejectSuggestion))
	m.HandleFunc("PUT /api/admin/sources/{name}", s.admin(s.setSource))

	// No s.user wrapper: guests may reach some media, so each handler checks access.
	m.HandleFunc("GET /media/{id}/video", s.videoFile)
	m.HandleFunc("GET /media/{id}/original", s.originalFile)
	m.HandleFunc("GET /media/{id}/thumb", s.thumbFile)
	m.HandleFunc("GET /media/{id}/storyboard", s.storyboardFile)
	m.HandleFunc("GET /media/{id}/subtitles", s.subtitleFile)
	m.HandleFunc("GET /media/person/{name}/photo", s.personPhoto)
	m.HandleFunc("GET /media/faces/{id}/{n}", s.faceThumb)
	m.HandleFunc("GET /media/inbox/{id}/video", s.inboxMedia) // admins only
	m.HandleFunc("GET /media/inbox/{id}/thumb", s.inboxMedia)

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "Not found.") })
	m.HandleFunc("/", s.app)
	return s
}

// Close saves how the task runs are going: call it once the HTTP server
// has shut down.
func (s *Server) Close() error { return s.tasks.Close() }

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
