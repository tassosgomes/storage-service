// Package domain contains the core data models for the Storage Service.
package domain

import "time"

// MultipartSession represents an ongoing multipart upload session.
type MultipartSession struct {
	ID           string    `bson:"_id"`
	UploadID     string    `bson:"upload_id"`
	TenantID     string    `bson:"tenant_id"`
	OwnerService string    `bson:"owner_service"`
	Bucket       string    `bson:"bucket"`
	ObjectKey    string    `bson:"object_key"`
	ContentType  string    `bson:"content_type"`
	OriginalName string    `bson:"original_name"`
	TotalParts   int32     `bson:"total_parts"`
	Status       string    `bson:"status"`
	CreatedAt    time.Time `bson:"created_at"`
	ExpiresAt    time.Time `bson:"expires_at"`
}

// MultipartSessionStatus represents the possible statuses of a multipart session.
const (
	MultipartStatusStarted   = "started"
	MultipartStatusCompleted = "completed"
	MultipartStatusAborted   = "aborted"
)
