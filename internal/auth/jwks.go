package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwk"
)

// keySetProvider abstracts the JWKS key retrieval, enabling test injection.
type keySetProvider interface {
	KeySet(ctx context.Context) (jwk.Set, error)
}

// JWKSClient fetches and caches the public key set from a JWKS URL.
// It uses jwk.Cache to automatically refresh keys in the background.
type JWKSClient struct {
	cache *jwk.Cache
	url   string
}

// NewJWKSClient creates a JWKSClient that caches keys from the given JWKS URL
// and refreshes them at least every minRefresh interval.
// It performs an initial fetch to validate connectivity; returns error on failure.
func NewJWKSClient(ctx context.Context, jwksURL string, minRefresh time.Duration) (*JWKSClient, error) {
	c := jwk.NewCache(ctx)
	if err := c.Register(jwksURL, jwk.WithMinRefreshInterval(minRefresh)); err != nil {
		return nil, fmt.Errorf("register jwks url: %w", err)
	}
	if _, err := c.Refresh(ctx, jwksURL); err != nil {
		return nil, fmt.Errorf("initial jwks fetch from %q: %w", jwksURL, err)
	}
	return &JWKSClient{cache: c, url: jwksURL}, nil
}

// KeySet returns the current cached key set, refreshing it if stale.
func (c *JWKSClient) KeySet(ctx context.Context) (jwk.Set, error) {
	set, err := c.cache.Get(ctx, c.url)
	if err != nil {
		return nil, fmt.Errorf("get jwks: %w", err)
	}
	return set, nil
}
