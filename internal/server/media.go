package server

import (
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/playlists"
)

// Guests reach only their link's video or whatever is in its playlist right
// now, so removing a video from the playlist revokes it.
func (s *Server) mediaAccess(r *http.Request, download bool) (library.Video, bool) {
	v, ok := s.lib.Get(r.PathValue("id"))
	if !ok {
		return v, false
	}
	if u := s.currentUser(r); u != nil {
		return v, !download || v.Downloadable || u.IsAdmin()
	}
	if c, err := r.Cookie(guestCookie); err == nil {
		if g, ok := s.auth.GuestGrant(c.Value); ok && (g.AllowDownload || !download) {
			return v, s.grantCovers(g, v.ID)
		}
	}
	return v, false
}

func (s *Server) grantCovers(g auth.Grant, videoID string) bool {
	if g.VideoID != "" {
		return g.VideoID == videoID
	}
	p, ok := s.sharedPlaylist(g.PlaylistID, g.SharedByID)
	return ok && slices.Contains(p.Videos, videoID)
}

// sharedPlaylist is the playlist a guest link shares, for as long as the
// person who made the link could still share it: once the owner makes a
// playlist private, links made by others stop working.
func (s *Server) sharedPlaylist(id, sharerID string) (playlists.Playlist, bool) {
	p, ok := s.playlists.Get(id)
	return p, ok && (p.Visibility == playlists.Family || p.OwnerID == sharerID)
}

// PlayFile prefers the web copy (e.g. for iPhone HEVC), and ?quality=lite
// asks for the smaller copy, if there is one. http.ServeContent handles
// Range requests, so seeking works and only what's watched is sent.
func (s *Server) videoFile(w http.ResponseWriter, r *http.Request) {
	v, ok := s.mediaAccess(r, false)
	if !ok {
		http.NotFound(w, r)
		return
	}
	file := v.PlayFile()
	if r.URL.Query().Get("quality") == "lite" && v.Lite != "" {
		file = v.LiteFile()
	}
	serveFile(w, r, file, "private, max-age=3600")
}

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

func (s *Server) storyboardFile(w http.ResponseWriter, r *http.Request) {
	v, ok := s.mediaAccess(r, false)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// The URL carries ?v=<mtime>, so the browser can keep it.
	serveFile(w, r, v.StoryboardFile(), "private, max-age=31536000, immutable")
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

// Unknown extensionless paths get index.html so the client-side router can
// handle them.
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
