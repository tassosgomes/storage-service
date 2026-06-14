# Storage Service

Microsserviço REST em Go para armazenamento de objetos. Abstrai um backend S3-compatível (MinIO / Cloudflare R2 / AWS S3), mantém metadados em MongoDB, executa scan antivírus assíncrono via ClamAV e usa URLs pré-assinadas para upload/download direto pelo cliente.

## Documentação

| Recurso | Path |
|---|---|
| Especificação OpenAPI 3 | [`openapi.yaml`](openapi.yaml) |
| Runbook (deploy, troubleshooting, alertas) | [`docs/runbook.md`](docs/runbook.md) |

## Endpoints

| Método | Path | Descrição | Escopo |
|---|---|---|---|
| `POST` | `/api/v1/files` | Upload simples | `storage:write` |
| `GET` | `/api/v1/files` | Listar arquivos (cursor pagination) | `storage:read` |
| `GET` | `/api/v1/files/{id}` | Metadados de um arquivo | `storage:read` |
| `GET` | `/api/v1/files/{id}/download` | URL pré-assinada de download | `storage:read` |
| `DELETE` | `/api/v1/files/{id}` | Excluir arquivo | `storage:delete` |
| `POST` | `/api/v1/files/multipart` | Iniciar multipart upload | `storage:write` |
| `POST` | `/api/v1/files/multipart/{id}/complete` | Completar multipart upload | `storage:write` |
| `DELETE` | `/api/v1/files/multipart/{id}` | Abortar multipart upload | `storage:write` |
| `GET` | `/health/live` | Liveness probe | — |
| `GET` | `/health/ready` | Readiness probe (MongoDB + S3 + ClamAV) | — |
| `GET` | `/metrics` | Prometheus metrics | — |

## Ambiente de Desenvolvimento Local (Docker)

O projeto inclui um `docker-compose.yml` com todas as dependências necessárias para desenvolvimento local:

- **MongoDB** (porta 27017) — metadados dos arquivos
- **MinIO** (porta 9002/9003) — backend S3-compatível
- **ClamAV** (porta 3310) — scan de antivírus
- **Storage Service** (porta 8080) — aplicação Go

### Subir o ambiente

```bash
make docker-up
# ou
make docker-build && docker compose up -d
```

### Verificar health checks

```bash
curl http://localhost:8080/health/live
curl http://localhost:8080/health/ready
```

### Acessar os serviços

- API do Storage Service: http://localhost:8080
- Console MinIO: http://localhost:9003 (minioadmin / minioadmin)
- MongoDB: mongodb://localhost:27017
- ClamAV: localhost:3310

### Derrubar o ambiente

```bash
make docker-down
```

### Ver logs

```bash
make docker-logs
```

## Build e Testes

```bash
make build      # Compila o binário local
make test       # Executa os testes com race detector
make lint       # Executa golangci-lint
make fmt        # Formata o código
make clean      # Limpa artefatos de build
```

## Container

O Dockerfile é multi-stage, produzindo uma imagem Alpine mínima (~52MB) com usuário não-root (`appuser`).

```bash
make docker-build
# ou
docker build -t storage-service .
```

## Dependências

- Go 1.25+
- Docker e Docker Compose
- Make
