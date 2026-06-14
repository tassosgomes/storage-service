package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/domain"
	"github.com/tasso-gomes/storage-service/internal/metadata"
)

// metadataSvc is the interface the metadata handler depends on.
type metadataSvc interface {
	GetByID(ctx context.Context, fileID, tenantID string) (*domain.File, error)
	List(ctx context.Context, req metadata.ListRequest) (*metadata.ListResult, error)
}

// MetadataHandler exposes file metadata endpoints.
type MetadataHandler struct {
	svc    metadataSvc
	logger *slog.Logger
}

// NewMetadataHandler creates a MetadataHandler.
func NewMetadataHandler(svc metadataSvc, logger *slog.Logger) *MetadataHandler {
	return &MetadataHandler{svc: svc, logger: logger}
}

// listResponse is the JSON response for GET /api/v1/files.
type listResponse struct {
	Files      []fileResponse `json:"files"`
	NextCursor string         `json:"nextCursor,omitempty"`
	Count      int            `json:"count"`
}

// HandleGetByID handles GET /api/v1/files/{id}.
func (h *MetadataHandler) HandleGetByID(w http.ResponseWriter, r *http.Request) {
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

	file, err := h.svc.GetByID(r.Context(), fileID, ac.TenantID)
	if err != nil {
		if errors.Is(err, metadata.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		h.logger.Error("get file error", slog.String("error", err.Error()))
		writeJSONError(w, http.StatusInternalServerError, "get file failed")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(toFileResponse(file)); err != nil {
		h.logger.Error("failed to encode get response", slog.String("error", err.Error()))
	}
}

// HandleList handles GET /api/v1/files.
func (h *MetadataHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	filter, err := parseListFilter(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.svc.List(r.Context(), metadata.ListRequest{
		TenantID: ac.TenantID,
		Filter:   filter,
	})
	if err != nil {
		h.logger.Error("list files error", slog.String("error", err.Error()))
		writeJSONError(w, http.StatusInternalServerError, "list failed")
		return
	}

	responses := make([]fileResponse, len(result.Files))
	for i := range result.Files {
		responses[i] = toFileResponse(&result.Files[i])
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(listResponse{
		Files:      responses,
		NextCursor: result.NextCursor,
		Count:      len(responses),
	}); err != nil {
		h.logger.Error("failed to encode list response", slog.String("error", err.Error()))
	}
}

// parseListFilter reads query parameters and builds a FileListFilter.
func parseListFilter(r *http.Request) (domain.FileListFilter, error) {
	q := r.URL.Query()
	var f domain.FileListFilter

	f.Status = q.Get("status")
	f.After = q.Get("after")

	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			return f, errors.New("invalid limit parameter")
		}
		f.Limit = n
	}

	if raw := q.Get("from"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return f, errors.New("invalid from parameter: must be RFC3339")
		}
		f.From = &t
	}

	if raw := q.Get("to"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return f, errors.New("invalid to parameter: must be RFC3339")
		}
		f.To = &t
	}

	return f, nil
}
