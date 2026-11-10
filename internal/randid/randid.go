// Package randid makes the short random IDs the stores give their records.
package randid

import (
	"crypto/rand"
	"encoding/hex"
)

// New is prefix + 16 hex digits: "pl_3f9a…".
func New(prefix string) string {
	b := make([]byte, 8)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
