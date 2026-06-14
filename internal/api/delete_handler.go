package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tasso-gomes/storage-service/internal/auth"
	"github.com/tasso-gomes/storage-service/internal/deletion"
)

// deleteSvc is the interface the delete handler depends on.
type deleteSvc interface {
	Delete(ctx context.Context, fileID, tenantID string) error
}

// DeleteHandler exposes the file deletion endpoint.
type DeleteHandler struct {
	svc    deleteSvc
	logger *slog.Logger
}

// NewDeleteHandler creates a DeleteHandler.
func NewDeleteHandler(svc deleteSvc, logger *slog.Logger) *DeleteHandler {
	return &DeleteHandler{svc: svc, logger: logger}
}

// HandleDelete handles DELETE /api/v1/files/{id}.
// Requires scope storage:delete (enforced by router middleware).
func (h *DeleteHandler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	ac := auth.FromContext(r.Context())
	if ac == nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	if !ac.HasScope("storage:delete") {
		writeJSONError(w, http.StatusForbidden, "scope storage:delete required")
		return
	}

	fileID := chi.URLParam(r, "id")
	if fileID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing file id")
		return
	}

	err := h.svc.Delete(r.Context(), fileID, ac.TenantID)
	if err != nil {
		if errors.Is(err, deletion.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		h.logger.Error("delete file error", slog.String("error", err.Error()))
		writeJSONError(w, http.StatusInternalServerError, "delete failed")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
