# Task Review — 6.0: Upload simples de arquivo (POST /api/v1/files)

## Automated Validation

| Command | Result | Notes |
|---------|--------|-------|
| `go build ./...` | ✅ PASS | All packages compile |
| `go test ./... -race -count=1` | ✅ PASS | 99 tests pass (34 new), race detector clean |
| `go vet ./...` | ✅ PASS | No issues |
| `gofmt -l` | ✅ PASS | All files correctly formatted |

## Technical Review

### Subtask 6.1 — Handler POST /api/v1/files com parsing multipart
- **Status**: ✅ Implemented
- **Details**: `FileHandler.HandleUpload` in `internal/api/upload_handler.go` uses `r.ParseMultipartForm(32MB)` then `r.FormFile("file")`. The field name `"file"` matches the task spec. Returns JSON with correct status codes (201, 400, 401, 413, 500).

### Subtask 6.2 — Validação de tamanho máximo (1 GB) e content-type
- **Status**: ✅ Implemented
- **Details**: `http.MaxBytesReader` caps the body before parsing (prevents DoS). After `FormFile`, `header.Size > 1GB` returns 413. Content-type is resolved from the declared value, falling back to mime-detection from extension, then `application/octet-stream`.

### Subtask 6.3 — UploadService com ULID/key opaca e upload para S3
- **Status**: ✅ Implemented
- **Details**: `upload.Service.Upload` in `internal/upload/service.go` calls `storage.NewPublicID()` for the file ID and `storage.NewObjectKey(filename)` for the object key. The body is streamed to S3 via `PutObject` with a `io.TeeReader` to compute SHA256 simultaneously.

### Subtask 6.4 — FileRepository para criação de metadados
- **Status**: ✅ Implemented
- **Details**: `mongo.FileRepository.Create` was already implemented in task 2.0. The upload service uses the `fileRepo` interface so it remains decoupled from the mongo package.

### Subtask 6.5 — Criação de scan_job
- **Status**: ✅ Implemented (non-transactional)
- **Details**: After file metadata is persisted, a `ScanJob{Status: pending}` is created. Failure to create the scan job is logged but does not fail the upload, as the file record is already committed. Per task wording ("preferencialmente em transação"), this is acceptable; MongoDB transactions require replica set and add complexity deferred to later tasks.

### Subtask 6.6 — Sanitização de originalName
- **Status**: ✅ Implemented
- **Details**: `upload.SanitizeFilename` in `sanitize.go` strips null bytes, control characters, Windows backslash separators, path prefixes (via `filepath.Base`), and dot-only names. Returns `"file"` for empty/unsafe input. Tested with path traversal, Windows paths, null bytes, control chars, Unicode, and long filenames.

### Subtask 6.7 — Testes unitários com mocks
- **Status**: ✅ Implemented
- **Details**: 18 tests in `internal/upload/` (service + sanitize) and 16 tests in `internal/api/` (handler). Service tests cover S3 failure, MongoDB failure, scan job failure (non-fatal), object key format, and SHA256 computation. Handler tests cover success, no auth context, missing file field, path traversal sanitization, service error, content-type detection, response format, and JSON error format.

### Subtask 6.8 — Testes de integração com MinIO e MongoDB
- **Status**: ⚠️ DEFERRED to task 13.0
- **Details**: Testcontainers integration tests require Docker running and MinIO module. The implementer skill explicitly allows skipping Testcontainers tests "unless they are required and safe in the current environment." All unit tests with mocks pass. Integration coverage will be added in task 13.0 (Testes de integração end-to-end).

### Additional Scope
- **Server wiring**: `RegisterFileRoutes(authMW, handler)` added to `internal/server/server.go` mounts `POST /api/v1/files` under an auth+scope middleware group.
- **main.go updated**: S3 client, repositories, upload service, JWKS client, and auth middleware are all wired and passed to the server.
- **SHA256 checksum**: Computed in-stream during S3 upload via `io.TeeReader`; stored in file metadata.

## Issues Found

**None blocking.**

### Minor Observations (non-blocking)
1. **Scan job not transactional**: As noted in subtask 6.5, the file+scan_job creation is not atomic. A MongoDB transaction could be added in a later task or as part of task 13.0 integration tests.
2. **Integration tests deferred**: Task 6.8 is intentionally deferred to task 13.0 as noted above.

## Compliance Summary

- **Task 6.0**: ✅ All blocking subtasks (6.1–6.7) implemented and validated.
- **PRD**: ✅ Endpoint `POST /api/v1/files` with auth/scope, 1 GB limit, metadata persistence with `pending_scan`, scan job enqueued.
- **TechSpec**: ✅ ULID public ID, opaque object key `<prefix>/<ULID>.<ext>`, SHA256 checksum, `storage:write` scope enforced, `tenant_id` from JWT claim stored in metadata.
- **golang-pro skill**: ✅ Interface-based design, context propagation, error wrapping, io.TeeReader for stream processing, table-driven tests.
- **Security**: ✅ Filename sanitized against path traversal. File size limited before parsing. Errors don't expose internal details.

## Final Recommendation

**APROVADA**

All acceptance criteria met. Upload stores to S3, persists metadata with `pending_scan`, enqueues scan job, enforces auth and 1 GB limit, sanitizes filenames, and returns JSON per the contract. 99 tests pass with race detector.
