# Task Review — 5.0: Middleware de autenticação JWT/LogTo e extração de escopos/tenant

## Automated Validation

| Command | Result | Notes |
|---------|--------|-------|
| `go build ./...` | ✅ PASS | All packages compile |
| `go test ./... -race -count=1` | ✅ PASS | 65 tests pass, race detector clean |
| `go vet ./...` | ✅ PASS | No issues |
| `gofmt -l ./internal/auth/` | ✅ PASS | All files correctly formatted |

## Technical Review

### Subtask 5.1 — Cliente JWKS com cache e refresh
- **Status**: ✅ Implemented
- **Details**: `JWKSClient` in `internal/auth/jwks.go` wraps `jwk.NewCache` from `lestrrat-go/jwx/v2`. Configured with `WithMinRefreshInterval` for automatic background refresh. Initial fetch performed at construction to fail fast on invalid URLs. The `keySetProvider` interface abstracts this for testability.

### Subtask 5.2 — Middleware de validação JWT e extração de claims
- **Status**: ✅ Implemented
- **Details**: `Middleware()` in `internal/auth/middleware.go` extracts Bearer token, obtains the JWKS key set via the injected provider, parses and validates the JWT (signature + expiration) via `jwt.Parse(WithKeySet, WithValidate)`, then extracts `sub`, `tenant_id`, and `scope`. Each failure returns a descriptive 401 with JSON body. No token string appears in error responses.

### Subtask 5.3 — AuthContext com sub, tenant_id e escopos
- **Status**: ✅ Implemented
- **Details**: `AuthContext` struct in `internal/auth/context.go` holds `Sub`, `TenantID`, and `Scopes []string`. `FromContext()` retrieves it from the request context. `HasScope()` checks for scope membership. `parseScopesClaim()` handles the space-separated string format (OAuth2 standard) and also slice forms.

### Subtask 5.4 — Helper de verificação de escopos
- **Status**: ✅ Implemented
- **Details**: `RequireScope(scope string)` returns a composable middleware that reads the `AuthContext` from context and returns 403 if the scope is missing or if no `AuthContext` is present. It is designed to be stacked after `Middleware()` in the handler chain.

### Subtask 5.5 — Escopos configuráveis por endpoint
- **Status**: ✅ Implemented
- **Details**: Scopes (`storage:read`, `storage:write`, `storage:delete`) are passed as parameters to `RequireScope()`. No hardcoding in the middleware itself; wiring happens at router setup (future tasks 6–10).

### Subtask 5.6 — Testes unitários com JWTs de teste
- **Status**: ✅ Implemented
- **Details**: 24 tests covering: valid token with full claims, missing Authorization header, malformed header (not Bearer scheme, empty token), expired token, missing tenant_id, empty tenant_id, invalid signature (signed with different key), token not appearing in response body, RequireScope with present/missing scope, no AuthContext in context, AuthContext.HasScope, FromContext with empty context, parseScopesClaim (all input types), error response JSON format and Content-Type.

## Issues Found

**None.**

## Compliance Summary

- **Task 5.0**: ✅ All subtasks (5.1–5.6) are implemented and validated.
- **PRD**: ✅ Storage Service acts as OAuth2 resource server; validates JWT, extracts tenant_id from custom claim, rejects tokens without tenant_id.
- **TechSpec**: ✅ Validates JWT via JWKS, extracts `sub` (caller identity), `tenant_id` (custom claim), `scope`. Tokens without `tenant_id` return 401. `RequireScope` enforces per-endpoint scopes. Token values never logged.
- **golang-pro skill**: ✅ Idiomatic Go — interface-based keySetProvider for testability, context propagation, errors wrapped with descriptive messages, table-driven tests, race detector clean.
- **Security**: ✅ JWT tokens not echoed in error responses. JWKS cached to avoid per-request network calls. RSA 2048 in tests. Bearer extraction is case-insensitive for scheme name.

## Final Recommendation

**APROVADA**

All acceptance criteria are met. The middleware correctly rejects all invalid/missing/expired/no-tenant token cases, enforces scope per endpoint via `RequireScope`, and exposes identity through `AuthContext` in the request context.
