package auth

import (
	"context"
	"net/http"

	"github.com/lestrrat-go/jwx/v2/jwk"
)

// staticKeySet implements keySetProvider with a fixed JWK set.
// Used in integration and unit tests that need to supply a known key set.
type staticKeySet struct{ set jwk.Set }

func (s *staticKeySet) KeySet(_ context.Context) (jwk.Set, error) { return s.set, nil }

// MiddlewareFromKeySet creates an auth middleware backed by a static JWK set.
// Use only in tests to avoid requiring a live JWKS endpoint.
func MiddlewareFromKeySet(set jwk.Set) func(http.Handler) http.Handler {
	return Middleware(&staticKeySet{set: set})
}
