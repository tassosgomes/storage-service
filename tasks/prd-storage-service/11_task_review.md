# Task 11.0 — Async Antivirus Scan (ClamAV) — Review

## Status: APPROVED

## Artifacts

| File | Action |
|---|---|
| `internal/scanner/scanner.go` | CREATED — `Scanner` interface + `ClamdScanner` (TCP INSTREAM protocol) |
| `internal/scanner/scanner_test.go` | CREATED — 5 tests covering OK, FOUND, multi-word virus, unexpected, empty responses |
| `internal/scan/service.go` | CREATED — `Service.ProcessJob`: clean / infected / retry-or-fail logic |
| `internal/scan/service_test.go` | CREATED — 5 tests: clean, infected, file not found, retry below max, fail at max attempts |
| `internal/scan/worker.go` | CREATED — `Worker.Run` polling loop with graceful shutdown via context |
| `internal/storage/storage.go` | MODIFIED — added `GetObject(ctx, key) (io.ReadCloser, error)` to `Storage` interface |
| `internal/storage/s3client.go` | MODIFIED — implemented `GetObject` (returns `out.Body`) |
| `internal/storage/s3client_test.go` | MODIFIED — `mockS3API.GetObject` with nil-safe default |
| `internal/mongo/file_repository.go` | MODIFIED — `GetByIDInternal` (no tenant filter) + `UpdateScanResult` |
| `internal/upload/service_test.go` | MODIFIED — added `GetObject` stub to `mockStorage` |
| `cmd/server/main.go` | MODIFIED — wires `ClamdScanner`, `scan.Service`, `scan.Worker` + goroutine |

## Behaviour

- **Clean**: `UpdateScanResult(clean, scannedAt=now)` → job marked `done`
- **Infected**: S3 delete (best-effort) → `UpdateScanResult(infected, details="infected: <virus>")` → job `done` + security log
- **ClamAV error**: retry to `pending` until `Attempts >= 5`, then mark `failed`
- **File not found**: job marked `failed` immediately (dropped)
- **Worker**: polls every 5 s, backs off 30 s on DB error, stops cleanly on context cancel

## Validation

- `go build ./...` — PASS
- `go test ./...` — 208 tests in 16 packages — PASS
- `gofmt -l` — clean (no files reported)
- PRD compliance: ClamAV INSTREAM protocol, retry w/ exponential cap, atomic claim via `FindOneAndUpdate`, security event logged at ERROR level

## Telemetry

| Metric | Value |
|---|---|
| IteracoesTotais | 1 |
| ExecucoesImplementer | 1 |
| ExecucoesValidator | 1 |
| FalhasEmValidacao | Não |
