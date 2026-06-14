package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/domain"
	mup "github.com/tasso-gomes/storage-service/internal/multipart"
	"github.com/tasso-gomes/storage-service/internal/storage"
	"github.com/tasso-gomes/storage-service/internal/upload"
)

// multipartSvc is the interface the multipart handler depends on.
type multipartSvc interface {
	Initiate(ctx context.Context, req mup.InitiateRequest) (*mup.InitiateResponse, error)
	Complete(ctx context.Context, req mup.CompleteRequest) (*domain.File, error)
	Abort(ctx context.Context, req mup.AbortRequest) error
}

// MultipartHandler exposes the multipart upload endpoints.
type MultipartHandler struct {
	svc    multipartSvc
	bucket string
	logger *slog.Logger
}

// NewMultipartHandler creates a MultipartHandler.
func NewMultipartHandler(svc multipartSvc, bucket string, logger *slog.Logger) *MultipartHandler {
	return &MultipartHandler{svc: svc, bucket: bucket, logger: logger}
}

// initiateBody is the JSON body for POST /api/v1/files/multipart.
type initiateBody struct {
	OriginalName string `json:"original_name"`
	ContentType  string `json:"content_type"`
	TotalParts   int32  `json:"total_parts"`
	PartSize     int64  `json:"part_size"`
}

// initiateResponse is the JSON response for a successful initiation.
type initiateResponse struct {
	SessionID     string    `json:"sessionId"`
	UploadID      string    `json:"uploadId"`
	PresignedURLs []string  `json:"presignedUrls"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

// completeBody is the JSON body for POST /api/v1/files/multipart/{id}/complete.
type completeBody struct {
	Parts []partRef `json:"parts"`
}

// partRef is a single part reference from the client.
type partRef struct {
	PartNumber int32  `json:"part_number"`
	ETag       string `json:"etag"`
}

// HandleInitiate handles POST /api/v1/files/multipart.
func (h *MultipartHandler) HandleInitiate(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var body initiateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	sanitized := upload.SanitizeFilename(body.OriginalName)

	resp, err := h.svc.Initiate(r.Context(), mup.InitiateRequest{
		OriginalFilename: sanitized,
		ContentType:      resolveContentType(body.ContentType, sanitized),
		TenantID:         ac.TenantID,
		OwnerService:     ac.Sub,
		Bucket:           h.bucket,
		TotalParts:       body.TotalParts,
		PartSize:         body.PartSize,
	})
	if err != nil {
		h.handleInitiateError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(initiateResponse{
		SessionID:     resp.SessionID,
		UploadID:      resp.UploadID,
		PresignedURLs: resp.PresignedURLs,
		ExpiresAt:     resp.ExpiresAt,
	}); err != nil {
		h.logger.Error("failed to encode initiate response", slog.String("error", err.Error()))
	}
}

// HandleComplete handles POST /api/v1/files/multipart/{id}/complete.
func (h *MultipartHandler) HandleComplete(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	sessionID := chi.URLParam(r, "id")
	if sessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing session id")
		return
	}

	var body completeBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	parts := make([]storage.CompletedPart, len(body.Parts))
	for i, p := range body.Parts {
		parts[i] = storage.CompletedPart{PartNumber: p.PartNumber, ETag: p.ETag}
	}

	file, err := h.svc.Complete(r.Context(), mup.CompleteRequest{
		SessionID: sessionID,
		TenantID:  ac.TenantID,
		Parts:     parts,
	})
	if err != nil {
		if errors.Is(err, mup.ErrSessionNotFound) {
			writeJSONError(w, http.StatusNotFound, "multipart session not found")
			return
		}
		h.logger.Error("complete multipart error", slog.String("error", err.Error()))
		writeJSONError(w, http.StatusInternalServerError, "complete failed")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(toFileResponse(file)); err != nil {
		h.logger.Error("failed to encode complete response", slog.String("error", err.Error()))
	}
}

// HandleAbort handles DELETE /api/v1/files/multipart/{id}.
func (h *MultipartHandler) HandleAbort(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	sessionID := chi.URLParam(r, "id")
	if sessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing session id")
		return
	}

	err := h.svc.Abort(r.Context(), mup.AbortRequest{
		SessionID: sessionID,
		TenantID:  ac.TenantID,
	})
	if err != nil {
		if errors.Is(err, mup.ErrSessionNotFound) {
			writeJSONError(w, http.StatusNotFound, "multipart session not found")
			return
		}
		h.logger.Error("abort multipart error", slog.String("error", err.Error()))
		writeJSONError(w, http.StatusInternalServerError, "abort failed")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *MultipartHandler) handleInitiateError(w http.ResponseWriter, err error) {
	var invalidErr *mup.ErrInvalidParts
	if errors.As(err, &invalidErr) {
		writeJSONError(w, http.StatusUnprocessableEntity, invalidErr.Error())
		return
	}
	h.logger.Error("initiate multipart error", slog.String("error", err.Error()))
	writeJSONError(w, http.StatusInternalServerError, "initiate failed")
}
