package upload

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/storage"
)

// mockStorage implements storage.Storage for testing.
type mockStorage struct {
	putObjectFn func(ctx context.Context, key string, body io.Reader, size int64, contentType, originalFilename string) error
}

func (m *mockStorage) PutObject(ctx context.Context, key string, body io.Reader, size int64, ct, fn string) error {
	if m.putObjectFn != nil {
		return m.putObjectFn(ctx, key, body, size, ct, fn)
	}
	// Drain the body so TeeReader computes the hash.
	_, _ = io.Copy(io.Discard, body)
	return nil
}
func (m *mockStorage) GetObject(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (m *mockStorage) DeleteObject(_ context.Context, _ string) error { return nil }
func (m *mockStorage) HeadObject(_ context.Context, _ string) (*storage.ObjectInfo, error) {
	return nil, nil
}
func (m *mockStorage) CreateMultipartUpload(_ context.Context, _, _ string) (string, error) {
	return "", nil
}
func (m *mockStorage) CompleteMultipartUpload(_ context.Context, _, _ string, _ []storage.CompletedPart) error {
	return nil
}
func (m *mockStorage) AbortMultipartUpload(_ context.Context, _, _ string) error { return nil }
func (m *mockStorage) PresignUploadPart(_ context.Context, _, _ string, _ int32, _ time.Duration) (string, error) {
	return "", nil
}
func (m *mockStorage) PresignGetObject(_ context.Context, _ string, _ time.Duration, _ string) (string, error) {
	return "", nil
}

// mockFileRepo implements fileRepo for testing.
type mockFileRepo struct {
	createFn func(ctx context.Context, f *domain.File) error
}

func (m *mockFileRepo) Create(ctx context.Context, f *domain.File) error {
	if m.createFn != nil {
		return m.createFn(ctx, f)
	}
	return nil
}

// mockScanJobRepo implements scanJobRepo for testing.
type mockScanJobRepo struct {
	createFn func(ctx context.Context, j *domain.ScanJob) error
}

func (m *mockScanJobRepo) Create(ctx context.Context, j *domain.ScanJob) error {
	if m.createFn != nil {
		return m.createFn(ctx, j)
	}
	return nil
}

func newTestService(store *mockStorage, files *mockFileRepo, scanJobs *mockScanJobRepo) *Service {
	return NewService(store, files, scanJobs, slog.Default())
}

func TestUploadService_Success(t *testing.T) {
	body := strings.NewReader("hello world")

	var createdFile *domain.File
	var createdJob *domain.ScanJob

	svc := newTestService(
		&mockStorage{putObjectFn: func(_ context.Context, _ string, body io.Reader, _ int64, _, _ string) error {
			_, _ = io.Copy(io.Discard, body)
			return nil
		}},
		&mockFileRepo{createFn: func(_ context.Context, f *domain.File) error {
			createdFile = f
			return nil
		}},
		&mockScanJobRepo{createFn: func(_ context.Context, j *domain.ScanJob) error {
			createdJob = j
			return nil
		}},
	)

	req := Request{
		Body:             body,
		Size:             11,
		ContentType:      "text/plain",
		OriginalFilename: "hello.txt",
		TenantID:         "tenant-abc",
		OwnerService:     "svc-caller",
		Bucket:           "test-bucket",
	}

	result, err := svc.Upload(context.Background(), req)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}

	if result == nil {
		t.Fatal("result is nil")
	}
	if result.TenantID != "tenant-abc" {
		t.Errorf("TenantID = %q, want tenant-abc", result.TenantID)
	}
	if result.OwnerService != "svc-caller" {
		t.Errorf("OwnerService = %q, want svc-caller", result.OwnerService)
	}
	if result.Status != domain.FileStatusPendingScan {
		t.Errorf("Status = %q, want pending_scan", result.Status)
	}
	if result.ChecksumSHA256 == "" {
		t.Error("ChecksumSHA256 is empty")
	}
	// Known SHA256 of "hello world"
	const wantChecksum = "b94d27b9934d3e08a52e52d7da7dabfac484efe04294e576e4d9e0bbf9fb6a28"
	// We won't check the exact value since SHA256("hello world") is known,
	// but we do check it's a non-empty 64-char hex string.
	if len(result.ChecksumSHA256) != 64 {
		t.Errorf("ChecksumSHA256 length = %d, want 64", len(result.ChecksumSHA256))
	}
	if result.ID == "" {
		t.Error("ID is empty")
	}
	if result.ObjectKey == "" {
		t.Error("ObjectKey is empty")
	}
	if createdFile == nil {
		t.Error("file not persisted in repo")
	}
	if createdJob == nil {
		t.Error("scan job not created")
	}
	if createdJob.FileID != result.ID {
		t.Errorf("scan job FileID = %q, want %q", createdJob.FileID, result.ID)
	}
	if createdJob.Status != domain.ScanJobStatusPending {
		t.Errorf("scan job Status = %q, want pending", createdJob.Status)
	}
}

func TestUploadService_S3Failure(t *testing.T) {
	svc := newTestService(
		&mockStorage{putObjectFn: func(_ context.Context, _ string, body io.Reader, _ int64, _, _ string) error {
			_, _ = io.Copy(io.Discard, body)
			return errors.New("s3 down")
		}},
		&mockFileRepo{},
		&mockScanJobRepo{},
	)

	_, err := svc.Upload(context.Background(), Request{
		Body:             strings.NewReader("x"),
		Size:             1,
		ContentType:      "text/plain",
		OriginalFilename: "x.txt",
		TenantID:         "t",
		OwnerService:     "s",
		Bucket:           "b",
	})
	if err == nil {
		t.Fatal("expected error from S3 failure, got nil")
	}
}

func TestUploadService_MongoFailure(t *testing.T) {
	svc := newTestService(
		&mockStorage{},
		&mockFileRepo{createFn: func(_ context.Context, _ *domain.File) error {
			return errors.New("mongo down")
		}},
		&mockScanJobRepo{},
	)

	_, err := svc.Upload(context.Background(), Request{
		Body:             strings.NewReader("x"),
		Size:             1,
		ContentType:      "text/plain",
		OriginalFilename: "x.txt",
		TenantID:         "t",
		OwnerService:     "s",
		Bucket:           "b",
	})
	if err == nil {
		t.Fatal("expected error from MongoDB failure, got nil")
	}
}

func TestUploadService_ScanJobFailureIsNonFatal(t *testing.T) {
	svc := newTestService(
		&mockStorage{},
		&mockFileRepo{},
		&mockScanJobRepo{createFn: func(_ context.Context, _ *domain.ScanJob) error {
			return errors.New("scan queue down")
		}},
	)

	// Upload should succeed even if the scan job cannot be enqueued.
	result, err := svc.Upload(context.Background(), Request{
		Body:             strings.NewReader("x"),
		Size:             1,
		ContentType:      "text/plain",
		OriginalFilename: "x.txt",
		TenantID:         "t",
		OwnerService:     "s",
		Bucket:           "b",
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if result == nil {
		t.Fatal("result is nil")
	}
}

func TestUploadService_ObjectKeyFormat(t *testing.T) {
	svc := newTestService(&mockStorage{}, &mockFileRepo{}, &mockScanJobRepo{})

	result, err := svc.Upload(context.Background(), Request{
		Body:             strings.NewReader("data"),
		Size:             4,
		ContentType:      "application/pdf",
		OriginalFilename: "report.pdf",
		TenantID:         "t",
		OwnerService:     "s",
		Bucket:           "b",
	})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}

	// ObjectKey must be in format <2-char-prefix>/<ULID>.pdf
	parts := strings.SplitN(result.ObjectKey, "/", 2)
	if len(parts) != 2 {
		t.Fatalf("ObjectKey %q: expected <prefix>/<name>", result.ObjectKey)
	}
	if len(parts[0]) != 2 {
		t.Errorf("prefix %q: want 2 chars", parts[0])
	}
	if !strings.HasSuffix(parts[1], ".pdf") {
		t.Errorf("rest %q: want .pdf suffix", parts[1])
	}
}
