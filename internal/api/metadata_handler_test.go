package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/metadata"
)

// mockMetadataSvc implements metadataSvc for handler tests.
type mockMetadataSvc struct {
	getByIDFn func(ctx context.Context, fileID, tenantID string) (*domain.File, error)
	listFn    func(ctx context.Context, req metadata.ListRequest) (*metadata.ListResult, error)
}

func (m *mockMetadataSvc) GetByID(ctx context.Context, fileID, tenantID string) (*domain.File, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, fileID, tenantID)
	}
	return &domain.File{
		ID:           fileID,
		TenantID:     tenantID,
		OriginalName: "file.pdf",
		Status:       domain.FileStatusClean,
		CreatedAt:    time.Now().UTC(),
	}, nil
}

func (m *mockMetadataSvc) List(ctx context.Context, req metadata.ListRequest) (*metadata.ListResult, error) {
	if m.listFn != nil {
		return m.listFn(ctx, req)
	}
	return &metadata.ListResult{
		Files:      []domain.File{{ID: "f1", TenantID: req.TenantID, CreatedAt: time.Now()}},
		NextCursor: "",
	}, nil
}

func newMetadataHandler(svc metadataSvc) *MetadataHandler {
	return NewMetadataHandler(svc, slog.Default())
}

func serveGetByID(t *testing.T, h *MetadataHandler, tenantID, fileID string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/api/v1/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		ac := &auth.AuthContext{TenantID: tenantID, Sub: "svc", Scopes: []string{"storage:read"}}
		r = r.WithContext(auth.WithTestAuthContext(r.Context(), ac))
		h.HandleGetByID(w, r)
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/"+fileID, nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func serveList(t *testing.T, h *MetadataHandler, tenantID, query string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/api/v1/files", func(w http.ResponseWriter, r *http.Request) {
		ac := &auth.AuthContext{TenantID: tenantID, Sub: "svc", Scopes: []string{"storage:read"}}
		r = r.WithContext(auth.WithTestAuthContext(r.Context(), ac))
		h.HandleList(w, r)
	})
	url := "/api/v1/files"
	if query != "" {
		url += "?" + query
	}
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

// --- HandleGetByID tests ---

func TestHandleGetByID_Success(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	rr := serveGetByID(t, h, "tenant-abc", "file-123")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rr.Code, rr.Body.String())
	}
	var resp fileResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.ID != "file-123" {
		t.Errorf("ID = %q, want file-123", resp.ID)
	}
}

func TestHandleGetByID_NoAuth(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/f", nil)
	rr := httptest.NewRecorder()
	h.HandleGetByID(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleGetByID_NotFound(t *testing.T) {
	svc := &mockMetadataSvc{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return nil, metadata.ErrNotFound
		},
	}
	h := newMetadataHandler(svc)
	rr := serveGetByID(t, h, "t", "missing")
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}

func TestHandleGetByID_ServiceError(t *testing.T) {
	svc := &mockMetadataSvc{
		getByIDFn: func(_ context.Context, _, _ string) (*domain.File, error) {
			return nil, errors.New("mongo down")
		},
	}
	h := newMetadataHandler(svc)
	rr := serveGetByID(t, h, "t", "f")
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHandleGetByID_TenantPropagated(t *testing.T) {
	var capturedTenantID string
	svc := &mockMetadataSvc{
		getByIDFn: func(_ context.Context, _, tenantID string) (*domain.File, error) {
			capturedTenantID = tenantID
			return &domain.File{ID: "f", Status: domain.FileStatusClean, CreatedAt: time.Now()}, nil
		},
	}
	h := newMetadataHandler(svc)
	serveGetByID(t, h, "tenant-xyz", "f")
	if capturedTenantID != "tenant-xyz" {
		t.Errorf("TenantID = %q, want tenant-xyz", capturedTenantID)
	}
}

func TestHandleGetByID_ResponseFormat(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	rr := serveGetByID(t, h, "t", "f")
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

// --- HandleList tests ---

func TestHandleList_Success(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	rr := serveList(t, h, "tenant-abc", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rr.Code, rr.Body.String())
	}
	var resp listResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != len(resp.Files) {
		t.Errorf("count mismatch: count=%d, len(files)=%d", resp.Count, len(resp.Files))
	}
}

func TestHandleList_NoAuth(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files", nil)
	rr := httptest.NewRecorder()
	h.HandleList(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleList_WithNextCursor(t *testing.T) {
	svc := &mockMetadataSvc{
		listFn: func(_ context.Context, _ metadata.ListRequest) (*metadata.ListResult, error) {
			return &metadata.ListResult{
				Files:      []domain.File{{ID: "f1", CreatedAt: time.Now()}, {ID: "f2", CreatedAt: time.Now()}},
				NextCursor: "f2",
			}, nil
		},
	}
	h := newMetadataHandler(svc)
	rr := serveList(t, h, "t", "limit=2")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var resp listResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.NextCursor != "f2" {
		t.Errorf("nextCursor = %q, want f2", resp.NextCursor)
	}
}

func TestHandleList_FiltersPassedToService(t *testing.T) {
	var capturedReq metadata.ListRequest
	svc := &mockMetadataSvc{
		listFn: func(_ context.Context, req metadata.ListRequest) (*metadata.ListResult, error) {
			capturedReq = req
			return &metadata.ListResult{}, nil
		},
	}
	h := newMetadataHandler(svc)
	serveList(t, h, "tenant-abc", "status=clean&limit=10&after=cursor123&from=2026-01-01T00:00:00Z&to=2026-06-01T00:00:00Z")
	if capturedReq.TenantID != "tenant-abc" {
		t.Errorf("TenantID = %q", capturedReq.TenantID)
	}
	if capturedReq.Filter.Status != "clean" {
		t.Errorf("Status = %q, want clean", capturedReq.Filter.Status)
	}
	if capturedReq.Filter.Limit != 10 {
		t.Errorf("Limit = %d, want 10", capturedReq.Filter.Limit)
	}
	if capturedReq.Filter.After != "cursor123" {
		t.Errorf("After = %q, want cursor123", capturedReq.Filter.After)
	}
	if capturedReq.Filter.From == nil {
		t.Error("From is nil, expected a time")
	}
	if capturedReq.Filter.To == nil {
		t.Error("To is nil, expected a time")
	}
}

func TestHandleList_InvalidLimit(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	rr := serveList(t, h, "t", "limit=abc")
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestHandleList_InvalidFrom(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	rr := serveList(t, h, "t", "from=not-a-date")
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestHandleList_InvalidTo(t *testing.T) {
	h := newMetadataHandler(&mockMetadataSvc{})
	rr := serveList(t, h, "t", "to=not-a-date")
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestHandleList_ServiceError(t *testing.T) {
	svc := &mockMetadataSvc{
		listFn: func(_ context.Context, _ metadata.ListRequest) (*metadata.ListResult, error) {
			return nil, errors.New("db error")
		},
	}
	h := newMetadataHandler(svc)
	rr := serveList(t, h, "t", "")
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}
