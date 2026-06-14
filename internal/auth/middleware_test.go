package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

// testKeyPair holds an RSA key pair and the corresponding JWK Set for testing.
type testKeyPair struct {
	private *rsa.PrivateKey
	keyset  jwk.Set
}

func newTestKeyPair(t *testing.T) *testKeyPair {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	privKey, err := jwk.FromRaw(priv)
	if err != nil {
		t.Fatalf("jwk from raw private: %v", err)
	}
	if err := privKey.Set(jwk.KeyIDKey, "test-key-id"); err != nil {
		t.Fatalf("set kid: %v", err)
	}
	if err := privKey.Set(jwk.AlgorithmKey, jwa.RS256); err != nil {
		t.Fatalf("set alg: %v", err)
	}

	pubKey, err := privKey.PublicKey()
	if err != nil {
		t.Fatalf("extract public key: %v", err)
	}

	set := jwk.NewSet()
	if err := set.AddKey(pubKey); err != nil {
		t.Fatalf("add public key to set: %v", err)
	}

	return &testKeyPair{private: priv, keyset: set}
}

// buildToken creates and signs a JWT with the given fields using RS256.
func (kp *testKeyPair) buildToken(t *testing.T, opts ...func(*jwt.Builder)) string {
	t.Helper()

	b := jwt.NewBuilder().
		Issuer("https://logto.example.com").
		Subject("svc-test").
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(time.Hour))

	for _, o := range opts {
		o(b)
	}

	tok, err := b.Build()
	if err != nil {
		t.Fatalf("build token: %v", err)
	}

	privKey, err := jwk.FromRaw(kp.private)
	if err != nil {
		t.Fatalf("jwk from private key: %v", err)
	}
	if err := privKey.Set(jwk.KeyIDKey, "test-key-id"); err != nil {
		t.Fatalf("set kid: %v", err)
	}

	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, privKey))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return string(signed)
}

// staticKeyProvider implements keySetProvider for tests.
type staticKeyProvider struct{ set jwk.Set }

func (p *staticKeyProvider) KeySet(_ context.Context) (jwk.Set, error) { return p.set, nil }

func newTestMiddleware(kp *testKeyPair) func(http.Handler) http.Handler {
	return Middleware(&staticKeyProvider{set: kp.keyset})
}

// assertStatus sends a request through the middleware and checks the response code.
func assertStatus(t *testing.T, handler http.Handler, req *http.Request, wantStatus int) *http.Response {
	t.Helper()
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != wantStatus {
		t.Errorf("status = %d, want %d (body: %s)", rr.Code, wantStatus, rr.Body.String())
	}
	return rr.Result()
}

// sentinelHandler signals that it was reached by writing 200.
var sentinelHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

// --- Tests ---

func TestMiddlewareValidToken(t *testing.T) {
	kp := newTestKeyPair(t)
	token := kp.buildToken(t, func(b *jwt.Builder) {
		b.Claim("tenant_id", "tenant-abc").
			Claim("scope", "storage:read storage:write")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	var captured *AuthContext
	handler := newTestMiddleware(kp)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	assertStatus(t, handler, req, http.StatusOK)

	if captured == nil {
		t.Fatal("AuthContext not set in context")
	}
	if captured.Sub != "svc-test" {
		t.Errorf("Sub = %q, want svc-test", captured.Sub)
	}
	if captured.TenantID != "tenant-abc" {
		t.Errorf("TenantID = %q, want tenant-abc", captured.TenantID)
	}
	if !captured.HasScope("storage:read") {
		t.Error("expected scope storage:read")
	}
	if !captured.HasScope("storage:write") {
		t.Error("expected scope storage:write")
	}
	if captured.HasScope("storage:delete") {
		t.Error("unexpected scope storage:delete")
	}
}

func TestMiddlewareMissingAuthHeader(t *testing.T) {
	kp := newTestKeyPair(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	handler := newTestMiddleware(kp)(sentinelHandler)
	assertStatus(t, handler, req, http.StatusUnauthorized)
}

func TestMiddlewareMalformedAuthHeader(t *testing.T) {
	kp := newTestKeyPair(t)
	tests := []struct{ name, value string }{
		{"not bearer", "Basic abc123"},
		{"bearer only", "Bearer"},
		{"bearer empty", "Bearer "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", tc.value)
			assertStatus(t, newTestMiddleware(kp)(sentinelHandler), req, http.StatusUnauthorized)
		})
	}
}

func TestMiddlewareExpiredToken(t *testing.T) {
	kp := newTestKeyPair(t)
	token := kp.buildToken(t, func(b *jwt.Builder) {
		b.Claim("tenant_id", "tenant-abc").
			IssuedAt(time.Now().Add(-2 * time.Hour)).
			Expiration(time.Now().Add(-time.Hour))
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	assertStatus(t, newTestMiddleware(kp)(sentinelHandler), req, http.StatusUnauthorized)
}

func TestMiddlewareMissingTenantID(t *testing.T) {
	kp := newTestKeyPair(t)
	token := kp.buildToken(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	assertStatus(t, newTestMiddleware(kp)(sentinelHandler), req, http.StatusUnauthorized)
}

func TestMiddlewareEmptyTenantID(t *testing.T) {
	kp := newTestKeyPair(t)
	token := kp.buildToken(t, func(b *jwt.Builder) {
		b.Claim("tenant_id", "")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	assertStatus(t, newTestMiddleware(kp)(sentinelHandler), req, http.StatusUnauthorized)
}

func TestMiddlewareInvalidSignature(t *testing.T) {
	kp := newTestKeyPair(t)
	// Sign with a different key than what's in the JWKS
	otherKP := newTestKeyPair(t)
	token := otherKP.buildToken(t, func(b *jwt.Builder) {
		b.Claim("tenant_id", "tenant-abc")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	assertStatus(t, newTestMiddleware(kp)(sentinelHandler), req, http.StatusUnauthorized)
}

func TestMiddlewareTokenNotLogged(t *testing.T) {
	// Verify the token string is not present in error responses.
	kp := newTestKeyPair(t)
	token := kp.buildToken(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	rr := httptest.NewRecorder()
	newTestMiddleware(kp)(sentinelHandler).ServeHTTP(rr, req)

	// The response body should not contain the raw JWT.
	body := rr.Body.String()
	if containsString(body, token) {
		t.Error("token found in response body — must not be logged")
	}
}

func containsString(haystack, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) &&
		(haystack == needle || len(haystack) > len(needle) &&
			func() bool {
				for i := 0; i <= len(haystack)-len(needle); i++ {
					if haystack[i:i+len(needle)] == needle {
						return true
					}
				}
				return false
			}())
}

// --- RequireScope tests ---

func TestRequireScopePresent(t *testing.T) {
	kp := newTestKeyPair(t)
	token := kp.buildToken(t, func(b *jwt.Builder) {
		b.Claim("tenant_id", "tenant-abc").Claim("scope", "storage:write")
	})

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	handler := newTestMiddleware(kp)(RequireScope("storage:write")(sentinelHandler))
	assertStatus(t, handler, req, http.StatusOK)
}

func TestRequireScopeMissing(t *testing.T) {
	kp := newTestKeyPair(t)
	token := kp.buildToken(t, func(b *jwt.Builder) {
		b.Claim("tenant_id", "tenant-abc").Claim("scope", "storage:read")
	})

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	handler := newTestMiddleware(kp)(RequireScope("storage:write")(sentinelHandler))
	assertStatus(t, handler, req, http.StatusForbidden)
}

func TestRequireScopeNoAuthContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	handler := RequireScope("storage:read")(sentinelHandler)
	assertStatus(t, handler, req, http.StatusForbidden)
}

// --- AuthContext tests ---

func TestAuthContextHasScope(t *testing.T) {
	ac := &AuthContext{Scopes: []string{"storage:read", "storage:write"}}
	if !ac.HasScope("storage:read") {
		t.Error("expected storage:read")
	}
	if ac.HasScope("storage:delete") {
		t.Error("unexpected storage:delete")
	}
}

func TestFromContextNil(t *testing.T) {
	ac := FromContext(context.Background())
	if ac != nil {
		t.Error("expected nil AuthContext from background context")
	}
}

// --- parseScopesClaim tests ---

func TestParseScopesClaim(t *testing.T) {
	tests := []struct {
		name  string
		input interface{}
		want  []string
	}{
		{"space-separated string", "storage:read storage:write", []string{"storage:read", "storage:write"}},
		{"single scope", "storage:read", []string{"storage:read"}},
		{"empty string", "", nil},
		{"string slice", []string{"a", "b"}, []string{"a", "b"}},
		{"interface slice", []interface{}{"a", "b"}, []string{"a", "b"}},
		{"nil", nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseScopesClaim(tc.input)
			if len(got) != len(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
				return
			}
			for i, s := range got {
				if s != tc.want[i] {
					t.Errorf("got[%d] = %q, want %q", i, s, tc.want[i])
				}
			}
		})
	}
}

// --- Error response format ---

func TestMiddlewareErrorResponseIsJSON(t *testing.T) {
	kp := newTestKeyPair(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	rr := httptest.NewRecorder()
	newTestMiddleware(kp)(sentinelHandler).ServeHTTP(rr, req)

	var resp errorResponse
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("error response is not valid JSON: %v", err)
	}
	if resp.Error == "" {
		t.Error("error response has empty 'error' field")
	}
	if rr.Result().Header.Get("Content-Type") != "application/json" {
		t.Error("Content-Type not application/json")
	}
}
