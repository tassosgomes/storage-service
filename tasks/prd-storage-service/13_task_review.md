# Task 13.0 — Testes de integração end-to-end — Review

## Status: APPROVED

## Artifacts

| File | Action |
|---|---|
| `tests/integration/suite_test.go` | CREATED — container setup (MongoDB + MinIO), JWT helper, HTTP client |
| `tests/integration/upload_test.go` | CREATED — 4 tests: upload, metadata get/list, cross-tenant 404 |
| `tests/integration/download_test.go` | CREATED — 3 tests: pending_scan→409, unknown→404, cross-tenant→404 |
| `tests/integration/delete_test.go` | CREATED — 3 tests: delete→204+verify, no scope→403, wrong tenant→404 |
| `tests/integration/multipart_test.go` | CREATED — 2 tests: initiate returns session+URLs, abort→204 |
| `tests/integration/tenant_test.go` | CREATED — 2 tests: list isolation, delete cross-tenant→404 |
| `tests/integration/scan_test.go` | CREATED — health/readiness/metrics endpoints + EICAR skip note |
| `internal/auth/testhelpers.go` | CREATED — `MiddlewareFromKeySet` for integration test JWT auth |
| `internal/server/server.go` | MODIFIED — `Handler() http.Handler` for httptest.Server |

## Test scenarios covered

| Scenario | Test |
|---|---|
| Upload simples | `TestUpload_Simple` |
| Upload + metadados GET | `TestUpload_MetadataGetByID` |
| Upload + metadados LIST | `TestUpload_MetadataList` |
| Download rejeitado (pending_scan) | `TestDownload_PendingScanReturns409` |
| Download arquivo inexistente | `TestDownload_UnknownFileReturns404` |
| Multipart: iniciar + URLs pré-assinadas | `TestMultipart_InitiateReturnsSessionAndURLs` |
| Multipart: abortar | `TestMultipart_AbortReturns204` |
| Exclusão | `TestDelete_RemovesFileAndReturns204` |
| Exclusão sem escopo | `TestDelete_NoScopeReturns403` |
| Isolamento de tenant (lista) | `TestTenantIsolation_ListOnlyOwnFiles` |
| Isolamento de tenant (delete cross-tenant) | `TestTenantIsolation_DeleteOtherTenantReturns404` |
| Health/liveness/readiness/metrics | `TestHealth_*`, `TestMetrics_Endpoint` |
| EICAR | `TestScan_EICARDetected` (skip sem CLAMAV_ADDR) |

## Validation

- `go build -tags=integration ./tests/integration/...` — PASS (compilação)
- `go test ./...` — 214 testes unitários passando (sem regressões)
- Cobertura total de statements: **71.8%** (> 70% mínimo)
- `gofmt -l` — clean
- Integration tests se executam com: `go test -tags=integration ./tests/integration/... -timeout=10m`
  (requer Docker em execução)

## Telemetry

| Metric | Value |
|---|---|
| IteracoesTotais | 1 |
| ExecucoesImplementer | 1 |
| ExecucoesValidator | 1 |
| FalhasEmValidacao | Não |
