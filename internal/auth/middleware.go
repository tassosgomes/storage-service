package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/lestrrat-go/jwx/v2/jwt"
)

// Middleware validates Bearer JWTs from LogTo, extracts sub/tenant_id/scope,
// and stores an AuthContext in the request context. Returns 401 if the token
// is missing, invalid, expired, or has no tenant_id. Returns 403 if a required
// scope is not present.
//
// provider supplies the JWKS key set used for signature verification.
func Middleware(provider keySetProvider) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := extractBearerToken(r)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "missing or malformed Authorization header")
				return
			}

			keyset, err := provider.KeySet(r.Context())
			if err != nil {
				writeError(w, http.StatusInternalServerError, "unable to fetch signing keys")
				return
			}

			token, err := jwt.Parse([]byte(raw),
				jwt.WithKeySet(keyset),
				jwt.WithValidate(true),
			)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}

			sub := token.Subject()
			if sub == "" {
				writeError(w, http.StatusUnauthorized, "token missing sub claim")
				return
			}

			tenantID, ok := stringClaim(token, "tenant_id")
			if !ok || tenantID == "" {
				writeError(w, http.StatusUnauthorized, "token missing tenant_id claim")
				return
			}

			var scopes []string
			if rawScope, ok := token.Get("scope"); ok {
				scopes = parseScopesClaim(rawScope)
			}

			ctx := withAuthContext(r.Context(), &AuthContext{
				Sub:      sub,
				TenantID: tenantID,
				Scopes:   scopes,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireScope returns a middleware that enforces the presence of scope in the
// AuthContext. It must be placed after Middleware in the handler chain.
// Returns 403 if the authenticated context is missing the required scope.
func RequireScope(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ac := FromContext(r.Context())
			if ac == nil || !ac.HasScope(scope) {
				writeError(w, http.StatusForbidden, "insufficient scope")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// extractBearerToken retrieves the token string from the Authorization header.
// Returns an error if the header is absent or not in "Bearer <token>" form.
func extractBearerToken(r *http.Request) (string, error) {
	hdr := r.Header.Get("Authorization")
	if hdr == "" {
		return "", errors.New("no Authorization header")
	}
	parts := strings.SplitN(hdr, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return "", errors.New("Authorization header not in Bearer scheme")
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", errors.New("empty Bearer token")
	}
	return token, nil
}

// stringClaim extracts a string claim from a jwt.Token.
func stringClaim(token jwt.Token, key string) (string, bool) {
	raw, ok := token.Get(key)
	if !ok {
		return "", false
	}
	s, ok := raw.(string)
	return s, ok
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(errorResponse{Error: msg})
}
