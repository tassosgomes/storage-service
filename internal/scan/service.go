// Package scan implements the antivirus scan service and background worker.
package scan

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/scanner"
)

const maxAttempts = 5

// fileRepo abstracts file metadata operations required by the scan service.
type fileRepo interface {
	GetByIDInternal(ctx context.Context, id string) (*domain.File, error)
	UpdateScanResult(ctx context.Context, id, tenantID, status, details string, scannedAt *time.Time) error
	Delete(ctx context.Context, id, tenantID string) error
}

// scanJobRepo abstracts scan job operations required by the scan service.
type scanJobRepo interface {
	UpdateStatus(ctx context.Context, id, status, errMsg string, attempts int) error
}

// objectStore abstracts S3 operations required for scanning.
type objectStore interface {
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	DeleteObject(ctx context.Context, key string) error
}

// Service processes a single scan job: downloads the file from S3, scans it
// with ClamAV, and updates the file status accordingly.
type Service struct {
	files    fileRepo
	scanJobs scanJobRepo
	store    objectStore
	scanner  scanner.Scanner
	logger   *slog.Logger
}

// NewService creates a new scan Service.
func NewService(files fileRepo, scanJobs scanJobRepo, store objectStore, sc scanner.Scanner, logger *slog.Logger) *Service {
	return &Service{
		files:    files,
		scanJobs: scanJobs,
		store:    store,
		scanner:  sc,
		logger:   logger,
	}
}

// ProcessJob executes the full scan pipeline for a claimed scan job.
// On ClamAV error: resets to pending or marks failed after maxAttempts.
// On clean: updates file to clean with scanned_at.
// On infected: deletes object from S3, removes file metadata, logs security event.
func (s *Service) ProcessJob(ctx context.Context, job *domain.ScanJob) {
	attempts := job.Attempts + 1

	file, err := s.files.GetByIDInternal(ctx, job.FileID)
	if err != nil {
		s.logger.Error("scan: failed to get file",
			slog.String("job_id", job.ID),
			slog.String("file_id", job.FileID),
			slog.String("error", err.Error()))
		s.markFailed(ctx, job, attempts, "failed to get file: "+err.Error())
		return
	}
	if file == nil {
		s.logger.Warn("scan: file not found, dropping job",
			slog.String("job_id", job.ID), slog.String("file_id", job.FileID))
		_ = s.scanJobs.UpdateStatus(ctx, job.ID, domain.ScanJobStatusFailed, "file not found", attempts)
		return
	}

	reader, err := s.store.GetObject(ctx, file.ObjectKey)
	if err != nil {
		s.logger.Error("scan: failed to get object from s3",
			slog.String("job_id", job.ID), slog.String("key", file.ObjectKey), slog.String("error", err.Error()))
		s.retryOrFail(ctx, job, attempts, "get object: "+err.Error())
		return
	}
	defer reader.Close()

	result, err := s.scanner.Scan(ctx, reader)
	if err != nil {
		s.logger.Error("scan: clamd error",
			slog.String("job_id", job.ID), slog.String("key", file.ObjectKey), slog.String("error", err.Error()))
		s.retryOrFail(ctx, job, attempts, "scan error: "+err.Error())
		return
	}

	if result.IsClean {
		s.handleClean(ctx, job, file, attempts)
	} else {
		s.handleInfected(ctx, job, file, result.VirusName, attempts)
	}
}

func (s *Service) handleClean(ctx context.Context, job *domain.ScanJob, file *domain.File, attempts int) {
	now := time.Now().UTC()
	if err := s.files.UpdateScanResult(ctx, file.ID, file.TenantID, domain.FileStatusClean, "", &now); err != nil {
		s.logger.Error("scan: failed to update file to clean",
			slog.String("file_id", file.ID), slog.String("error", err.Error()))
		s.markFailed(ctx, job, attempts, "update file clean: "+err.Error())
		return
	}
	if err := s.scanJobs.UpdateStatus(ctx, job.ID, domain.ScanJobStatusDone, "", attempts); err != nil {
		s.logger.Warn("scan: failed to mark job done",
			slog.String("job_id", job.ID), slog.String("error", err.Error()))
	}
	s.logger.Info("scan: file clean",
		slog.String("file_id", file.ID), slog.String("key", file.ObjectKey))
}

func (s *Service) handleInfected(ctx context.Context, job *domain.ScanJob, file *domain.File, virusName string, attempts int) {
	// Security event log — always written.
	s.logger.Error("scan: MALWARE DETECTED",
		slog.String("file_id", file.ID),
		slog.String("tenant_id", file.TenantID),
		slog.String("key", file.ObjectKey),
		slog.String("virus_name", virusName),
	)

	if err := s.store.DeleteObject(ctx, file.ObjectKey); err != nil {
		s.logger.Error("scan: failed to delete infected object from s3",
			slog.String("key", file.ObjectKey), slog.String("error", err.Error()))
	}

	details := fmt.Sprintf("infected: %s", virusName)
	if err := s.files.UpdateScanResult(ctx, file.ID, file.TenantID, domain.FileStatusInfected, details, nil); err != nil {
		s.logger.Error("scan: failed to update file to infected",
			slog.String("file_id", file.ID), slog.String("error", err.Error()))
	}

	if err := s.scanJobs.UpdateStatus(ctx, job.ID, domain.ScanJobStatusDone, details, attempts); err != nil {
		s.logger.Warn("scan: failed to mark job done after infected",
			slog.String("job_id", job.ID), slog.String("error", err.Error()))
	}
}

func (s *Service) retryOrFail(ctx context.Context, job *domain.ScanJob, attempts int, reason string) {
	if attempts >= maxAttempts {
		s.markFailed(ctx, job, attempts, reason)
		return
	}
	if err := s.scanJobs.UpdateStatus(ctx, job.ID, domain.ScanJobStatusPending, reason, attempts); err != nil {
		s.logger.Error("scan: failed to reset job to pending",
			slog.String("job_id", job.ID), slog.String("error", err.Error()))
	}
}

func (s *Service) markFailed(ctx context.Context, job *domain.ScanJob, attempts int, reason string) {
	if err := s.scanJobs.UpdateStatus(ctx, job.ID, domain.ScanJobStatusFailed, reason, attempts); err != nil {
		s.logger.Error("scan: failed to mark job failed",
			slog.String("job_id", job.ID), slog.String("error", err.Error()))
	}
}
