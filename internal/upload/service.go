// Package upload implements the simple file upload domain logic.
package upload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/storage"
)

// fileRepo is the minimal repository interface required by Service.
type fileRepo interface {
	Create(ctx context.Context, f *domain.File) error
}

// scanJobRepo is the minimal repository interface for queuing scan jobs.
type scanJobRepo interface {
	Create(ctx context.Context, j *domain.ScanJob) error
}

// Request holds the inputs for a simple file upload.
type Request struct {
	Body             io.Reader
	Size             int64
	ContentType      string
	OriginalFilename string
	TenantID         string
	OwnerService     string
	Bucket           string
}

// Service orchestrates a simple file upload: stores to S3, persists metadata
// in MongoDB, and enqueues an antivirus scan job.
type Service struct {
	store    storage.Storage
	files    fileRepo
	scanJobs scanJobRepo
	logger   *slog.Logger
}

// NewService creates a new Service with the provided dependencies.
func NewService(store storage.Storage, files fileRepo, scanJobs scanJobRepo, logger *slog.Logger) *Service {
	return &Service{
		store:    store,
		files:    files,
		scanJobs: scanJobs,
		logger:   logger,
	}
}

// Upload stores the file in S3, computes a SHA256 checksum during streaming,
// creates a metadata record in MongoDB, and enqueues an antivirus scan job.
// It returns the created File on success.
func (s *Service) Upload(ctx context.Context, req Request) (*domain.File, error) {
	id := storage.NewPublicID()
	key := storage.NewObjectKey(req.OriginalFilename)

	hasher := sha256.New()
	teeBody := io.TeeReader(req.Body, hasher)

	if err := s.store.PutObject(ctx, key, teeBody, req.Size, req.ContentType, req.OriginalFilename); err != nil {
		return nil, fmt.Errorf("put object to s3: %w", err)
	}

	checksum := hex.EncodeToString(hasher.Sum(nil))
	now := time.Now().UTC()

	file := &domain.File{
		ID:             id,
		TenantID:       req.TenantID,
		OwnerService:   req.OwnerService,
		Bucket:         req.Bucket,
		ObjectKey:      key,
		OriginalName:   req.OriginalFilename,
		SizeBytes:      req.Size,
		ContentType:    req.ContentType,
		Status:         domain.FileStatusPendingScan,
		ChecksumSHA256: checksum,
		CreatedAt:      now,
	}

	if err := s.files.Create(ctx, file); err != nil {
		return nil, fmt.Errorf("persist file metadata: %w", err)
	}

	scanJob := &domain.ScanJob{
		ID:        storage.NewPublicID(),
		FileID:    id,
		Status:    domain.ScanJobStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.scanJobs.Create(ctx, scanJob); err != nil {
		// Non-fatal: the file record exists and a retry or manual re-queue can
		// recover the scan. Log but do not fail the upload.
		s.logger.Error("failed to enqueue scan job",
			slog.String("file_id", id),
			slog.String("error", err.Error()),
		)
	}

	return file, nil
}
