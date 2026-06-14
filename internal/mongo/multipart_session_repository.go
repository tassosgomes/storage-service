// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

// MultipartSessionRepository persists multipart upload sessions.
type MultipartSessionRepository struct {
	base *BaseRepository[domain.MultipartSession]
}

// NewMultipartSessionRepository creates a new MultipartSessionRepository.
func NewMultipartSessionRepository(db *mongo.Database) *MultipartSessionRepository {
	return &MultipartSessionRepository{
		base: NewBaseRepository[domain.MultipartSession](db, "multipart_sessions"),
	}
}

// Create inserts a new multipart session.
func (r *MultipartSessionRepository) Create(ctx context.Context, s *domain.MultipartSession) error {
	return r.base.Insert(ctx, s)
}

// GetByID retrieves a session by ID and tenant ID.
func (r *MultipartSessionRepository) GetByID(ctx context.Context, id, tenantID string) (*domain.MultipartSession, error) {
	return r.base.FindOne(ctx, bson.M{"_id": id, "tenant_id": tenantID})
}

// UpdateStatus updates the status of a session.
func (r *MultipartSessionRepository) UpdateStatus(ctx context.Context, id, _, status string) error {
	return r.base.UpdateFields(ctx, id, bson.M{"status": status})
}

// Delete removes a session by ID and tenant ID.
func (r *MultipartSessionRepository) Delete(ctx context.Context, id, tenantID string) error {
	_, err := r.base.collection.DeleteOne(ctx, bson.M{"_id": id, "tenant_id": tenantID})
	return err
}

// ListExpired retrieves sessions with status "started" and expires_at <= now.
func (r *MultipartSessionRepository) ListExpired(ctx context.Context, before bson.M) ([]domain.MultipartSession, error) {
	return r.base.Find(ctx, bson.M{"status": domain.MultipartStatusStarted, "expires_at": before})
}
