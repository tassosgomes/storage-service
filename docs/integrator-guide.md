# Storage Service — Guia do Integrador

**Base URL:** `https://storage.tasso.dev.br`

---

## Autenticação

Todas as rotas `/api/v1/*` requerem um **Bearer JWT** emitido pelo LogTo.

### Obter um token (M2M)

```bash
curl -s -X POST https://9lcinu.logto.app/oidc/token \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials" \
  -d "client_id=<CLIENT_ID>" \
  -d "client_secret=<CLIENT_SECRET>" \
  -d "scope=storage:read storage:write storage:delete" \
  -d "resource=https://storage.tasso.dev.br"
```

O campo `access_token` da resposta é o Bearer a usar em todas as requisições.

### Claims obrigatórios no JWT

| Claim | Descrição |
|---|---|
| `sub` | Identificador do serviço (preenchido automaticamente pelo LogTo) |
| `tenant_id` | Tenant de isolamento de dados — configurado via JWT Claims customizados no LogTo |
| `scope` | Escopos separados por espaço |

### Escopos disponíveis

| Escopo | Permite |
|---|---|
| `storage:read` | Listar, consultar metadados e baixar arquivos |
| `storage:write` | Upload simples e multipart |
| `storage:delete` | Excluir arquivos |

---

## Ciclo de vida de um arquivo

```
upload → pending_scan → [ClamAV] → clean    ← download disponível
                                  → infected  ← arquivo excluído automaticamente
```

O download retorna **409** enquanto o arquivo está em `pending_scan`. Na prática o scan leva 1–10 segundos dependendo do tamanho.

---

## Endpoints

### Upload simples

`POST /api/v1/files` — `multipart/form-data`, campo `file`, máx 100 MB.

```bash
curl -X POST https://storage.tasso.dev.br/api/v1/files \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/caminho/para/arquivo.pdf"
```

**Resposta 201:**
```json
{
  "id": "01KV3XT3BMMBGQ0KP057ZXTMKX",
  "tenantId": "meu-tenant",
  "originalName": "arquivo.pdf",
  "sizeBytes": 204800,
  "contentType": "application/pdf",
  "status": "pending_scan",
  "createdAt": "2026-06-14T20:40:13Z"
}
```

---

### Consultar metadados

`GET /api/v1/files/{id}`

```bash
curl https://storage.tasso.dev.br/api/v1/files/01KV3XT3BMMBGQ0KP057ZXTMKX \
  -H "Authorization: Bearer $TOKEN"
```

---

### Listar arquivos

`GET /api/v1/files`

```bash
# Primeira página
curl "https://storage.tasso.dev.br/api/v1/files?limit=50&status=clean" \
  -H "Authorization: Bearer $TOKEN"

# Próxima página (use o nextCursor da resposta anterior)
curl "https://storage.tasso.dev.br/api/v1/files?limit=50&after=<nextCursor>" \
  -H "Authorization: Bearer $TOKEN"
```

**Parâmetros de query:**

| Parâmetro | Tipo | Descrição |
|---|---|---|
| `status` | string | Filtrar por status: `pending_scan`, `clean`, `infected`, `deleted` |
| `limit` | int | Itens por página, máx 200 (padrão 50) |
| `after` | string | Cursor de paginação (valor de `nextCursor` da página anterior) |
| `from` | RFC 3339 | Filtrar criados a partir de |
| `to` | RFC 3339 | Filtrar criados até |

---

### Download (presigned URL)

`GET /api/v1/files/{id}/download` — requer status `clean`, retorna URL válida por 15 minutos.

```bash
curl https://storage.tasso.dev.br/api/v1/files/01KV3XT3BMMBGQ0KP057ZXTMKX/download \
  -H "Authorization: Bearer $TOKEN"
```

**Resposta 200:**
```json
{
  "downloadUrl": "https://<bucket>.r2.cloudflarestorage.com/...?X-Amz-Signature=...",
  "expiresAt": "2026-06-14T21:00:00Z"
}
```

A URL pode ser usada diretamente pelo browser ou repassada ao cliente. Não requer autenticação adicional.

**Erros:**

| HTTP | Motivo |
|---|---|
| 404 | Arquivo não existe ou pertence a outro tenant |
| 409 | Arquivo ainda em `pending_scan` — aguarde e tente novamente |

---

### Excluir arquivo

`DELETE /api/v1/files/{id}` — requer escopo `storage:delete`.

```bash
curl -X DELETE https://storage.tasso.dev.br/api/v1/files/01KV3XT3BMMBGQ0KP057ZXTMKX \
  -H "Authorization: Bearer $TOKEN"
```

**Resposta 204** (sem corpo). Remove o objeto do S3 e os metadados do MongoDB.

---

### Upload multipart (arquivos > 100 MB)

Para arquivos grandes divida em partes de 5–16 MB cada.

**Passo 1 — Iniciar sessão:**

```bash
curl -X POST https://storage.tasso.dev.br/api/v1/files/multipart \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "original_name": "video.mp4",
    "content_type": "video/mp4",
    "total_parts": 3,
    "part_size": 5242880
  }'
```

**Resposta 201:**
```json
{
  "sessionId": "01KV...",
  "uploadId": "abc123",
  "presignedUrls": ["https://...part=1", "https://...part=2", "https://...part=3"],
  "expiresAt": "2026-06-14T21:00:00Z"
}
```

**Passo 2 — Enviar cada parte via PUT** (guarde o ETag da resposta de cada PUT):

```bash
curl -X PUT "<presignedUrls[0]>" \
  --upload-file parte1.bin \
  -D - | grep -i etag
```

**Passo 3 — Completar:**

```bash
curl -X POST https://storage.tasso.dev.br/api/v1/files/multipart/<sessionId>/complete \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parts": [
      {"part_number": 1, "etag": "\"a1b2c3d4\""},
      {"part_number": 2, "etag": "\"e5f6a7b8\""},
      {"part_number": 3, "etag": "\"c9d0e1f2\""}
    ]
  }'
```

**Abortar (se necessário):**

```bash
curl -X DELETE https://storage.tasso.dev.br/api/v1/files/multipart/<sessionId> \
  -H "Authorization: Bearer $TOKEN"
```

---

## Testando manualmente com cURL

Salve o token em uma variável e execute os comandos abaixo em sequência:

```bash
# 0. Obter token
TOKEN=$(curl -s -X POST https://9lcinu.logto.app/oidc/token \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=client_credentials" \
  -d "client_id=<CLIENT_ID>" \
  -d "client_secret=<CLIENT_SECRET>" \
  -d "scope=storage:read storage:write storage:delete" \
  -d "resource=https://storage.tasso.dev.br" | python3 -c "import sys,json; print(json.load(sys.stdin)['access_token'])")

# 1. Upload
UPLOAD=$(curl -s -X POST https://storage.tasso.dev.br/api/v1/files \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/tmp/meu-arquivo.txt")
echo $UPLOAD

FILE_ID=$(echo $UPLOAD | python3 -c "import sys,json; print(json.load(sys.stdin)['id'])")
echo "ID: $FILE_ID"

# 2. Aguardar scan (poll até status=clean)
until [ "$(curl -s https://storage.tasso.dev.br/api/v1/files/$FILE_ID \
  -H "Authorization: Bearer $TOKEN" | python3 -c "import sys,json; print(json.load(sys.stdin)['status'])")" = "clean" ]; do
  echo "aguardando scan..."; sleep 3
done
echo "scan concluído!"

# 3. Download
DOWNLOAD_URL=$(curl -s https://storage.tasso.dev.br/api/v1/files/$FILE_ID/download \
  -H "Authorization: Bearer $TOKEN" | python3 -c "import sys,json; print(json.load(sys.stdin)['downloadUrl'])")
echo "URL: $DOWNLOAD_URL"

# 4. Baixar o arquivo
curl -o /tmp/download-resultado.txt "$DOWNLOAD_URL"
cat /tmp/download-resultado.txt

# 5. Excluir
curl -s -o /dev/null -w "DELETE HTTP %{http_code}\n" \
  -X DELETE https://storage.tasso.dev.br/api/v1/files/$FILE_ID \
  -H "Authorization: Bearer $TOKEN"
```

---

## Endpoints de infraestrutura (sem autenticação)

```bash
# Liveness
curl https://storage.tasso.dev.br/health/live

# Readiness (MongoDB, S3, ClamAV)
curl https://storage.tasso.dev.br/health/ready

# Versão
curl https://storage.tasso.dev.br/version

# Métricas Prometheus
curl https://storage.tasso.dev.br/metrics
```

---

## Isolamento por tenant

Cada token carrega o `tenant_id` do LogTo. A API aplica esse filtro em todas as operações:

- Um tenant **nunca vê** arquivos de outro tenant (GET /files, GET /files/{id})
- Tentativa de acessar um arquivo de outro tenant retorna **404** (não 403)
- DELETE em arquivo de outro tenant retorna **404**

---

## Códigos de erro comuns

| HTTP | Motivo | Ação |
|---|---|---|
| 401 | Token ausente, expirado ou inválido | Gerar novo token |
| 403 | Escopo insuficiente (ex: delete sem `storage:delete`) | Solicitar escopo correto no LogTo |
| 404 | Arquivo não existe ou é de outro tenant | Verificar ID e tenant |
| 409 | Arquivo ainda em `pending_scan` | Aguardar e tentar novamente |
| 413 | Arquivo > 100 MB no upload simples | Usar upload multipart |
