//go:build integration

package mongo

import (
	"context"
	"testing"
)

func TestNewClient_Success(t *testing.T) {
	client := setupTestMongo(t)

	ctx := context.Background()
	if err := client.Ping(ctx); err != nil {
		t.Errorf("Ping() failed: %v", err)
	}
}

func TestNewClient_PingFailure(t *testing.T) {
	ctx := context.Background()
	_, err := NewClient(ctx, "mongodb://localhost:99999", "test")
	if err == nil {
		t.Fatal("expected error for invalid connection, got nil")
	}
}
