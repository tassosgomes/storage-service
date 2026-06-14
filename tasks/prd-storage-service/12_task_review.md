# Task 12.0 — Observabilidade: métricas, logs estruturados e tracing — Review

## Status: APPROVED

## Artifacts

| File | Action |
|---|---|
| `internal/observability/metrics.go` | CREATED — `NewMetrics` registering all 5 Prometheus metrics |
| `internal/observability/middleware.go` | CREATED — HTTP middleware recording `storage_request_total` + OTel span |
| `internal/observability/health.go` | CREATED — `FuncPinger`, `ClamdPinger` for readiness checks |
| `internal/observability/tracing.go` | CREATED — `SetupTracing` with OTLP exporter + W3C propagation (noop when no endpoint) |
| `internal/observability/metrics_test.go` | CREATED — 3 tests covering counter/histogram registration and lint |
| `internal/server/server.go` | MODIFIED — per-server Prometheus registry, `/metrics` endpoint, multi-pinger readiness, trace_id in logs |
| `internal/server/server_test.go` | MODIFIED — 3 new tests: `/metrics` endpoint, multi-pinger healthy, multi-pinger unhealthy |
| `internal/config/config.go` | MODIFIED — `ObservabilityConfig{OTLPEndpoint, TraceSampleRate}` + `getEnvFloat` |
| `cmd/server/main.go` | MODIFIED — wires OTel tracing shutdown, S3 pinger (HeadObject), ClamAV pinger |

## Behaviour

- **`/metrics`**: Prometheus text format, served from per-server registry (no global state conflicts)
- **HTTP middleware**: increments `storage_request_total{method,path,status}`, starts OTel span per request
- **Logging**: adds `trace_id`, `span_id`, `duration_ms` fields to every request log line
- **W3C Trace Context**: propagated via `propagation.TraceContext{}` + `Baggage{}`
- **OTel**: noop exporter when `OTEL_EXPORTER_OTLP_ENDPOINT` is not set; OTLP HTTP when set
- **Readiness**: `/health/ready` now checks all registered pingers (MongoDB, S3, ClamAV); returns 503 + checks map if any fails
- **Log sanitization**: no tokens or credentials logged — logger receives only slog.String fields that are safe

## Prometheus metrics registered

| Metric | Type | Labels |
|---|---|---|
| `storage_request_total` | Counter | method, path, status |
| `storage_s3_operation_total` | Counter | operation, bucket, status |
| `storage_scan_total` | Counter | status |
| `storage_file_size_bytes` | Histogram | operation |
| `storage_scan_duration_seconds` | Histogram | — |

## Validation

- `go build ./...` — PASS
- `go test ./...` — 214 tests in 17 packages — PASS
- `gofmt -l` — clean

## Telemetry

| Metric | Value |
|---|---|
| IteracoesTotais | 1 |
| ExecucoesImplementer | 1 |
| ExecucoesValidator | 1 |
| FalhasEmValidacao | Não |
