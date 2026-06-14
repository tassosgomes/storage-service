package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/deletion"
)

// mockDeleteSvc implements deleteSvc for handler tests.
type mockDeleteSvc struct {
	deleteFn func(ctx context.Context, fileID, tenantID string) error
}

func (m *mockDeleteSvc) Delete(ctx context.Context, fileID, tenantID string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, fileID, tenantID)
	}
	return nil
}

func newDeleteHandler(svc deleteSvc) *DeleteHandler {
	return NewDeleteHandler(svc, slog.Default())
}

func serveDelete(t *testing.T, h *DeleteHandler, tenantID, sub, fileID string, scopes []string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Delete("/api/v1/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		ac := &auth.AuthContext{TenantID: tenantID, Sub: sub, Scopes: scopes}
		r = r.WithContext(auth.WithTestAuthContext(r.Context(), ac))
		h.HandleDelete(w, r)
	})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/files/"+fileID, nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func TestHandleDelete_Success(t *testing.T) {
	h := newDeleteHandler(&mockDeleteSvc{})
	rr := serveDelete(t, h, "tenant-abc", "svc", "file-123", []string{"storage:delete"})
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body: %s)", rr.Code, rr.Body.String())
	}
}

func TestHandleDelete_NoAuth(t *testing.T) {
	h := newDeleteHandler(&mockDeleteSvc{})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/files/f", nil)
	rr := httptest.NewRecorder()
	h.HandleDelete(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleDelete_MissingScope(t *testing.T) {
	h := newDeleteHandler(&mockDeleteSvc{})
	rr := serveDelete(t, h, "t", "s", "f", []string{"storage:read"})
	if rr.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rr.Code)
	}
}

func TestHandleDelete_NotFound(t *testing.T) {
	svc := &mockDeleteSvc{
		deleteFn: func(_ context.Context, _, _ string) error {
			return deletion.ErrNotFound
		},
	}
	h := newDeleteHandler(svc)
	rr := serveDelete(t, h, "t", "s", "missing", []string{"storage:delete"})
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}

func TestHandleDelete_ServiceError(t *testing.T) {
	svc := &mockDeleteSvc{
		deleteFn: func(_ context.Context, _, _ string) error {
			return errors.New("s3 error")
		},
	}
	h := newDeleteHandler(svc)
	rr := serveDelete(t, h, "t", "s", "f", []string{"storage:delete"})
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHandleDelete_TenantPropagated(t *testing.T) {
	var capturedTenantID, capturedFileID string
	svc := &mockDeleteSvc{
		deleteFn: func(_ context.Context, fileID, tenantID string) error {
			capturedFileID = fileID
			capturedTenantID = tenantID
			return nil
		},
	}
	h := newDeleteHandler(svc)
	serveDelete(t, h, "tenant-xyz", "svc", "file-abc", []string{"storage:delete"})
	if capturedTenantID != "tenant-xyz" {
		t.Errorf("TenantID = %q, want tenant-xyz", capturedTenantID)
	}
	if capturedFileID != "file-abc" {
		t.Errorf("FileID = %q, want file-abc", capturedFileID)
	}
}

func TestHandleDelete_NoBody(t *testing.T) {
	h := newDeleteHandler(&mockDeleteSvc{})
	rr := serveDelete(t, h, "t", "s", "f", []string{"storage:delete"})
	if rr.Body.Len() != 0 {
		t.Errorf("expected empty body for 204, got: %s", rr.Body.String())
	}
}
