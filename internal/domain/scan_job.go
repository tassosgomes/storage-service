// Package domain contains the core data models for the Storage Service.
package domain

import "time"

// ScanJob represents a queued antivirus scan job.
type ScanJob struct {
	ID           string    `bson:"_id"`
	FileID       string    `bson:"file_id"`
	Status       string    `bson:"status"`
	Attempts     int       `bson:"attempts"`
	ErrorMessage string    `bson:"error_message"`
	CreatedAt    time.Time `bson:"created_at"`
	UpdatedAt    time.Time `bson:"updated_at"`
}

// ScanJobStatus represents the possible statuses of a scan job.
const (
	ScanJobStatusPending = "pending"
	ScanJobStatusRunning = "running"
	ScanJobStatusDone    = "done"
	ScanJobStatusFailed  = "failed"
)
