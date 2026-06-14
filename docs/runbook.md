# Storage Service — Runbook

## 1. Setup de Ambiente Local

### Pré-requisitos

- Docker + Docker Compose
- Go 1.22+
- `mc` (MinIO Client, opcional para administração S3)

### Subindo dependências

```bash
# MongoDB + MinIO + ClamAV
docker compose up -d mongo minio clamav
```

**MinIO**: http://localhost:9001 (usuário: `minioadmin`, senha: `minioadmin`)

Crie o bucket manualmente via UI ou:
```bash
mc alias set local http://localhost:9000 minioadmin minioadmin
mc mb local/storage-dev
```

### Variáveis de ambiente mínimas

```env
ENVIRONMENT=dev
SERVER_PORT=8080

AUTH_JWKS_URL=https://<seu-logto>.logto.app/oidc/jwks

MONGODB_URI=mongodb://localhost:27017
MONGODB_DATABASE=storage_service

S3_ENDPOINT=http://localhost:9000
S3_REGION=us-east-1
S3_ACCESS_KEY_ID=minioadmin
S3_SECRET_ACCESS_KEY=minioadmin
S3_BUCKET=storage-dev
S3_USE_PATH_STYLE=true

CLAMAV_ADDRESS=localhost:3310
CLAMAV_TIMEOUT=30s

# Opcional (tracing)
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_TRACE_SAMPLE_RATE=1.0
```

### Rodando o servidor

```bash
go run ./cmd/server
```

---

## 2. Configuração do LogTo (M2M)

1. Acesse o Console do LogTo.
2. Crie um **Application** do tipo **Machine-to-Machine**.
3. Em **Permissions**, adicione os escopos:
   - `storage:read`
   - `storage:write`
   - `storage:delete`
4. Copie o **App ID** e **App Secret**.
5. Configure o claim `tenant_id` no token usando **JWT claims** personalizados do LogTo:
   ```json
   {
     "tenant_id": "{{your_tenant_id}}"
   }
   ```
6. Defina `AUTH_JWKS_URL` como a URL JWKS do seu tenant LogTo (ex: `https://<your-logto>.logto.app/oidc/jwks`).

### Obtendo um token de teste

```bash
curl -X POST https://<your-logto>.logto.app/oidc/token \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials&client_id=<APP_ID>&client_secret=<APP_SECRET>&scope=storage:read+storage:write+storage:delete"
```

---

## 3. Exemplos de uso com cURL

Defina `TOKEN` com um JWT válido do LogTo.

### Upload simples

```bash
curl -X POST http://localhost:8080/api/v1/files \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/documento.pdf"
```

### Listar arquivos

```bash
curl http://localhost:8080/api/v1/files \
  -H "Authorization: Bearer $TOKEN"

# Com filtros
curl "http://localhost:8080/api/v1/files?status=clean&limit=20&after=CURSOR_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### Metadados de um arquivo

```bash
curl http://localhost:8080/api/v1/files/{id} \
  -H "Authorization: Bearer $TOKEN"
```

### Download (presigned URL)

```bash
curl http://localhost:8080/api/v1/files/{id}/download \
  -H "Authorization: Bearer $TOKEN"
# Resposta: { "downloadUrl": "https://...", "expiresAt": "..." }
```

### Excluir arquivo

```bash
curl -X DELETE http://localhost:8080/api/v1/files/{id} \
  -H "Authorization: Bearer $TOKEN"
```

### Multipart upload (passo a passo)

**1. Iniciar sessão**
```bash
SESSION=$(curl -X POST http://localhost:8080/api/v1/files/multipart \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"original_name":"video.mp4","content_type":"video/mp4","total_parts":2,"part_size":5242880}')

SESSION_ID=$(echo $SESSION | jq -r .sessionId)
URL_PART1=$(echo $SESSION | jq -r '.presignedUrls[0]')
URL_PART2=$(echo $SESSION | jq -r '.presignedUrls[1]')
```

**2. Fazer upload de cada parte (diretamente para S3)**
```bash
ETAG1=$(curl -X PUT "$URL_PART1" --upload-file part1.bin -D - | grep -i ETag | awk '{print $2}' | tr -d '\r')
ETAG2=$(curl -X PUT "$URL_PART2" --upload-file part2.bin -D - | grep -i ETag | awk '{print $2}' | tr -d '\r')
```

**3. Completar upload**
```bash
curl -X POST http://localhost:8080/api/v1/files/multipart/$SESSION_ID/complete \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"parts\":[{\"part_number\":1,\"etag\":\"$ETAG1\"},{\"part_number\":2,\"etag\":\"$ETAG2\"}]}"
```

**Abortar upload (se necessário)**
```bash
curl -X DELETE http://localhost:8080/api/v1/files/multipart/$SESSION_ID \
  -H "Authorization: Bearer $TOKEN"
```

---

## 4. Métricas e Alertas

Acesse `/metrics` para métricas no formato Prometheus.

| Métrica | Tipo | Quando alertar |
|---|---|---|
| `storage_request_total{status="5xx"}` | Counter | Taxa > 1% das requisições |
| `storage_scan_total{status="infected"}` | Counter | Qualquer incremento → investigar |
| `storage_scan_total{status="failed"}` | Counter | Taxa > 5% dos scans |
| `storage_scan_duration_seconds_p99` | Histogram | > 60s sugere clamd sobrecarregado |

### Dashboards recomendados

Importe o dashboard `docs/grafana-dashboard.json` no Grafana (a ser gerado com base nas métricas acima).

---

## 5. Troubleshooting

### ClamAV indisponível

**Sintoma**: Scan jobs ficam em `pending` indefinidamente, arquivos nunca ficam `clean`.

**Diagnóstico**:
```bash
curl http://localhost:8080/health/ready
# { "status": "not ready", "checks": {"clamav": "unreachable"} }
```

**Ação**: Verifique se o daemon clamd está rodando e acessível no endereço configurado em `CLAMAV_ADDRESS`.

---

### Presigned URL expirada

**Sintoma**: Download ou parte de multipart retorna `403 Forbidden` do S3.

**Causa**: A URL pré-assinada expirou (TTL: 15 min para download, 7 dias para multipart).

**Ação**:
- Para download: chame `/api/v1/files/{id}/download` novamente para obter uma nova URL.
- Para multipart: abort a sessão e inicie uma nova.

---

### Sessão multipart abandonada

**Sintoma**: Sessões no status `pending` sem atividade por mais de 7 dias.

**Diagnóstico**:
```js
// MongoDB
db.multipart_sessions.find({ status: "pending", created_at: { $lt: new Date(Date.now() - 7*24*60*60*1000) } })
```

**Ação**: Faça o abort via API (`DELETE /api/v1/files/multipart/{sessionId}`) ou diretamente via MongoDB + S3 AbortMultipartUpload. Configure um job cron para limpar sessões expiradas.

---

### Arquivo infectado detectado

**Sintoma**: Log de `ERROR scan: MALWARE DETECTED` com `file_id` e `virus_name`.

**Ação**:
1. O objeto S3 já foi removido automaticamente.
2. O status do arquivo foi atualizado para `infected` no MongoDB.
3. Notifique o tenant sobre o arquivo rejeitado se necessário.
4. Revise o log de segurança para determinar a fonte.

---

### Token JWT rejeitado (401)

**Sintoma**: Requisições retornam `401 Unauthorized`.

**Diagnóstico**:
1. Verifique se o token não expirou.
2. Verifique se o `tenant_id` claim está presente.
3. Verifique se `AUTH_JWKS_URL` está acessível (`curl $AUTH_JWKS_URL`).
4. Certifique-se de que o token foi emitido pelo mesmo issuer configurado.

---

## 6. Deploy

### Health checks para Kubernetes

```yaml
livenessProbe:
  httpGet:
    path: /health/live
    port: 8080
  initialDelaySeconds: 5
  periodSeconds: 10

readinessProbe:
  httpGet:
    path: /health/ready
    port: 8080
  initialDelaySeconds: 10
  periodSeconds: 15
  failureThreshold: 3
```

### Variáveis obrigatórias para produção

| Variável | Descrição |
|---|---|
| `AUTH_JWKS_URL` | URL pública do JWKS do LogTo |
| `MONGODB_URI` | URI completa com credenciais |
| `S3_ENDPOINT` | Endpoint do backend S3 (Cloudflare R2, AWS S3, etc.) |
| `S3_ACCESS_KEY_ID` | Chave de acesso S3 |
| `S3_SECRET_ACCESS_KEY` | Chave secreta S3 |
| `S3_BUCKET` | Nome do bucket |
| `CLAMAV_ADDRESS` | `host:port` do daemon clamd |

### Segurança

- Nunca logue tokens JWT, credenciais S3, presigned URLs completas ou `SECRET_ACCESS_KEY`.
- Todas as secrets devem ser injetadas via Kubernetes Secrets ou Vault.
- O S3 bucket deve ter ACL privado — todo acesso é via presigned URLs.
