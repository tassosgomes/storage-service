// Package auth provides JWT authentication middleware and context helpers
// for the Storage Service.
package auth

import (
	"context"
	"strings"
)

type contextKey string

const authContextKey contextKey = "auth"

// AuthContext holds the authenticated identity extracted from a validated JWT.
type AuthContext struct {
	// Sub is the 'sub' claim — the identifier of the calling microservice.
	Sub string
	// TenantID is the custom 'tenant_id' claim set by LogTo per M2M application.
	TenantID string
	// Scopes contains the individual scopes from the JWT 'scope' claim.
	Scopes []string
}

// HasScope reports whether the given scope is included in the authenticated context.
func (a *AuthContext) HasScope(scope string) bool {
	for _, s := range a.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// FromContext retrieves the AuthContext stored by the JWT middleware.
// Returns nil if none is present.
func FromContext(ctx context.Context) *AuthContext {
	v, _ := ctx.Value(authContextKey).(*AuthContext)
	return v
}

// withAuthContext returns a new context with the given AuthContext attached.
func withAuthContext(ctx context.Context, a *AuthContext) context.Context {
	return context.WithValue(ctx, authContextKey, a)
}

// WithTestAuthContext is a test helper that injects an AuthContext into a
// context. Use it only in tests to simulate an authenticated request.
func WithTestAuthContext(ctx context.Context, a *AuthContext) context.Context {
	return withAuthContext(ctx, a)
}

// parseScopesClaim converts the JWT 'scope' claim string (space-separated) into
// a slice of individual scope strings.
func parseScopesClaim(raw interface{}) []string {
	switch v := raw.(type) {
	case string:
		if v == "" {
			return nil
		}
		return strings.Split(v, " ")
	case []string:
		return v
	case []interface{}:
		scopes := make([]string, 0, len(v))
		for _, s := range v {
			if str, ok := s.(string); ok {
				scopes = append(scopes, str)
			}
		}
		return scopes
	}
	return nil
}
