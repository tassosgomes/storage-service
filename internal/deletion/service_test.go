package deletion

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// --- mocks ---

type mockStorageDeleter struct {
	deleteFn func(ctx context.Context, key string) error
}

func (m *mockStorageDeleter) DeleteObject(ctx context.Context, key string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, key)
	}
	return nil
}

type mockFileRepo struct {
	getByIDFn func(ctx context.Context, id, tenantID string) (*domain.File, error)
	deleteFn  func(ctx context.Context, id, tenantID string) error
}

func (m *mockFileRepo) GetByID(ctx context.Context, id, tenantID string) (*domain.File, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id, tenantID)
	}
	return nil, nil
}

func (m *mockFileRepo) Delete(ctx context.Context, id, tenantID string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, tenantID)
	}
	return nil
}

type mockScanJobRepo struct {
	getByFileIDFn func(ctx context.Context, fileID string) (*domain.ScanJob, error)
	deleteFn      func(ctx context.Context, id string) error
}

func (m *mockScanJobRepo) GetByFileID(ctx context.Context, fileID string) (*domain.ScanJob, error) {
	if m.getByFileIDFn != nil {
		return m.getByFileIDFn(ctx, fileID)
	}
	return nil, nil
}

func (m *mockScanJobRepo) Delete(ctx context.Context, id string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func cleanFile(id, tenantID, key string) *domain.File {
	return &domain.File{
		ID:        id,
		TenantID:  tenantID,
		ObjectKey: key,
		Status:    domain.FileStatusClean,
		CreatedAt: time.Now().UTC(),
	}
}

func newTestService(store storageDeleter, files fileRepo, scanJobs scanJobRepo) *Service {
	return NewService(store, files, scanJobs, slog.Default())
}

// --- Tests ---

func TestDelete_Success(t *testing.T) {
	s3DeletedKey := ""
	dbDeletedID := ""
	jobDeletedID := ""

	store := &mockStorageDeleter{
		deleteFn: func(_ context.Context, key string) error {
			s3DeletedKey = key
			return nil
		},
	}
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.File, error) {
			return cleanFile(id, "tenant-abc", "ab/file.pdf"), nil
		},
		deleteFn: func(_ context.Context, id, _ string) error {
			dbDeletedID = id
			return nil
		},
	}
	scanJobs := &mockScanJobRepo{
		getByFileIDFn: func(_ context.Context, fileID string) (*domain.ScanJob, error) {
			return &domain.ScanJob{ID: "job-1", FileID: fileID}, nil
		},
		deleteFn: func(_ context.Context, id string) error {
			jobDeletedID = id
			return nil
		},
	}

	svc := newTestService(store, files, scanJobs)
	err := svc.Delete(context.Background(), "file-1", "tenant-abc")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if s3DeletedKey != "ab/file.pdf" {
		t.Errorf("s3 key = %q, want ab/file.pdf", s3DeletedKey)
	}
	if dbDeletedID != "file-1" {
		t.Errorf("db delete id = %q, want file-1", dbDeletedID)
	}
	if jobDeletedID != "job-1" {
		t.Errorf("job delete id = %q, want job-1", jobDeletedID)
	}
}

func TestDelete_FileNotFound(t *testing.T) {
	svc := newTestService(&mockStorageDeleter{}, &mockFileRepo{}, &mockScanJobRepo{})
	err := svc.Delete(context.Background(), "missing", "tenant-abc")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestDelete_WrongTenant(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, tenantID string) (*domain.File, error) {
			if tenantID != "owner" {
				return nil, nil
			}
			return cleanFile("f", "owner", "k"), nil
		},
	}
	svc := newTestService(&mockStorageDeleter{}, files, &mockScanJobRepo{})
	err := svc.Delete(context.Background(), "f", "attacker")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for wrong tenant, got %v", err)
	}
}

func TestDelete_S3Error_MetadataUnchanged(t *testing.T) {
	dbDeleteCalled := false
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.File, error) {
			return cleanFile(id, "t", "k"), nil
		},
		deleteFn: func(_ context.Context, _, _ string) error {
			dbDeleteCalled = true
			return nil
		},
	}
	store := &mockStorageDeleter{
		deleteFn: func(_ context.Context, _ string) error {
			return errors.New("s3 error")
		},
	}
	svc := newTestService(store, files, &mockScanJobRepo{})
	err := svc.Delete(context.Background(), "f", "t")
	if err == nil {
		t.Fatal("expected error from s3 failure, got nil")
	}
	if dbDeleteCalled {
		t.Error("MongoDB delete should NOT be called when S3 delete fails")
	}
}

func TestDelete_NoScanJob_Success(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.File, error) {
			return cleanFile(id, "t", "k"), nil
		},
	}
	// scanJobs.GetByFileID returns nil (no job) — should still succeed
	svc := newTestService(&mockStorageDeleter{}, files, &mockScanJobRepo{})
	if err := svc.Delete(context.Background(), "f", "t"); err != nil {
		t.Fatalf("Delete with no scan job: %v", err)
	}
}

func TestDelete_ScanJobLookupError_NonFatal(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.File, error) {
			return cleanFile(id, "t", "k"), nil
		},
	}
	scanJobs := &mockScanJobRepo{
		getByFileIDFn: func(_ context.Context, _ string) (*domain.ScanJob, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestService(&mockStorageDeleter{}, files, scanJobs)
	// Scan job lookup error should be non-fatal
	if err := svc.Delete(context.Background(), "f", "t"); err != nil {
		t.Fatalf("Delete: scan job lookup error should be non-fatal, got: %v", err)
	}
}

func TestDelete_ScanJobDeleteError_NonFatal(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.File, error) {
			return cleanFile(id, "t", "k"), nil
		},
	}
	scanJobs := &mockScanJobRepo{
		getByFileIDFn: func(_ context.Context, fileID string) (*domain.ScanJob, error) {
			return &domain.ScanJob{ID: "job-1", FileID: fileID}, nil
		},
		deleteFn: func(_ context.Context, _ string) error {
			return errors.New("delete failed")
		},
	}
	svc := newTestService(&mockStorageDeleter{}, files, scanJobs)
	if err := svc.Delete(context.Background(), "f", "t"); err != nil {
		t.Fatalf("Delete: scan job delete error should be non-fatal, got: %v", err)
	}
}

func TestDelete_MetadataDeleteError(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, _ string) (*domain.File, error) {
			return cleanFile(id, "t", "k"), nil
		},
		deleteFn: func(_ context.Context, _, _ string) error {
			return errors.New("mongo down")
		},
	}
	svc := newTestService(&mockStorageDeleter{}, files, &mockScanJobRepo{})
	if err := svc.Delete(context.Background(), "f", "t"); err == nil {
		t.Fatal("expected error from metadata delete failure, got nil")
	}
}

func TestDelete_GetByIDError(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return nil, errors.New("mongo down")
		},
	}
	svc := newTestService(&mockStorageDeleter{}, files, &mockScanJobRepo{})
	if err := svc.Delete(context.Background(), "f", "t"); err == nil {
		t.Fatal("expected error from GetByID failure, got nil")
	}
}
