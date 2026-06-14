// Package metadata implements file metadata query and listing logic.
package metadata

import (
	"context"
	"errors"
	"fmt"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

const (
	defaultLimit = int64(50)
	maxLimit     = int64(200)
)

// ErrNotFound is returned when the requested file does not exist for the tenant.
var ErrNotFound = errors.New("file not found")

// fileRepo abstracts file metadata retrieval.
type fileRepo interface {
	GetByID(ctx context.Context, id, tenantID string) (*domain.File, error)
	ListByFilter(ctx context.Context, tenantID string, filter domain.FileListFilter) ([]domain.File, error)
}

// ListRequest holds the inputs for listing files.
type ListRequest struct {
	TenantID string
	Filter   domain.FileListFilter
}

// ListResult holds the result of a list operation.
type ListResult struct {
	Files      []domain.File
	NextCursor string // empty when no more pages
}

// Service handles file metadata queries.
type Service struct {
	files fileRepo
}

// NewService creates a new metadata Service.
func NewService(files fileRepo) *Service {
	return &Service{files: files}
}

// GetByID retrieves a file's metadata. Returns ErrNotFound when the file does
// not exist for the given tenant.
func (s *Service) GetByID(ctx context.Context, fileID, tenantID string) (*domain.File, error) {
	file, err := s.files.GetByID(ctx, fileID, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get file: %w", err)
	}
	if file == nil {
		return nil, ErrNotFound
	}
	return file, nil
}

// List returns files for the tenant matching the filter, with keyset pagination.
// Fetches one extra item to determine whether a next page exists.
func (s *Service) List(ctx context.Context, req ListRequest) (*ListResult, error) {
	limit := req.Filter.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}

	f := req.Filter
	f.Limit = limit + 1 // fetch one extra to detect next page

	files, err := s.files.ListByFilter(ctx, req.TenantID, f)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}

	var nextCursor string
	if int64(len(files)) > limit {
		files = files[:limit]
		nextCursor = files[len(files)-1].ID
	}

	return &ListResult{Files: files, NextCursor: nextCursor}, nil
}
