# Task 14.0 — Documentação OpenAPI, exemplos de uso e runbook — Review

## Status: APPROVED

## Artifacts

| File | Action |
|---|---|
| `openapi.yaml` | CREATED — especificação OpenAPI 3.0.3 com todos os endpoints |
| `docs/runbook.md` | CREATED — setup, LogTo, cURL examples, métricas/alertas, troubleshooting, deploy |
| `README.md` | UPDATED — tabela de endpoints, links para openapi.yaml e runbook |

## Cobertura da especificação OpenAPI

| Endpoint | Método | Documentado |
|---|---|---|
| `/health/live` | GET | ✓ |
| `/health/ready` | GET | ✓ |
| `/metrics` | GET | ✓ |
| `/version` | GET | ✓ |
| `/api/v1/files` | POST (upload simples) | ✓ |
| `/api/v1/files` | GET (listar com cursor pagination) | ✓ |
| `/api/v1/files/{id}` | GET (metadados) | ✓ |
| `/api/v1/files/{id}` | DELETE | ✓ |
| `/api/v1/files/{id}/download` | GET | ✓ |
| `/api/v1/files/multipart` | POST (iniciar) | ✓ |
| `/api/v1/files/multipart/{id}/complete` | POST | ✓ |
| `/api/v1/files/multipart/{id}` | DELETE (abortar) | ✓ |

## Runbook cobre

- Setup de ambiente local (Docker Compose)
- Configuração do LogTo M2M (claims, escopos)
- Exemplos cURL para todos os fluxos (upload, list, get, download, delete, multipart)
- Métricas Prometheus e quando alertar
- Troubleshooting: ClamAV indisponível, presigned URL expirada, sessão multipart abandonada, arquivo infectado, JWT 401
- Deploy: health checks para Kubernetes, variáveis obrigatórias para produção, considerações de segurança

## Validação

- `npx @redocly/cli lint openapi.yaml` — **valid** (19 warnings de estilo: operationId ausente, não críticos)
- `go test ./...` — 214 testes passando (sem regressões)

## Telemetry

| Metric | Value |
|---|---|
| IteracoesTotais | 1 |
| ExecucoesImplementer | 1 |
| ExecucoesValidator | 1 |
| FalhasEmValidacao | Não |
