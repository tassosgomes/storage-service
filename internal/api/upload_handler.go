// Package api provides HTTP handlers for the Storage Service REST API.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/upload"
)

const (
	maxUploadBytes  = 1 << 30  // 1 GB hard limit
	maxMemoryBuffer = 32 << 20 // 32 MB in-memory multipart buffer
)

// uploadSvc is the interface the upload handler depends on.
type uploadSvc interface {
	Upload(ctx context.Context, req upload.Request) (*domain.File, error)
}

// FileHandler exposes REST endpoints for file operations.
type FileHandler struct {
	uploadSvc uploadSvc
	bucket    string
	logger    *slog.Logger
}

// NewFileHandler creates a FileHandler with the given dependencies.
func NewFileHandler(svc uploadSvc, bucket string, logger *slog.Logger) *FileHandler {
	return &FileHandler{
		uploadSvc: svc,
		bucket:    bucket,
		logger:    logger,
	}
}

// fileResponse is the JSON response for a file resource.
type fileResponse struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	OriginalName string    `json:"originalName"`
	SizeBytes    int64     `json:"sizeBytes"`
	ContentType  string    `json:"contentType"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`
}

func toFileResponse(f *domain.File) fileResponse {
	return fileResponse{
		ID:           f.ID,
		TenantID:     f.TenantID,
		OriginalName: f.OriginalName,
		SizeBytes:    f.SizeBytes,
		ContentType:  f.ContentType,
		Status:       f.Status,
		CreatedAt:    f.CreatedAt,
	}
}

// HandleUpload handles POST /api/v1/files.
// The request body must be multipart/form-data with a field named "file".
// Requires scope storage:write (enforced by router middleware).
func (h *FileHandler) HandleUpload(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Cap the body before parsing to prevent DoS.
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+maxMemoryBuffer)

	if err := r.ParseMultipartForm(maxMemoryBuffer); err != nil {
		if strings.Contains(err.Error(), "request body too large") {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "file exceeds 1 GB limit")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "missing 'file' field in form")
		return
	}
	defer file.Close()

	if header.Size > maxUploadBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "file exceeds 1 GB limit")
		return
	}

	originalName := upload.SanitizeFilename(header.Filename)
	if originalName == "" || originalName == "file" && header.Filename == "" {
		writeJSONError(w, http.StatusBadRequest, "missing or empty filename")
		return
	}

	contentType := resolveContentType(header.Header.Get("Content-Type"), originalName)

	req := upload.Request{
		Body:             file,
		Size:             header.Size,
		ContentType:      contentType,
		OriginalFilename: originalName,
		TenantID:         ac.TenantID,
		OwnerService:     ac.Sub,
		Bucket:           h.bucket,
	}

	result, err := h.uploadSvc.Upload(r.Context(), req)
	if err != nil {
		h.logger.Error("upload failed",
			slog.String("tenant_id", ac.TenantID),
			slog.String("error", err.Error()),
		)
		writeJSONError(w, http.StatusInternalServerError, "upload failed")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(toFileResponse(result)); err != nil {
		h.logger.Error("failed to encode upload response", slog.String("error", err.Error()))
	}
}

// resolveContentType returns the declared content-type, or detects it from the
// filename extension, falling back to application/octet-stream.
func resolveContentType(declared, filename string) string {
	if declared != "" && declared != "application/octet-stream" {
		return declared
	}
	if ext := filepath.Ext(filename); ext != "" {
		if mimeType := mime.TypeByExtension(strings.ToLower(ext)); mimeType != "" {
			return mimeType
		}
	}
	return "application/octet-stream"
}

type apiError struct {
	Error string `json:"error"`
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(apiError{Error: msg})
}
