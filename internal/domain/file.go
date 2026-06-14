// Package domain contains the core data models for the Storage Service.
package domain

import "time"

// File represents a stored file metadata record.
type File struct {
	ID             string     `bson:"_id"`
	TenantID       string     `bson:"tenant_id"`
	OwnerService   string     `bson:"owner_service"`
	Bucket         string     `bson:"bucket"`
	ObjectKey      string     `bson:"object_key"`
	OriginalName   string     `bson:"original_name"`
	SizeBytes      int64      `bson:"size_bytes"`
	ContentType    string     `bson:"content_type"`
	Status         string     `bson:"status"`
	ScanDetails    string     `bson:"scan_details"`
	ChecksumSHA256 string     `bson:"checksum_sha256"`
	CreatedAt      time.Time  `bson:"created_at"`
	ScannedAt      *time.Time `bson:"scanned_at,omitempty"`
}

// FileStatus represents the possible statuses of a file.
const (
	FileStatusPendingScan = "pending_scan"
	FileStatusClean       = "clean"
	FileStatusInfected    = "infected"
	FileStatusDeleted     = "deleted"
)
