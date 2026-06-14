// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// ScanJobRepository persists antivirus scan jobs.
type ScanJobRepository struct {
	base *BaseRepository[domain.ScanJob]
}

// NewScanJobRepository creates a new ScanJobRepository.
func NewScanJobRepository(db *mongo.Database) *ScanJobRepository {
	return &ScanJobRepository{
		base: NewBaseRepository[domain.ScanJob](db, "scan_jobs"),
	}
}

// Create inserts a new scan job.
func (r *ScanJobRepository) Create(ctx context.Context, j *domain.ScanJob) error {
	return r.base.Insert(ctx, j)
}

// GetByID retrieves a scan job by ID.
func (r *ScanJobRepository) GetByID(ctx context.Context, id string) (*domain.ScanJob, error) {
	return r.base.FindByID(ctx, id)
}

// GetByFileID retrieves a scan job by file_id.
func (r *ScanJobRepository) GetByFileID(ctx context.Context, fileID string) (*domain.ScanJob, error) {
	return r.base.FindOne(ctx, bson.M{"file_id": fileID})
}

// ClaimNextPending atomically finds and updates the next pending job to running.
func (r *ScanJobRepository) ClaimNextPending(ctx context.Context) (*domain.ScanJob, error) {
	filter := bson.M{"status": domain.ScanJobStatusPending}
	update := bson.M{
		"$set": bson.M{
			"status":     domain.ScanJobStatusRunning,
			"updated_at": time.Now().UTC(),
		},
	}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var job domain.ScanJob
	err := r.base.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&job)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &job, nil
}

// UpdateStatus updates status, attempts and error message.
func (r *ScanJobRepository) UpdateStatus(ctx context.Context, id, status, errMsg string, attempts int) error {
	update := bson.M{
		"$set": bson.M{
			"status":        status,
			"error_message": errMsg,
			"updated_at":    time.Now().UTC(),
			"attempts":      attempts,
		},
	}
	return r.base.UpdateFields(ctx, id, update)
}

// Delete removes a scan job by ID.
func (r *ScanJobRepository) Delete(ctx context.Context, id string) error {
	return r.base.Delete(ctx, id)
}
