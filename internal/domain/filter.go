// Package domain contains the core data models for the Storage Service.
package domain

import "time"

// FileListFilter holds query parameters for listing files.
type FileListFilter struct {
	Status string
	From   *time.Time // created_at >= From
	To     *time.Time // created_at <= To
	Limit  int64
	After  string // cursor: last-seen file ID (exclusive, used for keyset pagination)
}
