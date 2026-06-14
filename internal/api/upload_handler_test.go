package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/upload"
)

// mockUploadSvc implements uploadSvc for handler testing.
type mockUploadSvc struct {
	uploadFn func(ctx context.Context, req upload.Request) (*domain.File, error)
}

func (m *mockUploadSvc) Upload(ctx context.Context, req upload.Request) (*domain.File, error) {
	if m.uploadFn != nil {
		return m.uploadFn(ctx, req)
	}
	return &domain.File{
		ID:           "01TESTID000000000000000000",
		TenantID:     req.TenantID,
		OwnerService: req.OwnerService,
		OriginalName: req.OriginalFilename,
		SizeBytes:    req.Size,
		ContentType:  req.ContentType,
		Status:       domain.FileStatusPendingScan,
		CreatedAt:    time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
	}, nil
}

// buildUploadRequest creates a multipart/form-data request for the given content.
func buildUploadRequest(t *testing.T, fieldName, filename, fileContent string) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	part, err := w.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := io.WriteString(part, fileContent); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/files", body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

// injectAuth returns a middleware that puts an AuthContext in the request context.
func injectAuth(tenantID, sub string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ac := &auth.AuthContext{
				TenantID: tenantID,
				Sub:      sub,
				Scopes:   []string{"storage:write"},
			}
			next.ServeHTTP(w, r.WithContext(auth.WithTestAuthContext(r.Context(), ac)))
		})
	}
}

func newTestHandler(svc uploadSvc) *FileHandler {
	return NewFileHandler(svc, "test-bucket", slog.Default())
}

// serve runs the handler wrapped with an auth middleware that injects tenantID/sub.
func serve(t *testing.T, h *FileHandler, tenantID, sub string, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	injectAuth(tenantID, sub)(http.HandlerFunc(h.HandleUpload)).ServeHTTP(rr, req)
	return rr
}

// --- Tests ---

func TestHandleUpload_Success(t *testing.T) {
	var capturedReq upload.Request
	svc := &mockUploadSvc{
		uploadFn: func(_ context.Context, req upload.Request) (*domain.File, error) {
			capturedReq = req
			return &domain.File{
				ID:           "01TESTID",
				TenantID:     req.TenantID,
				OriginalName: req.OriginalFilename,
				SizeBytes:    req.Size,
				ContentType:  req.ContentType,
				Status:       domain.FileStatusPendingScan,
				CreatedAt:    time.Now().UTC(),
			}, nil
		},
	}

	h := newTestHandler(svc)
	req := buildUploadRequest(t, "file", "contract.pdf", "pdf content")
	rr := serve(t, h, "tenant-abc", "svc-caller", req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var resp fileResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if capturedReq.TenantID != "tenant-abc" {
		t.Errorf("TenantID = %q, want tenant-abc", capturedReq.TenantID)
	}
	if capturedReq.OwnerService != "svc-caller" {
		t.Errorf("OwnerService = %q, want svc-caller", capturedReq.OwnerService)
	}
	if capturedReq.OriginalFilename != "contract.pdf" {
		t.Errorf("OriginalFilename = %q, want contract.pdf", capturedReq.OriginalFilename)
	}
	if capturedReq.Bucket != "test-bucket" {
		t.Errorf("Bucket = %q, want test-bucket", capturedReq.Bucket)
	}
}

func TestHandleUpload_NoAuthContext(t *testing.T) {
	h := newTestHandler(&mockUploadSvc{})
	req := buildUploadRequest(t, "file", "x.pdf", "content")
	rr := httptest.NewRecorder()
	h.HandleUpload(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleUpload_MissingFileField(t *testing.T) {
	h := newTestHandler(&mockUploadSvc{})

	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	_ = w.WriteField("other_field", "value")
	w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/files", body)
	req.Header.Set("Content-Type", w.FormDataContentType())

	rr := serve(t, h, "t", "s", req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestHandleUpload_FilenameTraversalIsSanitized(t *testing.T) {
	var capturedFilename string
	svc := &mockUploadSvc{
		uploadFn: func(_ context.Context, req upload.Request) (*domain.File, error) {
			capturedFilename = req.OriginalFilename
			return &domain.File{OriginalName: req.OriginalFilename, CreatedAt: time.Now()}, nil
		},
	}

	h := newTestHandler(svc)
	req := buildUploadRequest(t, "file", "../../etc/passwd", "evil")
	rr := serve(t, h, "t", "s", req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rr.Code, rr.Body.String())
	}
	if strings.Contains(capturedFilename, "..") || strings.Contains(capturedFilename, "/") {
		t.Errorf("filename not sanitized: %q", capturedFilename)
	}
}

func TestHandleUpload_ServiceError(t *testing.T) {
	svc := &mockUploadSvc{
		uploadFn: func(_ context.Context, _ upload.Request) (*domain.File, error) {
			return nil, errors.New("s3 down")
		},
	}

	h := newTestHandler(svc)
	req := buildUploadRequest(t, "file", "x.pdf", "content")
	rr := serve(t, h, "t", "s", req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHandleUpload_ContentTypeDetection(t *testing.T) {
	tests := []struct {
		filename    string
		wantCTCheck func(string) bool
	}{
		{"doc.pdf", func(ct string) bool { return strings.Contains(ct, "pdf") }},
		{"data.bin", func(ct string) bool { return ct == "application/octet-stream" }},
	}

	for _, tc := range tests {
		t.Run(tc.filename, func(t *testing.T) {
			var capturedCT string
			svc := &mockUploadSvc{
				uploadFn: func(_ context.Context, req upload.Request) (*domain.File, error) {
					capturedCT = req.ContentType
					return &domain.File{CreatedAt: time.Now()}, nil
				},
			}
			h := newTestHandler(svc)
			req := buildUploadRequest(t, "file", tc.filename, "content")
			rr := serve(t, h, "t", "s", req)
			_ = rr

			if !tc.wantCTCheck(capturedCT) {
				t.Errorf("ContentType = %q for %q", capturedCT, tc.filename)
			}
		})
	}
}

func TestHandleUpload_ResponseFormat(t *testing.T) {
	h := newTestHandler(&mockUploadSvc{})
	req := buildUploadRequest(t, "file", "report.pdf", "content")
	rr := serve(t, h, "tenant-abc", "svc", req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d", rr.Code)
	}

	var resp fileResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.ID == "" {
		t.Error("id is empty")
	}
	if resp.Status == "" {
		t.Error("status is empty")
	}
	if resp.CreatedAt.IsZero() {
		t.Error("createdAt is zero")
	}
}

func TestHandleUpload_ErrorResponseIsJSON(t *testing.T) {
	h := newTestHandler(&mockUploadSvc{})
	// No auth context → 401
	req := buildUploadRequest(t, "file", "x.pdf", "content")
	rr := httptest.NewRecorder()
	h.HandleUpload(rr, req)

	var e apiError
	if err := json.NewDecoder(rr.Body).Decode(&e); err != nil {
		t.Fatalf("error response not valid JSON: %v", err)
	}
	if e.Error == "" {
		t.Error("error field is empty")
	}
}

func TestResolveContentType(t *testing.T) {
	tests := []struct {
		declared string
		filename string
		want     string
	}{
		{"application/pdf", "doc.pdf", "application/pdf"},
		{"", "doc.pdf", "application/pdf"},
		{"application/octet-stream", "doc.pdf", "application/pdf"},
		{"", "unknown.xyz123", "application/octet-stream"},
		{"text/html", "index.html", "text/html"},
	}
	for _, tc := range tests {
		t.Run(tc.declared+"|"+tc.filename, func(t *testing.T) {
			got := resolveContentType(tc.declared, tc.filename)
			if got != tc.want {
				t.Errorf("resolveContentType(%q, %q) = %q, want %q", tc.declared, tc.filename, got, tc.want)
			}
		})
	}
}
