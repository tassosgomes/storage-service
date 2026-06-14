package storage

import (
	"crypto/rand"
	"path/filepath"
	"strings"

	"github.com/oklog/ulid/v2"
)

// NewObjectKey generates an opaque object key in the format <2-char-prefix>/<ULID>.<ext>.
// The prefix is the first two characters of the ULID string (per ADR-009).
// If originalFilename has no extension, the key omits the extension suffix.
func NewObjectKey(originalFilename string) string {
	id := ulid.MustNew(ulid.Now(), rand.Reader)
	idStr := id.String()
	prefix := idStr[:2]

	ext := filepath.Ext(originalFilename)
	if ext != "" {
		ext = strings.ToLower(ext)
		return prefix + "/" + idStr + ext
	}
	return prefix + "/" + idStr
}

// NewPublicID generates a new ULID string for use as a public file identifier.
func NewPublicID() string {
	return ulid.MustNew(ulid.Now(), rand.Reader).String()
}
