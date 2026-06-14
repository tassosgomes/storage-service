// Package mongo provides MongoDB connection, bootstrap, and repository abstractions.
package mongo

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// Client wraps a mongo.Client with helper methods.
type Client struct {
	*mongo.Client
	database string
}

// NewClient creates a MongoDB client with majority read/write concerns and retry.
func NewClient(ctx context.Context, uri, database string) (*Client, error) {
	opts := options.Client().
		ApplyURI(uri).
		SetReadConcern(readconcern.Majority()).
		SetWriteConcern(writeconcern.Majority())

	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}

	// Verify connectivity with retry.
	if err := pingWithRetry(ctx, client, 5, 2*time.Second); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}

	return &Client{Client: client, database: database}, nil
}

// Database returns the configured database.
func (c *Client) Database() *mongo.Database {
	return c.Client.Database(c.database)
}

// Ping checks if the MongoDB server is reachable.
func (c *Client) Ping(ctx context.Context) error {
	return c.Client.Ping(ctx, nil)
}

// Disconnect safely disconnects the client.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.Client.Disconnect(ctx)
}

// pingWithRetry attempts to ping MongoDB with exponential backoff.
func pingWithRetry(ctx context.Context, client *mongo.Client, maxRetries int, baseDelay time.Duration) error {
	var err error
	for i := 0; i < maxRetries; i++ {
		if err = client.Ping(ctx, nil); err == nil {
			return nil
		}
		if i < maxRetries-1 {
			time.Sleep(baseDelay * time.Duration(i+1))
		}
	}
	return err
}

// ObjectID generates a new BSON ObjectID and returns it as a hex string.
func ObjectID() string {
	return bson.NewObjectID().Hex()
}
