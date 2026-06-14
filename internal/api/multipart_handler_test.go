package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/domain"
	mup "github.com/tasso-gomes/storage-service/internal/multipart"
	"github.com/tasso-gomes/storage-service/internal/storage"
)

// mockMultipartSvc implements multipartSvc for handler tests.
type mockMultipartSvc struct {
	initiateFn func(ctx context.Context, req mup.InitiateRequest) (*mup.InitiateResponse, error)
	completeFn func(ctx context.Context, req mup.CompleteRequest) (*domain.File, error)
	abortFn    func(ctx context.Context, req mup.AbortRequest) error
}

func (m *mockMultipartSvc) Initiate(ctx context.Context, req mup.InitiateRequest) (*mup.InitiateResponse, error) {
	if m.initiateFn != nil {
		return m.initiateFn(ctx, req)
	}
	return &mup.InitiateResponse{
		SessionID:     "session-abc",
		UploadID:      "upload-xyz",
		PresignedURLs: []string{"https://s3/part1", "https://s3/part2"},
		ExpiresAt:     time.Now().Add(7 * 24 * time.Hour),
	}, nil
}

func (m *mockMultipartSvc) Complete(ctx context.Context, req mup.CompleteRequest) (*domain.File, error) {
	if m.completeFn != nil {
		return m.completeFn(ctx, req)
	}
	return &domain.File{
		ID:           "file-123",
		TenantID:     "tenant-abc",
		OriginalName: "big-file.pdf",
		SizeBytes:    10 << 20,
		ContentType:  "application/pdf",
		Status:       domain.FileStatusPendingScan,
		CreatedAt:    time.Now().UTC(),
	}, nil
}

func (m *mockMultipartSvc) Abort(ctx context.Context, req mup.AbortRequest) error {
	if m.abortFn != nil {
		return m.abortFn(ctx, req)
	}
	return nil
}

func newMultipartHandler(svc multipartSvc) *MultipartHandler {
	return NewMultipartHandler(svc, "test-bucket", slog.Default())
}

// injectAuthIntoRouter wraps the handler call with an auth context injector
// using a chi router to properly set URL params.
func serveMultipart(t *testing.T, method, path, paramName string, h http.HandlerFunc, tenantID, sub string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	pattern := path
	r.Method(method, pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ac := &auth.AuthContext{TenantID: tenantID, Sub: sub, Scopes: []string{"storage:write"}}
		r = r.WithContext(auth.WithTestAuthContext(r.Context(), ac))
		h(w, r)
	}))

	var bodyReader *bytes.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	// Build a concrete URL by replacing {id} with the param value if present.
	reqURL := path
	if paramName != "" {
		reqURL = strings.Replace(path, "{"+paramName+"}", "session-abc", 1)
	}

	req := httptest.NewRequest(method, reqURL, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

// --- HandleInitiate ---

func TestHandleInitiate_Success(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	body, _ := json.Marshal(initiateBody{
		OriginalName: "big-file.pdf",
		ContentType:  "application/pdf",
		TotalParts:   2,
		PartSize:     10 << 20,
	})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart", "", h.HandleInitiate, "tenant-abc", "svc-caller", body)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rr.Code, rr.Body.String())
	}
	var resp initiateResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.SessionID == "" {
		t.Error("sessionId is empty")
	}
	if len(resp.PresignedURLs) != 2 {
		t.Errorf("len(presignedUrls) = %d, want 2", len(resp.PresignedURLs))
	}
}

func TestHandleInitiate_NoAuth(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	body, _ := json.Marshal(initiateBody{OriginalName: "f.pdf", TotalParts: 1, PartSize: 1 << 20})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/files/multipart", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	h.HandleInitiate(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleInitiate_InvalidBody(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart", "", h.HandleInitiate, "t", "s", []byte("not-json"))
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestHandleInitiate_InvalidParts_422(t *testing.T) {
	svc := &mockMultipartSvc{
		initiateFn: func(_ context.Context, _ mup.InitiateRequest) (*mup.InitiateResponse, error) {
			return nil, &mup.ErrInvalidParts{Reason: "too many parts"}
		},
	}
	h := newMultipartHandler(svc)
	body, _ := json.Marshal(initiateBody{OriginalName: "f.pdf", TotalParts: 99999, PartSize: 1 << 20})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart", "", h.HandleInitiate, "t", "s", body)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", rr.Code)
	}
}

func TestHandleInitiate_ServiceError_500(t *testing.T) {
	svc := &mockMultipartSvc{
		initiateFn: func(_ context.Context, _ mup.InitiateRequest) (*mup.InitiateResponse, error) {
			return nil, errors.New("s3 down")
		},
	}
	h := newMultipartHandler(svc)
	body, _ := json.Marshal(initiateBody{OriginalName: "f.pdf", TotalParts: 1, PartSize: 1 << 20})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart", "", h.HandleInitiate, "t", "s", body)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHandleInitiate_TenantPropagated(t *testing.T) {
	var captured mup.InitiateRequest
	svc := &mockMultipartSvc{
		initiateFn: func(_ context.Context, req mup.InitiateRequest) (*mup.InitiateResponse, error) {
			captured = req
			return &mup.InitiateResponse{SessionID: "s", UploadID: "u", PresignedURLs: []string{}, ExpiresAt: time.Now()}, nil
		},
	}
	h := newMultipartHandler(svc)
	body, _ := json.Marshal(initiateBody{OriginalName: "f.pdf", ContentType: "application/pdf", TotalParts: 1, PartSize: 1 << 20})
	serveMultipart(t, http.MethodPost, "/api/v1/files/multipart", "", h.HandleInitiate, "tenant-xyz", "svc-caller", body)
	if captured.TenantID != "tenant-xyz" {
		t.Errorf("TenantID = %q, want tenant-xyz", captured.TenantID)
	}
	if captured.Bucket != "test-bucket" {
		t.Errorf("Bucket = %q, want test-bucket", captured.Bucket)
	}
}

// --- HandleComplete ---

func TestHandleComplete_Success(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	body, _ := json.Marshal(completeBody{
		Parts: []partRef{{PartNumber: 1, ETag: "etag1"}, {PartNumber: 2, ETag: "etag2"}},
	})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart/{id}/complete", "id", h.HandleComplete, "t", "s", body)
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rr.Code, rr.Body.String())
	}
	var resp fileResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.ID == "" {
		t.Error("id is empty")
	}
	if resp.Status != domain.FileStatusPendingScan {
		t.Errorf("status = %q, want pending_scan", resp.Status)
	}
}

func TestHandleComplete_NoAuth(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	body, _ := json.Marshal(completeBody{Parts: []partRef{{PartNumber: 1, ETag: "e"}}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/files/multipart/s/complete", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	h.HandleComplete(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleComplete_NotFound(t *testing.T) {
	svc := &mockMultipartSvc{
		completeFn: func(_ context.Context, _ mup.CompleteRequest) (*domain.File, error) {
			return nil, mup.ErrSessionNotFound
		},
	}
	h := newMultipartHandler(svc)
	body, _ := json.Marshal(completeBody{Parts: []partRef{{PartNumber: 1, ETag: "e"}}})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart/{id}/complete", "id", h.HandleComplete, "t", "s", body)
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}

func TestHandleComplete_ServiceError_500(t *testing.T) {
	svc := &mockMultipartSvc{
		completeFn: func(_ context.Context, _ mup.CompleteRequest) (*domain.File, error) {
			return nil, errors.New("s3 error")
		},
	}
	h := newMultipartHandler(svc)
	body, _ := json.Marshal(completeBody{Parts: []partRef{{PartNumber: 1, ETag: "e"}}})
	rr := serveMultipart(t, http.MethodPost, "/api/v1/files/multipart/{id}/complete", "id", h.HandleComplete, "t", "s", body)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHandleComplete_PartsPropagated(t *testing.T) {
	var capturedReq mup.CompleteRequest
	svc := &mockMultipartSvc{
		completeFn: func(_ context.Context, req mup.CompleteRequest) (*domain.File, error) {
			capturedReq = req
			return &domain.File{ID: "f", Status: domain.FileStatusPendingScan, CreatedAt: time.Now()}, nil
		},
	}
	h := newMultipartHandler(svc)
	body, _ := json.Marshal(completeBody{
		Parts: []partRef{
			{PartNumber: 1, ETag: "etag1"},
			{PartNumber: 2, ETag: "etag2"},
		},
	})
	serveMultipart(t, http.MethodPost, "/api/v1/files/multipart/{id}/complete", "id", h.HandleComplete, "tenant-abc", "svc", body)
	if len(capturedReq.Parts) != 2 {
		t.Errorf("parts len = %d, want 2", len(capturedReq.Parts))
	}
	if capturedReq.Parts[0] != (storage.CompletedPart{PartNumber: 1, ETag: "etag1"}) {
		t.Errorf("parts[0] = %+v", capturedReq.Parts[0])
	}
	if capturedReq.TenantID != "tenant-abc" {
		t.Errorf("TenantID = %q, want tenant-abc", capturedReq.TenantID)
	}
}

// --- HandleAbort ---

func TestHandleAbort_Success(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	rr := serveMultipart(t, http.MethodDelete, "/api/v1/files/multipart/{id}", "id", h.HandleAbort, "t", "s", nil)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body: %s)", rr.Code, rr.Body.String())
	}
}

func TestHandleAbort_NoAuth(t *testing.T) {
	h := newMultipartHandler(&mockMultipartSvc{})
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/files/multipart/s", nil)
	rr := httptest.NewRecorder()
	h.HandleAbort(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

func TestHandleAbort_NotFound(t *testing.T) {
	svc := &mockMultipartSvc{
		abortFn: func(_ context.Context, _ mup.AbortRequest) error {
			return mup.ErrSessionNotFound
		},
	}
	h := newMultipartHandler(svc)
	rr := serveMultipart(t, http.MethodDelete, "/api/v1/files/multipart/{id}", "id", h.HandleAbort, "t", "s", nil)
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}

func TestHandleAbort_ServiceError_500(t *testing.T) {
	svc := &mockMultipartSvc{
		abortFn: func(_ context.Context, _ mup.AbortRequest) error {
			return errors.New("s3 abort failed")
		},
	}
	h := newMultipartHandler(svc)
	rr := serveMultipart(t, http.MethodDelete, "/api/v1/files/multipart/{id}", "id", h.HandleAbort, "t", "s", nil)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}

func TestHandleAbort_TenantPropagated(t *testing.T) {
	var capturedReq mup.AbortRequest
	svc := &mockMultipartSvc{
		abortFn: func(_ context.Context, req mup.AbortRequest) error {
			capturedReq = req
			return nil
		},
	}
	h := newMultipartHandler(svc)
	serveMultipart(t, http.MethodDelete, "/api/v1/files/multipart/{id}", "id", h.HandleAbort, "tenant-xyz", "svc", nil)
	if capturedReq.TenantID != "tenant-xyz" {
		t.Errorf("TenantID = %q, want tenant-xyz", capturedReq.TenantID)
	}
	if capturedReq.SessionID != "session-abc" {
		t.Errorf("SessionID = %q, want session-abc", capturedReq.SessionID)
	}
}
