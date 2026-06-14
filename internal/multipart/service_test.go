package multipart

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/storage"
)

// --- mocks ---

type mockStorage struct {
	createFn   func(ctx context.Context, key, contentType string) (string, error)
	completeFn func(ctx context.Context, key, uploadID string, parts []storage.CompletedPart) error
	abortFn    func(ctx context.Context, key, uploadID string) error
	presignFn  func(ctx context.Context, key, uploadID string, partNumber int32, expiry time.Duration) (string, error)
	headFn     func(ctx context.Context, key string) (*storage.ObjectInfo, error)
}

func (m *mockStorage) CreateMultipartUpload(ctx context.Context, key, contentType string) (string, error) {
	if m.createFn != nil {
		return m.createFn(ctx, key, contentType)
	}
	return "upload-id-123", nil
}

func (m *mockStorage) CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []storage.CompletedPart) error {
	if m.completeFn != nil {
		return m.completeFn(ctx, key, uploadID, parts)
	}
	return nil
}

func (m *mockStorage) AbortMultipartUpload(ctx context.Context, key, uploadID string) error {
	if m.abortFn != nil {
		return m.abortFn(ctx, key, uploadID)
	}
	return nil
}

func (m *mockStorage) PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expiry time.Duration) (string, error) {
	if m.presignFn != nil {
		return m.presignFn(ctx, key, uploadID, partNumber, expiry)
	}
	return "https://s3.example.com/presign?part=" + string(rune('0'+partNumber)), nil
}

func (m *mockStorage) HeadObject(ctx context.Context, key string) (*storage.ObjectInfo, error) {
	if m.headFn != nil {
		return m.headFn(ctx, key)
	}
	return &storage.ObjectInfo{Size: 1024, ContentType: "application/octet-stream", ETag: "etag"}, nil
}

type mockSessionRepo struct {
	createFn       func(ctx context.Context, s *domain.MultipartSession) error
	getByIDFn      func(ctx context.Context, id, tenantID string) (*domain.MultipartSession, error)
	updateStatusFn func(ctx context.Context, id, tenantID, status string) error
	deleteFn       func(ctx context.Context, id, tenantID string) error
}

func (m *mockSessionRepo) Create(ctx context.Context, s *domain.MultipartSession) error {
	if m.createFn != nil {
		return m.createFn(ctx, s)
	}
	return nil
}

func (m *mockSessionRepo) GetByID(ctx context.Context, id, tenantID string) (*domain.MultipartSession, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id, tenantID)
	}
	return nil, nil
}

func (m *mockSessionRepo) UpdateStatus(ctx context.Context, id, tenantID, status string) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(ctx, id, tenantID, status)
	}
	return nil
}

func (m *mockSessionRepo) Delete(ctx context.Context, id, tenantID string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, tenantID)
	}
	return nil
}

type mockFileRepo struct {
	createFn func(ctx context.Context, f *domain.File) error
}

func (m *mockFileRepo) Create(ctx context.Context, f *domain.File) error {
	if m.createFn != nil {
		return m.createFn(ctx, f)
	}
	return nil
}

type mockScanJobRepo struct {
	createFn func(ctx context.Context, j *domain.ScanJob) error
}

func (m *mockScanJobRepo) Create(ctx context.Context, j *domain.ScanJob) error {
	if m.createFn != nil {
		return m.createFn(ctx, j)
	}
	return nil
}

func newTestService(store multipartStorage, sessions sessionRepo, files fileRepo, scanJobs scanJobRepo) *Service {
	return NewService(store, sessions, files, scanJobs, slog.Default())
}

func validInitiateReq() InitiateRequest {
	return InitiateRequest{
		OriginalFilename: "big-file.pdf",
		ContentType:      "application/pdf",
		TenantID:         "tenant-abc",
		OwnerService:     "svc-cobranca",
		Bucket:           "uploads",
		TotalParts:       3,
		PartSize:         10 << 20, // 10 MB
	}
}

func startedSession(id, tenantID string) *domain.MultipartSession {
	return &domain.MultipartSession{
		ID:           id,
		UploadID:     "s3-upload-id",
		TenantID:     tenantID,
		OwnerService: "svc-cobranca",
		Bucket:       "uploads",
		ObjectKey:    "ab/ABCDEF.pdf",
		ContentType:  "application/pdf",
		OriginalName: "big-file.pdf",
		TotalParts:   3,
		Status:       domain.MultipartStatusStarted,
		CreatedAt:    time.Now().UTC(),
		ExpiresAt:    time.Now().UTC().Add(7 * 24 * time.Hour),
	}
}

// --- Initiate tests ---

func TestInitiate_Success(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	resp, err := svc.Initiate(context.Background(), validInitiateReq())
	if err != nil {
		t.Fatalf("Initiate: %v", err)
	}
	if resp.SessionID == "" {
		t.Error("SessionID is empty")
	}
	if resp.UploadID != "upload-id-123" {
		t.Errorf("UploadID = %q, want upload-id-123", resp.UploadID)
	}
	if len(resp.PresignedURLs) != 3 {
		t.Errorf("len(PresignedURLs) = %d, want 3", len(resp.PresignedURLs))
	}
	if resp.ExpiresAt.IsZero() {
		t.Error("ExpiresAt is zero")
	}
}

func TestInitiate_InvalidTotalParts_Zero(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	req := validInitiateReq()
	req.TotalParts = 0
	_, err := svc.Initiate(context.Background(), req)
	var e *ErrInvalidParts
	if !errors.As(err, &e) {
		t.Errorf("expected *ErrInvalidParts, got %T: %v", err, err)
	}
}

func TestInitiate_InvalidPartSize_Zero(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	req := validInitiateReq()
	req.PartSize = 0
	_, err := svc.Initiate(context.Background(), req)
	var e *ErrInvalidParts
	if !errors.As(err, &e) {
		t.Errorf("expected *ErrInvalidParts, got %T: %v", err, err)
	}
}

func TestInitiate_InvalidPartSize_TooLarge(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	req := validInitiateReq()
	req.PartSize = maxPartSize + 1
	_, err := svc.Initiate(context.Background(), req)
	var e *ErrInvalidParts
	if !errors.As(err, &e) {
		t.Errorf("expected *ErrInvalidParts, got %T: %v", err, err)
	}
}

func TestInitiate_TotalSizeExceedsMax(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	req := validInitiateReq()
	req.TotalParts = 100
	req.PartSize = maxPartSize // 100 * 16MB = 1600MB > 1GB
	_, err := svc.Initiate(context.Background(), req)
	var e *ErrInvalidParts
	if !errors.As(err, &e) {
		t.Errorf("expected *ErrInvalidParts for total > 1GB, got %T: %v", err, err)
	}
}

func TestInitiate_CreateS3Error(t *testing.T) {
	store := &mockStorage{
		createFn: func(_ context.Context, _, _ string) (string, error) {
			return "", errors.New("s3 unavailable")
		},
	}
	svc := newTestService(store, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	_, err := svc.Initiate(context.Background(), validInitiateReq())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestInitiate_PresignError_AbortsS3(t *testing.T) {
	abortCalled := false
	store := &mockStorage{
		presignFn: func(_ context.Context, _, _ string, partNumber int32, _ time.Duration) (string, error) {
			if partNumber == 2 {
				return "", errors.New("presign failed")
			}
			return "https://url", nil
		},
		abortFn: func(_ context.Context, _, _ string) error {
			abortCalled = true
			return nil
		},
	}
	svc := newTestService(store, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	_, err := svc.Initiate(context.Background(), validInitiateReq())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !abortCalled {
		t.Error("AbortMultipartUpload should have been called after presign failure")
	}
}

func TestInitiate_SessionCreateError_AbortsS3(t *testing.T) {
	abortCalled := false
	store := &mockStorage{
		abortFn: func(_ context.Context, _, _ string) error {
			abortCalled = true
			return nil
		},
	}
	sessions := &mockSessionRepo{
		createFn: func(_ context.Context, _ *domain.MultipartSession) error {
			return errors.New("mongodb down")
		},
	}
	svc := newTestService(store, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	_, err := svc.Initiate(context.Background(), validInitiateReq())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !abortCalled {
		t.Error("AbortMultipartUpload should have been called after session persist failure")
	}
}

func TestInitiate_SessionFieldsCorrect(t *testing.T) {
	var capturedSession *domain.MultipartSession
	sessions := &mockSessionRepo{
		createFn: func(_ context.Context, s *domain.MultipartSession) error {
			capturedSession = s
			return nil
		},
	}
	svc := newTestService(&mockStorage{}, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	req := validInitiateReq()
	_, err := svc.Initiate(context.Background(), req)
	if err != nil {
		t.Fatalf("Initiate: %v", err)
	}
	if capturedSession.TenantID != req.TenantID {
		t.Errorf("TenantID = %q, want %q", capturedSession.TenantID, req.TenantID)
	}
	if capturedSession.Status != domain.MultipartStatusStarted {
		t.Errorf("Status = %q, want started", capturedSession.Status)
	}
	if capturedSession.TotalParts != req.TotalParts {
		t.Errorf("TotalParts = %d, want %d", capturedSession.TotalParts, req.TotalParts)
	}
	if time.Until(capturedSession.ExpiresAt) < 6*24*time.Hour {
		t.Error("ExpiresAt is too soon (< 6 days)")
	}
}

// --- Complete tests ---

func TestComplete_Success(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "tenant-abc"), nil
		},
	}
	var createdFile *domain.File
	files := &mockFileRepo{
		createFn: func(_ context.Context, f *domain.File) error {
			createdFile = f
			return nil
		},
	}
	svc := newTestService(&mockStorage{}, sessions, files, &mockScanJobRepo{})
	parts := []storage.CompletedPart{{PartNumber: 1, ETag: "etag1"}, {PartNumber: 2, ETag: "etag2"}}
	file, err := svc.Complete(context.Background(), CompleteRequest{
		SessionID: "session-1",
		TenantID:  "tenant-abc",
		Parts:     parts,
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if file == nil {
		t.Fatal("file is nil")
	}
	if file.Status != domain.FileStatusPendingScan {
		t.Errorf("Status = %q, want pending_scan", file.Status)
	}
	if createdFile == nil {
		t.Error("file was not persisted")
	}
	if file.SizeBytes != 1024 {
		t.Errorf("SizeBytes = %d, want 1024 (from HeadObject)", file.SizeBytes)
	}
}

func TestComplete_SessionNotFound(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	_, err := svc.Complete(context.Background(), CompleteRequest{
		SessionID: "missing",
		TenantID:  "tenant-abc",
	})
	if !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestComplete_WrongTenant(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, _, tenantID string) (*domain.MultipartSession, error) {
			if tenantID != "owner-tenant" {
				return nil, nil
			}
			return startedSession("s", "owner-tenant"), nil
		},
	}
	svc := newTestService(&mockStorage{}, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	_, err := svc.Complete(context.Background(), CompleteRequest{
		SessionID: "s",
		TenantID:  "attacker",
	})
	if !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound for wrong tenant, got %v", err)
	}
}

func TestComplete_S3CompleteError(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
	}
	store := &mockStorage{
		completeFn: func(_ context.Context, _, _ string, _ []storage.CompletedPart) error {
			return errors.New("s3 error")
		},
	}
	svc := newTestService(store, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	_, err := svc.Complete(context.Background(), CompleteRequest{SessionID: "s", TenantID: "t"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestComplete_HeadObjectError_NonFatal(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
	}
	store := &mockStorage{
		headFn: func(_ context.Context, _ string) (*storage.ObjectInfo, error) {
			return nil, errors.New("head failed")
		},
	}
	svc := newTestService(store, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	file, err := svc.Complete(context.Background(), CompleteRequest{SessionID: "s", TenantID: "t"})
	if err != nil {
		t.Fatalf("expected success despite HeadObject error, got: %v", err)
	}
	if file.SizeBytes != 0 {
		t.Errorf("SizeBytes = %d, want 0 when head fails", file.SizeBytes)
	}
}

func TestComplete_ScanJobError_NonFatal(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
	}
	scanJobs := &mockScanJobRepo{
		createFn: func(_ context.Context, _ *domain.ScanJob) error {
			return errors.New("mongo down")
		},
	}
	svc := newTestService(&mockStorage{}, sessions, &mockFileRepo{}, scanJobs)
	file, err := svc.Complete(context.Background(), CompleteRequest{SessionID: "s", TenantID: "t"})
	if err != nil {
		t.Fatalf("scan job error should be non-fatal: %v", err)
	}
	if file == nil {
		t.Error("file should not be nil despite scan job error")
	}
}

func TestComplete_SessionUpdateError_NonFatal(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
		updateStatusFn: func(_ context.Context, _, _, _ string) error {
			return errors.New("update failed")
		},
	}
	svc := newTestService(&mockStorage{}, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	file, err := svc.Complete(context.Background(), CompleteRequest{SessionID: "s", TenantID: "t"})
	if err != nil {
		t.Fatalf("session update error should be non-fatal: %v", err)
	}
	if file == nil {
		t.Error("file should not be nil despite session update error")
	}
}

// --- Abort tests ---

func TestAbort_Success(t *testing.T) {
	abortCalled := false
	deleteCalled := false
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
		deleteFn: func(_ context.Context, _, _ string) error {
			deleteCalled = true
			return nil
		},
	}
	store := &mockStorage{
		abortFn: func(_ context.Context, _, _ string) error {
			abortCalled = true
			return nil
		},
	}
	svc := newTestService(store, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	err := svc.Abort(context.Background(), AbortRequest{SessionID: "s", TenantID: "t"})
	if err != nil {
		t.Fatalf("Abort: %v", err)
	}
	if !abortCalled {
		t.Error("AbortMultipartUpload should have been called")
	}
	if !deleteCalled {
		t.Error("session Delete should have been called")
	}
}

func TestAbort_SessionNotFound(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockSessionRepo{}, &mockFileRepo{}, &mockScanJobRepo{})
	err := svc.Abort(context.Background(), AbortRequest{SessionID: "missing", TenantID: "t"})
	if !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestAbort_WrongTenant(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, _, tenantID string) (*domain.MultipartSession, error) {
			if tenantID != "owner" {
				return nil, nil
			}
			return startedSession("s", "owner"), nil
		},
	}
	svc := newTestService(&mockStorage{}, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	err := svc.Abort(context.Background(), AbortRequest{SessionID: "s", TenantID: "attacker"})
	if !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound for wrong tenant, got %v", err)
	}
}

func TestAbort_S3Error(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
	}
	store := &mockStorage{
		abortFn: func(_ context.Context, _, _ string) error {
			return errors.New("s3 abort failed")
		},
	}
	svc := newTestService(store, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	err := svc.Abort(context.Background(), AbortRequest{SessionID: "s", TenantID: "t"})
	if err == nil {
		t.Fatal("expected error from S3 abort failure, got nil")
	}
}

func TestAbort_DeleteError_NonFatal(t *testing.T) {
	sessions := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.MultipartSession, error) {
			return startedSession(id, "t"), nil
		},
		deleteFn: func(_ context.Context, _, _ string) error {
			return errors.New("delete failed")
		},
	}
	svc := newTestService(&mockStorage{}, sessions, &mockFileRepo{}, &mockScanJobRepo{})
	err := svc.Abort(context.Background(), AbortRequest{SessionID: "s", TenantID: "t"})
	if err != nil {
		t.Fatalf("session delete error should be non-fatal: %v", err)
	}
}

// --- Validate tests ---

func TestValidateInitiate_ExactlyAtLimits(t *testing.T) {
	req := InitiateRequest{TotalParts: 1, PartSize: 1}
	if err := validateInitiate(req); err != nil {
		t.Errorf("minimum valid request rejected: %v", err)
	}
	req = InitiateRequest{TotalParts: maxTotalParts, PartSize: 1}
	if err := validateInitiate(req); err != nil {
		t.Errorf("max parts with 1-byte size rejected: %v", err)
	}
	req = InitiateRequest{TotalParts: 1, PartSize: maxPartSize}
	if err := validateInitiate(req); err != nil {
		t.Errorf("1 part at max size rejected: %v", err)
	}
}
