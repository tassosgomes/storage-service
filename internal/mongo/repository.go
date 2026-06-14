// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// BaseRepository provides generic CRUD operations for a MongoDB collection.
type BaseRepository[T any] struct {
	collection *mongo.Collection
}

// NewBaseRepository creates a new BaseRepository for the given collection.
func NewBaseRepository[T any](db *mongo.Database, collectionName string) *BaseRepository[T] {
	return &BaseRepository[T]{
		collection: db.Collection(collectionName),
	}
}

// Insert inserts a document into the collection.
func (r *BaseRepository[T]) Insert(ctx context.Context, doc *T) error {
	_, err := r.collection.InsertOne(ctx, doc)
	if err != nil {
		return fmt.Errorf("insert: %w", err)
	}
	return nil
}

// FindByID retrieves a document by its string _id.
func (r *BaseRepository[T]) FindByID(ctx context.Context, id string) (*T, error) {
	var result T
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&result)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, fmt.Errorf("find by id: %w", err)
	}
	return &result, nil
}

// Find retrieves documents matching the filter.
func (r *BaseRepository[T]) Find(ctx context.Context, filter bson.M) ([]T, error) {
	cursor, err := r.collection.Find(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}
	defer func() {
		if cErr := cursor.Close(ctx); cErr != nil && err == nil {
			err = fmt.Errorf("close cursor: %w", cErr)
		}
	}()

	var results []T
	if err = cursor.All(ctx, &results); err != nil {
		return nil, fmt.Errorf("decode find results: %w", err)
	}
	return results, nil
}

// FindOne retrieves the first document matching the filter.
func (r *BaseRepository[T]) FindOne(ctx context.Context, filter bson.M) (*T, error) {
	var result T
	err := r.collection.FindOne(ctx, filter).Decode(&result)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, fmt.Errorf("find one: %w", err)
	}
	return &result, nil
}

// Update replaces a document by its string _id.
func (r *BaseRepository[T]) Update(ctx context.Context, id string, doc *T) error {
	_, err := r.collection.ReplaceOne(ctx, bson.M{"_id": id}, doc)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	return nil
}

// UpdateFields performs a partial update of fields for a document by id.
func (r *BaseRepository[T]) UpdateFields(ctx context.Context, id string, update bson.M) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": update})
	if err != nil {
		return fmt.Errorf("update fields: %w", err)
	}
	return nil
}

// Delete removes a document by its string _id.
func (r *BaseRepository[T]) Delete(ctx context.Context, id string) error {
	_, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	return nil
}

// ListPaginated retrieves paginated results using skip/limit.
func (r *BaseRepository[T]) ListPaginated(ctx context.Context, filter bson.M, skip, limit int64) ([]T, error) {
	opts := options.Find().SetSkip(skip).SetLimit(limit)
	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("list paginated: %w", err)
	}
	defer func() {
		if cErr := cursor.Close(ctx); cErr != nil && err == nil {
			err = fmt.Errorf("close cursor: %w", cErr)
		}
	}()

	var results []T
	if err = cursor.All(ctx, &results); err != nil {
		return nil, fmt.Errorf("decode paginated results: %w", err)
	}
	return results, nil
}

// Count returns the number of documents matching the filter.
func (r *BaseRepository[T]) Count(ctx context.Context, filter bson.M) (int64, error) {
	count, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return 0, fmt.Errorf("count: %w", err)
	}
	return count, nil
}
