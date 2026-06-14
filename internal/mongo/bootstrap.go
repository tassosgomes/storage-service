// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// BootstrapDatabase ensures the database, collections, indexes and optional
// schema validations are created.
func BootstrapDatabase(ctx context.Context, client *Client) error {
	db := client.Database()

	collections := []struct {
		name      string
		indexes   []mongo.IndexModel
		validator options.Lister[options.CreateCollectionOptions]
	}{
		{
			name: "files",
			indexes: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "created_at", Value: -1}},
					Options: options.Index().SetName("idx_tenant_created"),
				},
				{
					Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "status", Value: 1}},
					Options: options.Index().SetName("idx_tenant_status"),
				},
				{
					Keys:    bson.D{{Key: "object_key", Value: 1}, {Key: "bucket", Value: 1}},
					Options: options.Index().SetName("idx_object_key_bucket").SetUnique(true),
				},
			},
			validator: filesValidator(),
		},
		{
			name: "multipart_sessions",
			indexes: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "tenant_id", Value: 1}, {Key: "status", Value: 1}, {Key: "expires_at", Value: 1}},
					Options: options.Index().SetName("idx_tenant_status_expires"),
				},
			},
			validator: multipartValidator(),
		},
		{
			name: "scan_jobs",
			indexes: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: 1}},
					Options: options.Index().SetName("idx_status_created"),
				},
				{
					Keys:    bson.D{{Key: "file_id", Value: 1}},
					Options: options.Index().SetName("idx_file_id"),
				},
			},
			validator: scanJobsValidator(),
		},
	}

	for _, coll := range collections {
		if err := ensureCollection(ctx, db, coll.name, coll.validator); err != nil {
			return fmt.Errorf("bootstrap collection %q: %w", coll.name, err)
		}
		if err := ensureIndexes(ctx, db.Collection(coll.name), coll.indexes); err != nil {
			return fmt.Errorf("bootstrap indexes %q: %w", coll.name, err)
		}
	}

	return nil
}

func ensureCollection(ctx context.Context, db *mongo.Database, name string, validator options.Lister[options.CreateCollectionOptions]) error {
	// List collection names to check existence.
	names, err := db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: name}})
	if err != nil {
		return fmt.Errorf("list collection names: %w", err)
	}

	for _, n := range names {
		if n == name {
			return nil // collection already exists
		}
	}

	if err := db.CreateCollection(ctx, name, validator); err != nil {
		return fmt.Errorf("create collection: %w", err)
	}
	return nil
}

func ensureIndexes(ctx context.Context, coll *mongo.Collection, indexes []mongo.IndexModel) error {
	if len(indexes) == 0 {
		return nil
	}
	_, err := coll.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		return fmt.Errorf("create indexes: %w", err)
	}
	return nil
}

func filesValidator() options.Lister[options.CreateCollectionOptions] {
	return options.CreateCollection().SetValidator(bson.M{
		"$jsonSchema": bson.M{
			"bsonType": "object",
			"required": []string{"_id", "tenant_id", "object_key", "bucket", "status", "created_at"},
			"properties": bson.M{
				"_id":        bson.M{"bsonType": "string"},
				"tenant_id":  bson.M{"bsonType": "string"},
				"object_key": bson.M{"bsonType": "string"},
				"bucket":     bson.M{"bsonType": "string"},
				"status":     bson.M{"enum": []string{"pending_scan", "clean", "infected", "deleted"}},
				"created_at": bson.M{"bsonType": "date"},
			},
		},
	}).SetValidationLevel("moderate")
}

func multipartValidator() options.Lister[options.CreateCollectionOptions] {
	return options.CreateCollection().SetValidator(bson.M{
		"$jsonSchema": bson.M{
			"bsonType": "object",
			"required": []string{"_id", "tenant_id", "upload_id", "object_key", "bucket", "status", "created_at", "expires_at"},
			"properties": bson.M{
				"_id":        bson.M{"bsonType": "string"},
				"tenant_id":  bson.M{"bsonType": "string"},
				"upload_id":  bson.M{"bsonType": "string"},
				"object_key": bson.M{"bsonType": "string"},
				"bucket":     bson.M{"bsonType": "string"},
				"status":     bson.M{"enum": []string{"started", "completed", "aborted"}},
				"created_at": bson.M{"bsonType": "date"},
				"expires_at": bson.M{"bsonType": "date"},
			},
		},
	}).SetValidationLevel("moderate")
}

func scanJobsValidator() options.Lister[options.CreateCollectionOptions] {
	return options.CreateCollection().SetValidator(bson.M{
		"$jsonSchema": bson.M{
			"bsonType": "object",
			"required": []string{"_id", "file_id", "status", "created_at", "updated_at"},
			"properties": bson.M{
				"_id":        bson.M{"bsonType": "string"},
				"file_id":    bson.M{"bsonType": "string"},
				"status":     bson.M{"enum": []string{"pending", "running", "done", "failed"}},
				"created_at": bson.M{"bsonType": "date"},
				"updated_at": bson.M{"bsonType": "date"},
			},
		},
	}).SetValidationLevel("moderate")
}
