// Package usererr marks errors whose message is written for people, so the
// API can show it as-is. Anything else is logged and shown as a generic error.
package usererr

// Error is a problem with the request ("Give the video a title.").
type Error string

func (e Error) Error() string { return string(e) }

// NotFound is a missing thing ("Video not found.").
type NotFound string

func (e NotFound) Error() string { return string(e) }

// Forbidden is something this person may not do ("Only the owner can…").
type Forbidden string

func (e Forbidden) Error() string { return string(e) }
