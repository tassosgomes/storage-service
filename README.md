# Storage Service

Microsserviço de armazenamento de objetos para o MCAD. Expõe uma API REST para upload, download, metadados e scan de antivírus, com backend S3-compatível.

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
