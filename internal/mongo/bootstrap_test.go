//go:build integration

package mongo

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBootstrapDatabase_CreatesCollectionsAndIndexes(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()

	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("BootstrapDatabase() failed: %v", err)
	}

	db := client.Database()

	// Verify collections exist.
	expectedColls := []string{"files", "multipart_sessions", "scan_jobs"}
	for _, name := range expectedColls {
		names, err := db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: name}})
		if err != nil {
			t.Fatalf("ListCollectionNames() failed: %v", err)
		}
		found := false
		for _, n := range names {
			if n == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected collection %q to exist", name)
		}
	}

	// Verify indexes on files.
	filesIndexes, err := db.Collection("files").Indexes().List(ctx)
	if err != nil {
		t.Fatalf("failed to list files indexes: %v", err)
	}
	var idxCount int
	for filesIndexes.Next(ctx) {
		idxCount++
	}
	// _id index + 3 custom indexes = 4
	if idxCount < 4 {
		t.Errorf("expected at least 4 indexes on files, got %d", idxCount)
	}
}

func TestBootstrapDatabase_Idempotent(t *testing.T) {
	client := setupTestMongo(t)
	ctx := context.Background()

	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("BootstrapDatabase() first call failed: %v", err)
	}
	if err := BootstrapDatabase(ctx, client); err != nil {
		t.Fatalf("BootstrapDatabase() second call failed: %v", err)
	}
}
