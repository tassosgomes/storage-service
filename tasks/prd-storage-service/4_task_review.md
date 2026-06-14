# Task Review — 4.0: Cliente S3-compatível com retry e presigned URLs

## Automated Validation

| Command | Result | Notes |
|---------|--------|-------|
| `go build ./...` | ✅ PASS | All packages compile |
| `go test ./... -race -count=1` | ✅ PASS | 41 tests pass (22 new), race detector clean |
| `go vet ./...` | ✅ PASS | No issues |
| `gofmt -l ./internal/storage/ ./internal/config/` | ✅ PASS | Fixed minor alignment issue in config.go during validation; no unformatted files remain |

## Technical Review

### Subtask 4.1 — AWS SDK for Go v2 com endpoint configurável
- **Status**: ✅ Implemented
- **Details**: `NewClient` in `internal/storage/s3client.go` loads AWS config via `awsconfig.LoadDefaultConfig` with `WithRegion`, `WithCredentialsProvider` (static credentials from `S3Config`), and `WithRetryMode`/`WithRetryMaxAttempts`. The `BaseEndpoint` is set per-client via `s3.Options`, supporting any S3-compatible endpoint (MinIO, R2, AWS S3). `UsePathStyle` is configurable via `S3_USE_PATH_STYLE` env var, enabling MinIO path-style addressing.

### Subtask 4.2 — PutObject, DeleteObject, HeadObject
- **Status**: ✅ Implemented
- **Details**: All three methods are implemented and tested. `PutObject` correctly sets `Content-Disposition` with the original filename so downloads restore the original name. `HeadObject` returns `*ObjectInfo{Size, ContentType, ETag}`. Errors are wrapped with `%w` for upstream handling, including `*types.NoSuchKey` from `HeadObject`.

### Subtask 4.3 — CreateMultipartUpload, CompleteMultipartUpload, AbortMultipartUpload
- **Status**: ✅ Implemented
- **Details**: `CompleteMultipartUpload` correctly maps `[]CompletedPart` (domain type) to `[]types.CompletedPart` (SDK type) before calling the API. All three are tested with mocks validating parameters.

### Subtask 4.4 — PresignUploadPart e PresignGetObject com TTL configurável
- **Status**: ✅ Implemented
- **Details**: Both accept an `expiry time.Duration` parameter. The default TTL of 15 minutes will be provided by callers (upload/download services). `PresignGetObject` passes `ResponseContentDisposition` only when non-empty, avoiding unnecessary header injection. The `sdkPresignClient` wrapper correctly adapts `*v4.PresignedHTTPRequest` → `*presignedHTTPRequest` (internal type with just the URL).

### Subtask 4.5 — Geração de object key opaca com ULID
- **Status**: ✅ Implemented
- **Details**: `NewObjectKey` in `key.go` generates `<2-char-prefix>/<ULID>.<ext>`. Prefix equals the first 2 characters of the ULID string (matches techspec example `01/01HK7P3M4R8XQYZ2N5VTBCDEFG.pdf`). Extension is lowercased for consistency. Entropy is from `crypto/rand`, ensuring cryptographically secure uniqueness. A companion `NewPublicID()` generates a bare ULID for file IDs.

### Subtask 4.6 — Retry adaptativo com logging
- **Status**: ✅ Implemented
- **Details**: `aws.RetryModeAdaptive` enables adaptive retry mode. `RetryMaxAttempts` defaults to 5 (env: `S3_RETRY_MAX_ATTEMPTS`). `WithLogger(slogAdapter{...})` bridges slog to the smithy logger interface and `WithClientLogMode(aws.LogRetries)` causes the SDK to emit a log entry for each retry attempt. Credentials are never logged.

### Subtask 4.7 — Testes unitários com mock
- **Status**: ✅ Implemented
- **Details**: 22 unit tests in `s3client_test.go` and `key_test.go`. Tests use internal `s3API` and `s3PresignAPI` mock interfaces. Coverage includes: PutObject (success, error, body passthrough, Content-Disposition), DeleteObject, HeadObject (success, NotFound), CreateMultipartUpload, CompleteMultipartUpload (parts mapping), AbortMultipartUpload, PresignGetObject (with/without disposition, expiry validation, error), PresignUploadPart (part number, uploadID validation, error). Key tests cover: PDF, uppercase extensions, no-extension files, multiple-dots filenames, hidden files, 100-iteration uniqueness, ULID format validity.

## Issues Found

**None blocking.**

### Minor Observations (non-blocking)

1. The `type smithyPresignedHTTPRequest = presignedHTTPRequest` type alias in `s3client.go` serves as documentation of intent (this custom struct represents the presigned request result from smithy) but the naming could be confusing. The alias is correct and resolves to the same type; it can be simplified in a future cleanup pass if desired.

## Compliance Summary

- **Task 4.0**: ✅ All subtasks (4.1–4.7) are implemented and validated.
- **PRD**: ✅ S3 abstraction layer enables upload, download via presigned URLs, multipart, and delete flows.
- **TechSpec**: ✅ Interface `Storage` matches the specification verbatim. Retry adaptive with ≥5 attempts, key format `<2-char-prefix>/<ULID>.<ext>` (ADR-009), AWS SDK for Go v2 (ADR-010).
- **golang-pro skill**: ✅ Idiomatic Go — interface-based design, context propagation, error wrapping with `%w`, `crypto/rand` entropy, table-driven tests with `-race`, no goroutine leaks, no hardcoded config.
- **Security**: ✅ Credentials not logged (`LogRetries` only logs retry metadata). `crypto/rand` for ULID entropy. No path traversal risk (keys use ULID, not user input).

## Final Recommendation

**APROVADA**

All acceptance criteria are met. Build and all tests pass with the race detector. The implementation is idiomatic Go, well-structured, and matches the Tech Spec interface exactly. No code changes are required.
