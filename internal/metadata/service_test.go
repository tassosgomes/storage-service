package metadata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// --- mocks ---

type mockFileRepo struct {
	getByIDFn      func(ctx context.Context, id, tenantID string) (*domain.File, error)
	listByFilterFn func(ctx context.Context, tenantID string, filter domain.FileListFilter) ([]domain.File, error)
}

func (m *mockFileRepo) GetByID(ctx context.Context, id, tenantID string) (*domain.File, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id, tenantID)
	}
	return nil, nil
}

func (m *mockFileRepo) ListByFilter(ctx context.Context, tenantID string, filter domain.FileListFilter) ([]domain.File, error) {
	if m.listByFilterFn != nil {
		return m.listByFilterFn(ctx, tenantID, filter)
	}
	return nil, nil
}

func makeFile(id, tenantID string) *domain.File {
	return &domain.File{
		ID:           id,
		TenantID:     tenantID,
		OriginalName: id + ".pdf",
		Status:       domain.FileStatusClean,
		CreatedAt:    time.Now().UTC(),
	}
}

func makeFiles(tenantID string, ids ...string) []domain.File {
	files := make([]domain.File, len(ids))
	for i, id := range ids {
		files[i] = *makeFile(id, tenantID)
	}
	return files
}

// --- GetByID tests ---

func TestGetByID_Found(t *testing.T) {
	repo := &mockFileRepo{
		getByIDFn: func(_ context.Context, id, tenantID string) (*domain.File, error) {
			if id == "file-1" && tenantID == "tenant-abc" {
				return makeFile("file-1", "tenant-abc"), nil
			}
			return nil, nil
		},
	}
	svc := NewService(repo)
	file, err := svc.GetByID(context.Background(), "file-1", "tenant-abc")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if file.ID != "file-1" {
		t.Errorf("ID = %q, want file-1", file.ID)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	svc := NewService(&mockFileRepo{})
	_, err := svc.GetByID(context.Background(), "missing", "t")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestGetByID_WrongTenant(t *testing.T) {
	repo := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, tenantID string) (*domain.File, error) {
			if tenantID != "owner" {
				return nil, nil
			}
			return makeFile("f", "owner"), nil
		},
	}
	svc := NewService(repo)
	_, err := svc.GetByID(context.Background(), "f", "attacker")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for wrong tenant, got %v", err)
	}
}

func TestGetByID_RepoError(t *testing.T) {
	repo := &mockFileRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return nil, errors.New("mongo down")
		},
	}
	svc := NewService(repo)
	_, err := svc.GetByID(context.Background(), "f", "t")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- List tests ---

func TestList_Success(t *testing.T) {
	repo := &mockFileRepo{
		listByFilterFn: func(_ context.Context, tenantID string, _ domain.FileListFilter) ([]domain.File, error) {
			return makeFiles(tenantID, "f1", "f2", "f3"), nil
		},
	}
	svc := NewService(repo)
	result, err := svc.List(context.Background(), ListRequest{TenantID: "t", Filter: domain.FileListFilter{Limit: 10}})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(result.Files) != 3 {
		t.Errorf("len(Files) = %d, want 3", len(result.Files))
	}
	if result.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty (no next page)", result.NextCursor)
	}
}

func TestList_DefaultLimit(t *testing.T) {
	var capturedFilter domain.FileListFilter
	repo := &mockFileRepo{
		listByFilterFn: func(_ context.Context, _ string, f domain.FileListFilter) ([]domain.File, error) {
			capturedFilter = f
			return nil, nil
		},
	}
	svc := NewService(repo)
	_, _ = svc.List(context.Background(), ListRequest{TenantID: "t"})
	if capturedFilter.Limit != defaultLimit+1 {
		t.Errorf("filter limit = %d, want %d (default+1)", capturedFilter.Limit, defaultLimit+1)
	}
}

func TestList_MaxLimitEnforced(t *testing.T) {
	var capturedFilter domain.FileListFilter
	repo := &mockFileRepo{
		listByFilterFn: func(_ context.Context, _ string, f domain.FileListFilter) ([]domain.File, error) {
			capturedFilter = f
			return nil, nil
		},
	}
	svc := NewService(repo)
	_, _ = svc.List(context.Background(), ListRequest{TenantID: "t", Filter: domain.FileListFilter{Limit: 9999}})
	if capturedFilter.Limit != maxLimit+1 {
		t.Errorf("filter limit = %d, want %d (max+1)", capturedFilter.Limit, maxLimit+1)
	}
}

func TestList_NextCursor(t *testing.T) {
	// Return limit+1 items to trigger next cursor
	ids := []string{"f1", "f2", "f3", "f4", "f5", "f6"}
	repo := &mockFileRepo{
		listByFilterFn: func(_ context.Context, tenantID string, _ domain.FileListFilter) ([]domain.File, error) {
			return makeFiles(tenantID, ids...), nil
		},
	}
	svc := NewService(repo)
	result, err := svc.List(context.Background(), ListRequest{TenantID: "t", Filter: domain.FileListFilter{Limit: 5}})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(result.Files) != 5 {
		t.Errorf("len(Files) = %d, want 5", len(result.Files))
	}
	if result.NextCursor == "" {
		t.Error("NextCursor should be set when more items exist")
	}
	if result.NextCursor != "f5" {
		t.Errorf("NextCursor = %q, want f5 (last item returned)", result.NextCursor)
	}
}

func TestList_FilterPropagated(t *testing.T) {
	from := time.Now().Add(-24 * time.Hour)
	to := time.Now()
	var capturedFilter domain.FileListFilter
	repo := &mockFileRepo{
		listByFilterFn: func(_ context.Context, _ string, f domain.FileListFilter) ([]domain.File, error) {
			capturedFilter = f
			return nil, nil
		},
	}
	svc := NewService(repo)
	_, _ = svc.List(context.Background(), ListRequest{
		TenantID: "t",
		Filter: domain.FileListFilter{
			Status: domain.FileStatusClean,
			From:   &from,
			To:     &to,
			After:  "cursor-id",
			Limit:  10,
		},
	})
	if capturedFilter.Status != domain.FileStatusClean {
		t.Errorf("Status = %q, want clean", capturedFilter.Status)
	}
	if capturedFilter.From != &from {
		t.Error("From not propagated")
	}
	if capturedFilter.To != &to {
		t.Error("To not propagated")
	}
	if capturedFilter.After != "cursor-id" {
		t.Errorf("After = %q, want cursor-id", capturedFilter.After)
	}
}

func TestList_RepoError(t *testing.T) {
	repo := &mockFileRepo{
		listByFilterFn: func(_ context.Context, _ string, _ domain.FileListFilter) ([]domain.File, error) {
			return nil, errors.New("db error")
		},
	}
	svc := NewService(repo)
	_, err := svc.List(context.Background(), ListRequest{TenantID: "t"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestList_EmptyResult(t *testing.T) {
	svc := NewService(&mockFileRepo{})
	result, err := svc.List(context.Background(), ListRequest{TenantID: "t"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if result.Files != nil && len(result.Files) != 0 {
		t.Errorf("Files = %v, want nil or empty", result.Files)
	}
	if result.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", result.NextCursor)
	}
}
