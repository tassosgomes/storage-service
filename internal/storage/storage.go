// Package storage provides an interface and S3-compatible implementation for
// object storage operations.
package storage

import (
	"context"
	"io"
	"time"
)

// ObjectInfo contains metadata about a stored object returned by HeadObject.
type ObjectInfo struct {
	Size        int64
	ContentType string
	ETag        string
}

// CompletedPart represents a completed multipart upload part.
type CompletedPart struct {
	PartNumber int32
	ETag       string
}

// Storage abstracts operations on the S3-compatible backend.
type Storage interface {
	PutObject(ctx context.Context, key string, body io.Reader, size int64,
		contentType, originalFilename string) error
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	DeleteObject(ctx context.Context, key string) error
	HeadObject(ctx context.Context, key string) (*ObjectInfo, error)
	CreateMultipartUpload(ctx context.Context, key, contentType string) (uploadID string, err error)
	CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []CompletedPart) error
	AbortMultipartUpload(ctx context.Context, key, uploadID string) error
	PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32,
		expiry time.Duration) (url string, err error)
	PresignGetObject(ctx context.Context, key string, expiry time.Duration,
		disposition string) (url string, err error)
}
