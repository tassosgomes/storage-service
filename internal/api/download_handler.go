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
	"github.com/tasso-gomes/storage-service/internal/download"
)

// downloadSvc is the interface the download handler depends on.
type downloadSvc interface {
	Download(ctx context.Context, req download.Request) (*download.Response, error)
}

// DownloadHandler exposes the file download endpoint.
type DownloadHandler struct {
	svc    downloadSvc
	logger *slog.Logger
}

// NewDownloadHandler creates a DownloadHandler.
func NewDownloadHandler(svc downloadSvc, logger *slog.Logger) *DownloadHandler {
	return &DownloadHandler{svc: svc, logger: logger}
}

// downloadResponse is the JSON response for GET /api/v1/files/{id}/download.
//
// Contract: returns a presigned URL valid for 15 minutes. The client uses the
// URL directly to download from S3 without hitting the Storage Service.
type downloadResponse struct {
	DownloadURL string    `json:"downloadUrl"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// HandleDownload handles GET /api/v1/files/{id}/download.
// Requires scope storage:read (enforced by router middleware).
func (h *DownloadHandler) HandleDownload(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	fileID := chi.URLParam(r, "id")
	if fileID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing file id")
		return
	}

	resp, err := h.svc.Download(r.Context(), download.Request{
		FileID:   fileID,
		TenantID: ac.TenantID,
	})
	if err != nil {
		h.handleDownloadError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(downloadResponse{
		DownloadURL: resp.DownloadURL,
		ExpiresAt:   resp.ExpiresAt,
	}); err != nil {
		h.logger.Error("failed to encode download response", slog.String("error", err.Error()))
	}
}

func (h *DownloadHandler) handleDownloadError(w http.ResponseWriter, err error) {
	if errors.Is(err, download.ErrNotFound) {
		writeJSONError(w, http.StatusNotFound, "file not found")
		return
	}
	var statusErr *download.ErrNotClean
	if errors.As(err, &statusErr) {
		writeJSONError(w, http.StatusConflict, "file not available for download: "+statusErr.Status)
		return
	}
	h.logger.Error("download error", slog.String("error", err.Error()))
	writeJSONError(w, http.StatusInternalServerError, "download failed")
}
