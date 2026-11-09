package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"mitube/internal/auth"
	"mitube/internal/usererr"
)

// respond writes v as JSON. API responses are never cached.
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

// fail reports err. Messages written for people (usererr) are shown: with
// the given status, or 404 / 403 for missing things / missing permission.
// Anything else is logged and hidden behind a generic 500.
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

// throttled answers 429 when ip has used up its failed attempts.
func throttled(w http.ResponseWriter, l *auth.Limiter, ip string) bool {
	if l.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
		return true
	}
	return false
}

// readJSON decodes a small JSON body, answering 400 if it's malformed.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "Invalid request.")
		return false
	}
	return true
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
