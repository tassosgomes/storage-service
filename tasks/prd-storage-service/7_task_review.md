# Task 7.0 Review — Download por Presigned URL

## Resultado da Validação

**Status: APROVADO**

## Checklist de Validação

### Build e Testes
- [x] `go build ./...` — zero erros
- [x] `go test ./... -race` — 119 testes passam em 11 pacotes
- [x] `gofmt -l` — zero arquivos mal formatados

### Conformidade com a Task

- [x] 7.1 — `download.Service` implementado em `internal/download/service.go`
- [x] 7.2 — `ErrNotFound` retornado quando `files.GetByID` retorna `nil, nil`
- [x] 7.3 — `*ErrNotClean{Status}` retornado quando status ≠ `clean`
- [x] 7.4 — `PresignGetObject` chamado com TTL padrão de 15 minutos quando `Request.TTL == 0`
- [x] 7.5 — `buildContentDisposition` escapa `"` e remove CR/LF
- [x] 7.6 — `GET /api/v1/files/{id}/download` registrado no router via `RegisterFileRoutes`
- [x] 7.7 — Handler mapeia: `ErrNotFound→404`, `*ErrNotClean→409`, outros erros→500
- [x] 7.8 — `DownloadHandler` wired em `cmd/server/main.go`

### Testes Unitários (13 serviço + 7 handler = 20 testes novos)

**`internal/download/service_test.go`** (13 testes):
- `TestService_Download_Clean` — caminho feliz com TTL padrão
- `TestService_Download_CustomTTL` — TTL customizado propagado para presigner
- `TestService_Download_NotFound` — nil file → ErrNotFound
- `TestService_Download_WrongTenant` — isolamento por tenant
- `TestService_Download_PendingScan` — status pending_scan → *ErrNotClean
- `TestService_Download_Infected` — status infected → *ErrNotClean
- `TestService_Download_Deleted` — status deleted → *ErrNotClean
- `TestService_Download_PresignError` — erro do presigner propagado
- `TestService_Download_DefaultTTL` — TTL 0 usa defaultTTL (15m)
- `TestBuildContentDisposition` — escaping de quotes, stripping de CR/LF

**`internal/api/download_handler_test.go`** (7 testes):
- `TestDownloadHandler_Success` — 200 com JSON válido
- `TestDownloadHandler_TenantPropagated` — tenant e fileID propagados para serviço
- `TestDownloadHandler_NoAuthContext` — sem AuthContext → 401
- `TestDownloadHandler_NotFound` — ErrNotFound → 404
- `TestDownloadHandler_PendingScan` — *ErrNotClean → 409
- `TestDownloadHandler_InternalError` — erro genérico → 500
- `TestDownloadHandler_ResponseFormat` — Content-Type: application/json

### Segurança
- `Content-Disposition` injection prevenida via escaping de `"` e stripping de CR/LF
- TenantID propagado para todos os lookups (isolamento multi-tenant)
- Presigned URL gerada no S3, nunca armazenada ou logada
- Autenticação verificada antes de qualquer lookup

### Design
- `storagePresigner` interface minimal (só `PresignGetObject`) permite mock sem SDK
- `ErrNotClean` como tipo ponteiro para compatibilidade com `errors.As`
- `RegisterFileRoutes` atualizado com assinatura `(authMW, fileHandler, downloadHandler)` — ambos os handlers no mesmo grupo auth

## Problemas Identificados

Zero Defects Identified
Iterações até estabilização: 1

## Telemetria

- IteracoesTotais: 1
- ExecucoesImplementer: 1
- ExecucoesValidator: 1
- FalhasEmValidacao: Não
