package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"mitube/internal/auth"
	"mitube/internal/usererr"
)

func respond(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("server: encode: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, v any) { respond(w, http.StatusOK, v) }

func writeErr(w http.ResponseWriter, code int, msg string) {
	respond(w, code, map[string]string{"error": msg})
}

// code applies to usererr.Error only. Anything not written for people is
// logged and hidden behind a generic 500, so internals never reach clients.
func fail(w http.ResponseWriter, code int, err error) {
	var ue usererr.Error
	var nf usererr.NotFound
	var fb usererr.Forbidden
	switch {
	case errors.As(err, &ue):
		writeErr(w, code, ue.Error())
	case errors.As(err, &nf):
		writeErr(w, http.StatusNotFound, nf.Error())
	case errors.As(err, &fb):
		writeErr(w, http.StatusForbidden, fb.Error())
	default:
		log.Printf("server: %v", err)
		writeErr(w, http.StatusInternalServerError, "Something went wrong.")
	}
}

// throttle answers 429 to a client that has failed too often. Otherwise it
// counts this request as a wrong guess, and the caller calls forgive when
// it turns out not to be one.
func (s *Server) throttle(w http.ResponseWriter, r *http.Request, l *auth.Limiter) (forgive func(), ok bool) {
	forgive, ok = l.Take(s.clientIP(r))
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
	}
	return forgive, ok
}

// page reads ?offset and ?limit; a missing or invalid limit is def, and one
// over most is most.
func page(r *http.Request, def, most int) (offset, limit int) {
	q := r.URL.Query()
	offset, _ = strconv.Atoi(q.Get("offset"))
	limit, _ = strconv.Atoi(q.Get("limit"))
	if limit < 1 {
		limit = def
	}
	return max(0, offset), min(limit, most)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONUpTo(w, r, v, 64<<10)
}

// readJSONUpTo is readJSON for a body of up to most bytes.
func readJSONUpTo(w http.ResponseWriter, r *http.Request, v any, most int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, most)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid request.")
		return false
	}
	return true
}

// reply answers with v, or with the error if there is one.
func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, v)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
