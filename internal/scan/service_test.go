package scan

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/scanner"
)

// --- fakes ---

type fakeFileRepo struct {
	getByIDInternalFn  func(ctx context.Context, id string) (*domain.File, error)
	updateScanResultFn func(ctx context.Context, id, tenantID, status, details string, scannedAt *time.Time) error
	deleteFn           func(ctx context.Context, id, tenantID string) error
}

func (f *fakeFileRepo) GetByIDInternal(ctx context.Context, id string) (*domain.File, error) {
	return f.getByIDInternalFn(ctx, id)
}
func (f *fakeFileRepo) UpdateScanResult(ctx context.Context, id, tenantID, status, details string, scannedAt *time.Time) error {
	return f.updateScanResultFn(ctx, id, tenantID, status, details, scannedAt)
}
func (f *fakeFileRepo) Delete(ctx context.Context, id, tenantID string) error {
	return f.deleteFn(ctx, id, tenantID)
}

type fakeScanJobRepo struct {
	updateStatusFn func(ctx context.Context, id, status, errMsg string, attempts int) error
}

func (f *fakeScanJobRepo) UpdateStatus(ctx context.Context, id, status, errMsg string, attempts int) error {
	return f.updateStatusFn(ctx, id, status, errMsg, attempts)
}

type fakeObjectStore struct {
	getObjectFn    func(ctx context.Context, key string) (io.ReadCloser, error)
	deleteObjectFn func(ctx context.Context, key string) error
}

func (f *fakeObjectStore) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	return f.getObjectFn(ctx, key)
}
func (f *fakeObjectStore) DeleteObject(ctx context.Context, key string) error {
	return f.deleteObjectFn(ctx, key)
}

type fakeScanner struct {
	scanFn func(ctx context.Context, r io.Reader) (scanner.ScanResult, error)
}

func (f *fakeScanner) Scan(ctx context.Context, r io.Reader) (scanner.ScanResult, error) {
	return f.scanFn(ctx, r)
}

// --- helpers ---

func testFile() *domain.File {
	return &domain.File{
		ID:        "file-001",
		TenantID:  "tenant-001",
		ObjectKey: "ab/FILE001",
	}
}

func testJob() *domain.ScanJob {
	return &domain.ScanJob{
		ID:       "job-001",
		FileID:   "file-001",
		Attempts: 0,
	}
}

func newTestService(files fileRepo, jobs scanJobRepo, store objectStore, sc scanner.Scanner) *Service {
	return NewService(files, jobs, store, sc, slog.Default())
}

// --- tests ---

func TestProcessJob_Clean(t *testing.T) {
	var updatedStatus string
	var jobStatus string

	svc := newTestService(
		&fakeFileRepo{
			getByIDInternalFn: func(_ context.Context, _ string) (*domain.File, error) {
				return testFile(), nil
			},
			updateScanResultFn: func(_ context.Context, _, _, status, _ string, scannedAt *time.Time) error {
				updatedStatus = status
				if scannedAt == nil {
					t.Error("scannedAt should be set for clean files")
				}
				return nil
			},
			deleteFn: func(_ context.Context, _, _ string) error {
				t.Error("delete should not be called for clean files")
				return nil
			},
		},
		&fakeScanJobRepo{
			updateStatusFn: func(_ context.Context, _, status, _ string, _ int) error {
				jobStatus = status
				return nil
			},
		},
		&fakeObjectStore{
			getObjectFn: func(_ context.Context, _ string) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("clean content")), nil
			},
			deleteObjectFn: func(_ context.Context, _ string) error {
				t.Error("s3 delete should not be called for clean files")
				return nil
			},
		},
		&fakeScanner{
			scanFn: func(_ context.Context, _ io.Reader) (scanner.ScanResult, error) {
				return scanner.ScanResult{IsClean: true}, nil
			},
		},
	)

	svc.ProcessJob(context.Background(), testJob())

	if updatedStatus != domain.FileStatusClean {
		t.Errorf("file status = %q, want %q", updatedStatus, domain.FileStatusClean)
	}
	if jobStatus != domain.ScanJobStatusDone {
		t.Errorf("job status = %q, want %q", jobStatus, domain.ScanJobStatusDone)
	}
}

func TestProcessJob_Infected(t *testing.T) {
	var updatedStatus string
	var deletedKey string
	var jobStatus string

	svc := newTestService(
		&fakeFileRepo{
			getByIDInternalFn: func(_ context.Context, _ string) (*domain.File, error) {
				return testFile(), nil
			},
			updateScanResultFn: func(_ context.Context, _, _, status, details string, _ *time.Time) error {
				updatedStatus = status
				if !strings.Contains(details, "Eicar-Test") {
					t.Errorf("details should contain virus name, got %q", details)
				}
				return nil
			},
			deleteFn: func(_ context.Context, _, _ string) error { return nil },
		},
		&fakeScanJobRepo{
			updateStatusFn: func(_ context.Context, _, status, _ string, _ int) error {
				jobStatus = status
				return nil
			},
		},
		&fakeObjectStore{
			getObjectFn: func(_ context.Context, _ string) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("malware")), nil
			},
			deleteObjectFn: func(_ context.Context, key string) error {
				deletedKey = key
				return nil
			},
		},
		&fakeScanner{
			scanFn: func(_ context.Context, _ io.Reader) (scanner.ScanResult, error) {
				return scanner.ScanResult{IsClean: false, VirusName: "Eicar-Test-Signature"}, nil
			},
		},
	)

	svc.ProcessJob(context.Background(), testJob())

	if updatedStatus != domain.FileStatusInfected {
		t.Errorf("file status = %q, want %q", updatedStatus, domain.FileStatusInfected)
	}
	if deletedKey != testFile().ObjectKey {
		t.Errorf("deleted key = %q, want %q", deletedKey, testFile().ObjectKey)
	}
	if jobStatus != domain.ScanJobStatusDone {
		t.Errorf("job status = %q, want %q", jobStatus, domain.ScanJobStatusDone)
	}
}

func TestProcessJob_FileNotFound(t *testing.T) {
	var jobStatus string

	svc := newTestService(
		&fakeFileRepo{
			getByIDInternalFn: func(_ context.Context, _ string) (*domain.File, error) {
				return nil, nil
			},
			updateScanResultFn: func(_ context.Context, _, _, _, _ string, _ *time.Time) error { return nil },
			deleteFn:           func(_ context.Context, _, _ string) error { return nil },
		},
		&fakeScanJobRepo{
			updateStatusFn: func(_ context.Context, _, status, _ string, _ int) error {
				jobStatus = status
				return nil
			},
		},
		&fakeObjectStore{
			getObjectFn:    func(_ context.Context, _ string) (io.ReadCloser, error) { return nil, nil },
			deleteObjectFn: func(_ context.Context, _ string) error { return nil },
		},
		&fakeScanner{
			scanFn: func(_ context.Context, _ io.Reader) (scanner.ScanResult, error) {
				return scanner.ScanResult{}, nil
			},
		},
	)

	svc.ProcessJob(context.Background(), testJob())

	if jobStatus != domain.ScanJobStatusFailed {
		t.Errorf("job status = %q, want %q", jobStatus, domain.ScanJobStatusFailed)
	}
}

func TestProcessJob_ScanError_RetryBelowMax(t *testing.T) {
	var jobStatus string

	job := testJob()
	job.Attempts = 2 // below maxAttempts(5), should retry

	svc := newTestService(
		&fakeFileRepo{
			getByIDInternalFn:  func(_ context.Context, _ string) (*domain.File, error) { return testFile(), nil },
			updateScanResultFn: func(_ context.Context, _, _, _, _ string, _ *time.Time) error { return nil },
			deleteFn:           func(_ context.Context, _, _ string) error { return nil },
		},
		&fakeScanJobRepo{
			updateStatusFn: func(_ context.Context, _, status, _ string, _ int) error {
				jobStatus = status
				return nil
			},
		},
		&fakeObjectStore{
			getObjectFn: func(_ context.Context, _ string) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("data")), nil
			},
			deleteObjectFn: func(_ context.Context, _ string) error { return nil },
		},
		&fakeScanner{
			scanFn: func(_ context.Context, _ io.Reader) (scanner.ScanResult, error) {
				return scanner.ScanResult{}, errors.New("clamd unreachable")
			},
		},
	)

	svc.ProcessJob(context.Background(), job)

	if jobStatus != domain.ScanJobStatusPending {
		t.Errorf("job status = %q, want pending (retry)", jobStatus)
	}
}

func TestProcessJob_ScanError_FailAfterMaxAttempts(t *testing.T) {
	var jobStatus string

	job := testJob()
	job.Attempts = maxAttempts - 1 // one more attempt reaches the cap

	svc := newTestService(
		&fakeFileRepo{
			getByIDInternalFn:  func(_ context.Context, _ string) (*domain.File, error) { return testFile(), nil },
			updateScanResultFn: func(_ context.Context, _, _, _, _ string, _ *time.Time) error { return nil },
			deleteFn:           func(_ context.Context, _, _ string) error { return nil },
		},
		&fakeScanJobRepo{
			updateStatusFn: func(_ context.Context, _, status, _ string, _ int) error {
				jobStatus = status
				return nil
			},
		},
		&fakeObjectStore{
			getObjectFn: func(_ context.Context, _ string) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("data")), nil
			},
			deleteObjectFn: func(_ context.Context, _ string) error { return nil },
		},
		&fakeScanner{
			scanFn: func(_ context.Context, _ io.Reader) (scanner.ScanResult, error) {
				return scanner.ScanResult{}, errors.New("clamd unreachable")
			},
		},
	)

	svc.ProcessJob(context.Background(), job)

	if jobStatus != domain.ScanJobStatusFailed {
		t.Errorf("job status = %q, want failed after max attempts", jobStatus)
	}
}
