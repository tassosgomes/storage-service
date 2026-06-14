// Package download implements the file download domain logic.
package download

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

const defaultTTL = 15 * time.Minute

// ErrNotFound is returned when the requested file does not exist for the tenant.
var ErrNotFound = errors.New("file not found")

// ErrNotClean is returned when a download is requested for a file that is not
// in the 'clean' status (e.g., pending_scan, infected, deleted).
type ErrNotClean struct {
	Status string
}

func (e *ErrNotClean) Error() string {
	return fmt.Sprintf("file not available for download: status is %q", e.Status)
}

// fileRepo abstracts file metadata retrieval.
type fileRepo interface {
	GetByID(ctx context.Context, id, tenantID string) (*domain.File, error)
}

// storagePresigner abstracts presigned URL generation.
type storagePresigner interface {
	PresignGetObject(ctx context.Context, key string, expiry time.Duration, disposition string) (string, error)
}

// Request holds the inputs for a download request.
type Request struct {
	FileID   string
	TenantID string
	TTL      time.Duration // defaults to 15 minutes if zero
}

// Response holds the presigned download URL and its expiry time.
type Response struct {
	DownloadURL string
	ExpiresAt   time.Time
}

// Service handles download authorization, status checks, and presigned URL generation.
type Service struct {
	files   fileRepo
	storage storagePresigner
}

// NewService creates a new download Service.
func NewService(files fileRepo, store storagePresigner) *Service {
	return &Service{files: files, storage: store}
}

// Download checks authorization, validates the file status, and returns a
// time-limited presigned URL for direct download from S3.
//
// Returns ErrNotFound when the file does not exist for the given tenant.
// Returns *ErrNotClean when the file status is not 'clean'.
func (s *Service) Download(ctx context.Context, req Request) (*Response, error) {
	ttl := req.TTL
	if ttl <= 0 {
		ttl = defaultTTL
	}

	file, err := s.files.GetByID(ctx, req.FileID, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("get file: %w", err)
	}
	if file == nil {
		return nil, ErrNotFound
	}

	if file.Status != domain.FileStatusClean {
		return nil, &ErrNotClean{Status: file.Status}
	}

	disposition := buildContentDisposition(file.OriginalName)
	url, err := s.storage.PresignGetObject(ctx, file.ObjectKey, ttl, disposition)
	if err != nil {
		return nil, fmt.Errorf("presign get object: %w", err)
	}

	return &Response{
		DownloadURL: url,
		ExpiresAt:   time.Now().UTC().Add(ttl),
	}, nil
}

// buildContentDisposition returns a safe Content-Disposition header value with
// the given filename. Double quotes in the filename are escaped to prevent
// header injection.
func buildContentDisposition(filename string) string {
	escaped := strings.ReplaceAll(filename, `"`, `\"`)
	// Also strip CR/LF to prevent header injection.
	escaped = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, escaped)
	return fmt.Sprintf(`attachment; filename="%s"`, escaped)
}
