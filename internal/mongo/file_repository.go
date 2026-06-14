// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// FileRepository persists metadata for stored files.
type FileRepository struct {
	base *BaseRepository[domain.File]
}

// NewFileRepository creates a new FileRepository.
func NewFileRepository(db *mongo.Database) *FileRepository {
	return &FileRepository{
		base: NewBaseRepository[domain.File](db, "files"),
	}
}

// Create inserts a new file document.
func (r *FileRepository) Create(ctx context.Context, f *domain.File) error {
	return r.base.Insert(ctx, f)
}

// GetByID retrieves a file by ID and tenant ID.
func (r *FileRepository) GetByID(ctx context.Context, id, tenantID string) (*domain.File, error) {
	return r.base.FindOne(ctx, bson.M{"_id": id, "tenant_id": tenantID})
}

// List retrieves files for a tenant with optional status filter.
func (r *FileRepository) List(ctx context.Context, tenantID string, status string) ([]domain.File, error) {
	filter := bson.M{"tenant_id": tenantID}
	if status != "" {
		filter["status"] = status
	}
	return r.base.Find(ctx, filter)
}

// Delete removes a file by ID and tenant ID.
func (r *FileRepository) Delete(ctx context.Context, id, tenantID string) error {
	_, err := r.base.collection.DeleteOne(ctx, bson.M{"_id": id, "tenant_id": tenantID})
	if err != nil {
		return fmt.Errorf("delete file: %w", err)
	}
	return nil
}

// UpdateScanStatus updates the scan status and details of a file.
func (r *FileRepository) UpdateScanStatus(ctx context.Context, id, tenantID, status, details string) error {
	update := bson.M{
		"status":       status,
		"scan_details": details,
	}
	_, err := r.base.collection.UpdateOne(ctx, bson.M{"_id": id, "tenant_id": tenantID}, bson.M{"$set": update})
	if err != nil {
		return fmt.Errorf("update scan status: %w", err)
	}
	return nil
}

// ListPaginated returns paginated files for a tenant.
func (r *FileRepository) ListPaginated(ctx context.Context, tenantID string, status string, skip, limit int64) ([]domain.File, error) {
	filter := bson.M{"tenant_id": tenantID}
	if status != "" {
		filter["status"] = status
	}
	return r.base.ListPaginated(ctx, filter, skip, limit)
}
