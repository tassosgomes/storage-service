// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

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

// GetByIDInternal retrieves a file by ID without tenant filtering.
// Used by internal services (e.g. the scan worker) that process jobs cross-tenant.
func (r *FileRepository) GetByIDInternal(ctx context.Context, id string) (*domain.File, error) {
	return r.base.FindByID(ctx, id)
}

// UpdateScanResult sets the scan status, details, and optionally scanned_at.
func (r *FileRepository) UpdateScanResult(ctx context.Context, id, tenantID, status, details string, scannedAt *time.Time) error {
	fields := bson.M{
		"status":       status,
		"scan_details": details,
	}
	if scannedAt != nil {
		fields["scanned_at"] = *scannedAt
	}
	_, err := r.base.collection.UpdateOne(ctx,
		bson.M{"_id": id, "tenant_id": tenantID},
		bson.M{"$set": fields},
	)
	if err != nil {
		return fmt.Errorf("update scan result: %w", err)
	}
	return nil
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

// ListByFilter returns files for a tenant matching the given filter using
// keyset pagination on _id (ULID, descending order).
func (r *FileRepository) ListByFilter(ctx context.Context, tenantID string, f domain.FileListFilter) ([]domain.File, error) {
	filter := bson.M{"tenant_id": tenantID}
	if f.Status != "" {
		filter["status"] = f.Status
	}

	dateFilter := bson.M{}
	if f.From != nil {
		dateFilter["$gte"] = *f.From
	}
	if f.To != nil {
		dateFilter["$lte"] = *f.To
	}
	if len(dateFilter) > 0 {
		filter["created_at"] = dateFilter
	}

	if f.After != "" {
		filter["_id"] = bson.M{"$lt": f.After}
	}

	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "_id", Value: -1}}).
		SetLimit(limit)

	cur, err := r.base.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("list by filter: %w", err)
	}
	defer cur.Close(ctx)

	var results []domain.File
	if err := cur.All(ctx, &results); err != nil {
		return nil, fmt.Errorf("decode list results: %w", err)
	}
	return results, nil
}
