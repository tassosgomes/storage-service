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
	"github.com/tasso-gomes/storage-service/internal/download"
)

// mockDownloadSvc implements downloadSvc for handler tests.
type mockDownloadSvc struct {
	downloadFn func(ctx context.Context, req download.Request) (*download.Response, error)
}

func (m *mockDownloadSvc) Download(ctx context.Context, req download.Request) (*download.Response, error) {
	if m.downloadFn != nil {
		return m.downloadFn(ctx, req)
	}
	return &download.Response{
		DownloadURL: "https://s3.example.com/presigned",
		ExpiresAt:   time.Now().Add(15 * time.Minute),
	}, nil
}

func newDownloadHandler(svc downloadSvc) *DownloadHandler {
	return NewDownloadHandler(svc, slog.Default())
}

// serveDownload sends a request to the download handler via chi router (needed for URL params).
func serveDownload(t *testing.T, h *DownloadHandler, tenantID, sub, fileID string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/api/v1/files/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		ac := &auth.AuthContext{TenantID: tenantID, Sub: sub, Scopes: []string{"storage:read"}}
		r = r.WithContext(auth.WithTestAuthContext(r.Context(), ac))
		h.HandleDownload(w, r)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/"+fileID+"/download", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func TestDownloadHandler_Success(t *testing.T) {
	svc := &mockDownloadSvc{}
	h := newDownloadHandler(svc)
	rr := serveDownload(t, h, "tenant-abc", "svc-caller", "file-123")

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rr.Code, rr.Body.String())
	}

	var resp downloadResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.DownloadURL == "" {
		t.Error("downloadUrl is empty")
	}
	if resp.ExpiresAt.IsZero() {
		t.Error("expiresAt is zero")
	}
}

func TestDownloadHandler_TenantPropagated(t *testing.T) {
	var capturedReq download.Request
	svc := &mockDownloadSvc{
		downloadFn: func(_ context.Context, req download.Request) (*download.Response, error) {
			capturedReq = req
			return &download.Response{DownloadURL: "https://url", ExpiresAt: time.Now()}, nil
		},
	}
	h := newDownloadHandler(svc)
	serveDownload(t, h, "tenant-xyz", "svc-caller", "file-abc")

	if capturedReq.TenantID != "tenant-xyz" {
		t.Errorf("TenantID = %q, want tenant-xyz", capturedReq.TenantID)
	}
	if capturedReq.FileID != "file-abc" {
		t.Errorf("FileID = %q, want file-abc", capturedReq.FileID)
	}
}

func TestDownloadHandler_NoAuthContext(t *testing.T) {
	h := newDownloadHandler(&mockDownloadSvc{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/f/download", nil)
	rr := httptest.NewRecorder()
	h.HandleDownload(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestDownloadHandler_NotFound(t *testing.T) {
	svc := &mockDownloadSvc{
		downloadFn: func(_ context.Context, _ download.Request) (*download.Response, error) {
			return nil, download.ErrNotFound
		},
	}
	h := newDownloadHandler(svc)
	rr := serveDownload(t, h, "t", "s", "missing-file")
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}

func TestDownloadHandler_PendingScan(t *testing.T) {
	svc := &mockDownloadSvc{
		downloadFn: func(_ context.Context, _ download.Request) (*download.Response, error) {
			return nil, &download.ErrNotClean{Status: "pending_scan"}
		},
	}
	h := newDownloadHandler(svc)
	rr := serveDownload(t, h, "t", "s", "file-pending")
	if rr.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rr.Code)
	}
}

func TestDownloadHandler_InternalError(t *testing.T) {
	svc := &mockDownloadSvc{
		downloadFn: func(_ context.Context, _ download.Request) (*download.Response, error) {
			return nil, errors.New("s3 down")
		},
	}
	h := newDownloadHandler(svc)
	rr := serveDownload(t, h, "t", "s", "file-id")
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestDownloadHandler_ResponseFormat(t *testing.T) {
	svc := &mockDownloadSvc{}
	h := newDownloadHandler(svc)
	rr := serveDownload(t, h, "t", "s", "f")

	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var resp downloadResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
}
