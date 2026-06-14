// Package deletion implements the file deletion domain logic.
package deletion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// ErrNotFound is returned when the file does not exist for the given tenant.
var ErrNotFound = errors.New("file not found")

// storageDeleter abstracts the S3 deletion operation.
type storageDeleter interface {
	DeleteObject(ctx context.Context, key string) error
}

// fileRepo abstracts file metadata persistence.
type fileRepo interface {
	GetByID(ctx context.Context, id, tenantID string) (*domain.File, error)
	Delete(ctx context.Context, id, tenantID string) error
}

// scanJobRepo abstracts scan job persistence.
type scanJobRepo interface {
	GetByFileID(ctx context.Context, fileID string) (*domain.ScanJob, error)
	Delete(ctx context.Context, id string) error
}

// Service orchestrates file deletion: S3 removal, scan job cleanup, metadata removal.
type Service struct {
	store    storageDeleter
	files    fileRepo
	scanJobs scanJobRepo
	logger   *slog.Logger
}

// NewService creates a new deletion Service.
func NewService(store storageDeleter, files fileRepo, scanJobs scanJobRepo, logger *slog.Logger) *Service {
	return &Service{
		store:    store,
		files:    files,
		scanJobs: scanJobs,
		logger:   logger,
	}
}

// Delete removes a file from S3 and its metadata from MongoDB. It returns
// ErrNotFound when the file does not exist for the given tenant.
//
// The deletion order is: verify → S3 delete → scan job remove → metadata remove.
// If S3 delete succeeds but the metadata delete fails, the file record is left
// orphaned in MongoDB (recoverable via a cleanup job).
func (s *Service) Delete(ctx context.Context, fileID, tenantID string) error {
	file, err := s.files.GetByID(ctx, fileID, tenantID)
	if err != nil {
		return fmt.Errorf("get file: %w", err)
	}
	if file == nil {
		return ErrNotFound
	}

	if err := s.store.DeleteObject(ctx, file.ObjectKey); err != nil {
		return fmt.Errorf("delete s3 object: %w", err)
	}

	// Clean up the pending scan job; non-fatal if it doesn't exist or fails.
	if job, err := s.scanJobs.GetByFileID(ctx, fileID); err != nil {
		s.logger.Warn("failed to look up scan job during deletion",
			slog.String("file_id", fileID), slog.String("error", err.Error()))
	} else if job != nil {
		if err := s.scanJobs.Delete(ctx, job.ID); err != nil {
			s.logger.Warn("failed to remove scan job during deletion",
				slog.String("job_id", job.ID), slog.String("error", err.Error()))
		}
	}

	if err := s.files.Delete(ctx, fileID, tenantID); err != nil {
		return fmt.Errorf("delete file metadata: %w", err)
	}

	return nil
}
