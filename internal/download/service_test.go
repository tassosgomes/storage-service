package download

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// mockFileRepo implements fileRepo for testing.
type mockFileRepo struct {
	getByIDFn func(ctx context.Context, id, tenantID string) (*domain.File, error)
}

func (m *mockFileRepo) GetByID(ctx context.Context, id, tenantID string) (*domain.File, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id, tenantID)
	}
	return nil, nil
}

// mockStorage implements storagePresigner for testing.
type mockStorage struct {
	presignFn func(ctx context.Context, key string, expiry time.Duration, disposition string) (string, error)
}

func (m *mockStorage) PresignGetObject(ctx context.Context, key string, expiry time.Duration, disposition string) (string, error) {
	if m.presignFn != nil {
		return m.presignFn(ctx, key, expiry, disposition)
	}
	return "https://s3.example.com/presigned", nil
}

func cleanFile(id, tenantID, key, name string) *domain.File {
	return &domain.File{
		ID:           id,
		TenantID:     tenantID,
		ObjectKey:    key,
		OriginalName: name,
		Status:       domain.FileStatusClean,
		CreatedAt:    time.Now().UTC(),
	}
}

func TestService_Download_Clean(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, tenantID string) (*domain.File, error) {
			if id != "file-1" || tenantID != "tenant-abc" {
				return nil, nil
			}
			return cleanFile("file-1", "tenant-abc", "ab/ABC.pdf", "report.pdf"), nil
		},
	}
	store := &mockStorage{
		presignFn: func(_ context.Context, key string, expiry time.Duration, disposition string) (string, error) {
			if key != "ab/ABC.pdf" {
				return "", errors.New("wrong key")
			}
			if expiry != 15*time.Minute {
				return "", errors.New("wrong TTL")
			}
			if disposition == "" {
				return "", errors.New("empty disposition")
			}
			return "https://s3.example.com/signed", nil
		},
	}

	svc := NewService(files, store)
	resp, err := svc.Download(context.Background(), Request{
		FileID:   "file-1",
		TenantID: "tenant-abc",
	})
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if resp.DownloadURL != "https://s3.example.com/signed" {
		t.Errorf("URL = %q", resp.DownloadURL)
	}
	if resp.ExpiresAt.IsZero() {
		t.Error("ExpiresAt is zero")
	}
	if time.Until(resp.ExpiresAt) > 15*time.Minute+time.Second {
		t.Error("ExpiresAt too far in the future")
	}
}

func TestService_Download_CustomTTL(t *testing.T) {
	var capturedExpiry time.Duration
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return cleanFile("f", "t", "k/K.pdf", "f.pdf"), nil
		},
	}
	store := &mockStorage{
		presignFn: func(_ context.Context, _ string, expiry time.Duration, _ string) (string, error) {
			capturedExpiry = expiry
			return "https://url", nil
		},
	}

	svc := NewService(files, store)
	_, err := svc.Download(context.Background(), Request{
		FileID:   "f",
		TenantID: "t",
		TTL:      30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if capturedExpiry != 30*time.Minute {
		t.Errorf("TTL = %v, want 30m", capturedExpiry)
	}
}

func TestService_Download_NotFound(t *testing.T) {
	svc := NewService(&mockFileRepo{}, &mockStorage{})
	_, err := svc.Download(context.Background(), Request{FileID: "missing", TenantID: "t"})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestService_Download_WrongTenant(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, tenantID string) (*domain.File, error) {
			if tenantID != "owner-tenant" {
				return nil, nil // not found for other tenants
			}
			return cleanFile("f", "owner-tenant", "k/K.pdf", "f.pdf"), nil
		},
	}
	svc := NewService(files, &mockStorage{})
	_, err := svc.Download(context.Background(), Request{FileID: "f", TenantID: "attacker-tenant"})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for wrong tenant, got %v", err)
	}
}

func TestService_Download_PendingScan(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			f := cleanFile("f", "t", "k", "f.pdf")
			f.Status = domain.FileStatusPendingScan
			return f, nil
		},
	}
	svc := NewService(files, &mockStorage{})
	_, err := svc.Download(context.Background(), Request{FileID: "f", TenantID: "t"})
	var statusErr *ErrNotClean
	if !errors.As(err, &statusErr) {
		t.Fatalf("expected *ErrNotClean, got %T: %v", err, err)
	}
	if statusErr.Status != domain.FileStatusPendingScan {
		t.Errorf("Status = %q, want pending_scan", statusErr.Status)
	}
}

func TestService_Download_Infected(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			f := cleanFile("f", "t", "k", "f.pdf")
			f.Status = domain.FileStatusInfected
			return f, nil
		},
	}
	svc := NewService(files, &mockStorage{})
	_, err := svc.Download(context.Background(), Request{FileID: "f", TenantID: "t"})
	var statusErr *ErrNotClean
	if !errors.As(err, &statusErr) {
		t.Fatalf("expected *ErrNotClean, got %T: %v", err, err)
	}
}

func TestService_Download_Deleted(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			f := cleanFile("f", "t", "k", "f.pdf")
			f.Status = domain.FileStatusDeleted
			return f, nil
		},
	}
	svc := NewService(files, &mockStorage{})
	_, err := svc.Download(context.Background(), Request{FileID: "f", TenantID: "t"})
	var statusErr *ErrNotClean
	if !errors.As(err, &statusErr) {
		t.Fatalf("expected *ErrNotClean, got %T: %v", err, err)
	}
}

func TestService_Download_PresignError(t *testing.T) {
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return cleanFile("f", "t", "k/K.pdf", "f.pdf"), nil
		},
	}
	store := &mockStorage{
		presignFn: func(_ context.Context, _ string, _ time.Duration, _ string) (string, error) {
			return "", errors.New("s3 presign failed")
		},
	}
	svc := NewService(files, store)
	_, err := svc.Download(context.Background(), Request{FileID: "f", TenantID: "t"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestService_Download_DefaultTTL(t *testing.T) {
	var capturedExpiry time.Duration
	files := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return cleanFile("f", "t", "k/K.pdf", "f.pdf"), nil
		},
	}
	store := &mockStorage{
		presignFn: func(_ context.Context, _ string, expiry time.Duration, _ string) (string, error) {
			capturedExpiry = expiry
			return "https://url", nil
		},
	}
	svc := NewService(files, store)
	_, _ = svc.Download(context.Background(), Request{FileID: "f", TenantID: "t"})
	if capturedExpiry != defaultTTL {
		t.Errorf("default TTL = %v, want %v", capturedExpiry, defaultTTL)
	}
}

func TestBuildContentDisposition(t *testing.T) {
	tests := []struct {
		filename string
		wantSub  string
	}{
		{"report.pdf", `filename="report.pdf"`},
		{`file"with"quotes.pdf`, `filename="file\"with\"quotes.pdf"`},
		{"file\r\ninjection.pdf", `filename="fileinjection.pdf"`},
	}
	for _, tc := range tests {
		t.Run(tc.filename, func(t *testing.T) {
			got := buildContentDisposition(tc.filename)
			if len(got) == 0 {
				t.Fatal("empty disposition")
			}
			// Should start with attachment;
			if got[:11] != "attachment;" {
				t.Errorf("disposition = %q: missing attachment", got)
			}
			// Should contain the expected filename part
			if !contains(got, tc.wantSub) {
				t.Errorf("disposition = %q: missing %q", got, tc.wantSub)
			}
		})
	}
}

func contains(s, sub string) bool {
	return len(sub) <= len(s) && func() bool {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}()
}
