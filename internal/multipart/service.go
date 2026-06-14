// Package multipart implements the multipart upload domain logic.
package multipart

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/storage"
)

const (
	maxPartSize    int64 = 16 << 20 // 16 MB
	maxTotalSize   int64 = 1 << 30  // 1 GB
	maxTotalParts  int32 = 10000
	sessionTTL           = 7 * 24 * time.Hour
	partPresignTTL       = 7 * 24 * time.Hour
)

// ErrSessionNotFound is returned when no session exists for the given ID and tenant.
var ErrSessionNotFound = errors.New("multipart session not found")

// ErrInvalidParts is returned when part count or size validation fails.
type ErrInvalidParts struct{ Reason string }

func (e *ErrInvalidParts) Error() string { return "invalid multipart request: " + e.Reason }

// multipartStorage is the S3 surface required by the multipart service.
type multipartStorage interface {
	CreateMultipartUpload(ctx context.Context, key, contentType string) (string, error)
	CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []storage.CompletedPart) error
	AbortMultipartUpload(ctx context.Context, key, uploadID string) error
	PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expiry time.Duration) (string, error)
	HeadObject(ctx context.Context, key string) (*storage.ObjectInfo, error)
}

// sessionRepo abstracts multipart session persistence.
type sessionRepo interface {
	Create(ctx context.Context, s *domain.MultipartSession) error
	GetByID(ctx context.Context, id, tenantID string) (*domain.MultipartSession, error)
	UpdateStatus(ctx context.Context, id, tenantID, status string) error
	Delete(ctx context.Context, id, tenantID string) error
}

// fileRepo abstracts file metadata persistence.
type fileRepo interface {
	Create(ctx context.Context, f *domain.File) error
}

// scanJobRepo abstracts scan job queuing.
type scanJobRepo interface {
	Create(ctx context.Context, j *domain.ScanJob) error
}

// InitiateRequest holds the inputs for starting a multipart upload.
type InitiateRequest struct {
	OriginalFilename string
	ContentType      string
	TenantID         string
	OwnerService     string
	Bucket           string
	TotalParts       int32
	PartSize         int64 // declared size per part in bytes; used for total-size validation
}

// InitiateResponse holds the result of initiating a multipart upload.
type InitiateResponse struct {
	SessionID     string
	UploadID      string
	PresignedURLs []string
	ExpiresAt     time.Time
}

// CompleteRequest holds the inputs for completing a multipart upload.
type CompleteRequest struct {
	SessionID string
	TenantID  string
	Parts     []storage.CompletedPart
}

// AbortRequest holds the inputs for aborting a multipart upload.
type AbortRequest struct {
	SessionID string
	TenantID  string
}

// Service orchestrates multipart uploads.
type Service struct {
	store    multipartStorage
	sessions sessionRepo
	files    fileRepo
	scanJobs scanJobRepo
	logger   *slog.Logger
}

// NewService creates a new multipart upload Service.
func NewService(store multipartStorage, sessions sessionRepo, files fileRepo, scanJobs scanJobRepo, logger *slog.Logger) *Service {
	return &Service{
		store:    store,
		sessions: sessions,
		files:    files,
		scanJobs: scanJobs,
		logger:   logger,
	}
}

// Initiate starts a multipart upload: creates the S3 session, generates presigned
// URLs for each part, and persists the session metadata.
func (s *Service) Initiate(ctx context.Context, req InitiateRequest) (*InitiateResponse, error) {
	if err := validateInitiate(req); err != nil {
		return nil, err
	}

	key := storage.NewObjectKey(req.OriginalFilename)
	sessionID := storage.NewPublicID()

	uploadID, err := s.store.CreateMultipartUpload(ctx, key, req.ContentType)
	if err != nil {
		return nil, fmt.Errorf("create s3 multipart upload: %w", err)
	}

	presignedURLs := make([]string, req.TotalParts)
	for i := int32(1); i <= req.TotalParts; i++ {
		url, err := s.store.PresignUploadPart(ctx, key, uploadID, i, partPresignTTL)
		if err != nil {
			s.abortQuietly(ctx, key, uploadID)
			return nil, fmt.Errorf("presign part %d: %w", i, err)
		}
		presignedURLs[i-1] = url
	}

	now := time.Now().UTC()
	expiresAt := now.Add(sessionTTL)

	session := &domain.MultipartSession{
		ID:           sessionID,
		UploadID:     uploadID,
		TenantID:     req.TenantID,
		OwnerService: req.OwnerService,
		Bucket:       req.Bucket,
		ObjectKey:    key,
		ContentType:  req.ContentType,
		OriginalName: req.OriginalFilename,
		TotalParts:   req.TotalParts,
		Status:       domain.MultipartStatusStarted,
		CreatedAt:    now,
		ExpiresAt:    expiresAt,
	}
	if err := s.sessions.Create(ctx, session); err != nil {
		s.abortQuietly(ctx, key, uploadID)
		return nil, fmt.Errorf("persist multipart session: %w", err)
	}

	return &InitiateResponse{
		SessionID:     sessionID,
		UploadID:      uploadID,
		PresignedURLs: presignedURLs,
		ExpiresAt:     expiresAt,
	}, nil
}

// Complete finalizes a multipart upload: assembles parts in S3, creates file
// metadata, and enqueues an antivirus scan job.
func (s *Service) Complete(ctx context.Context, req CompleteRequest) (*domain.File, error) {
	session, err := s.sessions.GetByID(ctx, req.SessionID, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	if session == nil {
		return nil, ErrSessionNotFound
	}

	if err := s.store.CompleteMultipartUpload(ctx, session.ObjectKey, session.UploadID, req.Parts); err != nil {
		return nil, fmt.Errorf("complete s3 multipart upload: %w", err)
	}

	// Get the actual object size from S3; non-fatal if it fails.
	var sizeBytes int64
	if info, err := s.store.HeadObject(ctx, session.ObjectKey); err != nil {
		s.logger.Warn("head object failed after multipart completion, size will be 0",
			slog.String("key", session.ObjectKey), slog.String("error", err.Error()))
	} else if info != nil {
		sizeBytes = info.Size
	}

	now := time.Now().UTC()
	fileID := storage.NewPublicID()

	file := &domain.File{
		ID:           fileID,
		TenantID:     session.TenantID,
		OwnerService: session.OwnerService,
		Bucket:       session.Bucket,
		ObjectKey:    session.ObjectKey,
		OriginalName: session.OriginalName,
		SizeBytes:    sizeBytes,
		ContentType:  session.ContentType,
		Status:       domain.FileStatusPendingScan,
		CreatedAt:    now,
	}
	if err := s.files.Create(ctx, file); err != nil {
		return nil, fmt.Errorf("persist file metadata: %w", err)
	}

	scanJob := &domain.ScanJob{
		ID:        storage.NewPublicID(),
		FileID:    fileID,
		Status:    domain.ScanJobStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.scanJobs.Create(ctx, scanJob); err != nil {
		s.logger.Error("failed to enqueue scan job after multipart completion",
			slog.String("file_id", fileID), slog.String("error", err.Error()))
	}

	if err := s.sessions.UpdateStatus(ctx, session.ID, session.TenantID, domain.MultipartStatusCompleted); err != nil {
		s.logger.Warn("failed to mark multipart session completed",
			slog.String("session_id", session.ID), slog.String("error", err.Error()))
	}

	return file, nil
}

// Abort cancels a multipart upload: aborts the S3 upload and removes the session.
func (s *Service) Abort(ctx context.Context, req AbortRequest) error {
	session, err := s.sessions.GetByID(ctx, req.SessionID, req.TenantID)
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	if session == nil {
		return ErrSessionNotFound
	}

	if err := s.store.AbortMultipartUpload(ctx, session.ObjectKey, session.UploadID); err != nil {
		return fmt.Errorf("abort s3 multipart upload: %w", err)
	}

	if err := s.sessions.Delete(ctx, session.ID, session.TenantID); err != nil {
		s.logger.Warn("failed to delete aborted multipart session",
			slog.String("session_id", session.ID), slog.String("error", err.Error()))
	}

	return nil
}

func validateInitiate(req InitiateRequest) error {
	if req.TotalParts < 1 || req.TotalParts > maxTotalParts {
		return &ErrInvalidParts{Reason: fmt.Sprintf("total_parts must be between 1 and %d", maxTotalParts)}
	}
	if req.PartSize <= 0 || req.PartSize > maxPartSize {
		return &ErrInvalidParts{Reason: fmt.Sprintf("part_size must be between 1 and %d bytes", maxPartSize)}
	}
	if int64(req.TotalParts)*req.PartSize > maxTotalSize {
		return &ErrInvalidParts{Reason: fmt.Sprintf("total declared size exceeds %d bytes", maxTotalSize)}
	}
	return nil
}

func (s *Service) abortQuietly(ctx context.Context, key, uploadID string) {
	if err := s.store.AbortMultipartUpload(ctx, key, uploadID); err != nil {
		s.logger.Error("failed to abort multipart upload during cleanup",
			slog.String("key", key), slog.String("error", err.Error()))
	}
}
