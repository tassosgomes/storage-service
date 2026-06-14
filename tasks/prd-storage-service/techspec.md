# Storage Service — Especificação Técnica

## Resumo Executivo

O Storage Service será implementado como um microsserviço REST em **Go 1.22+**, responsável por abstrair o acesso a um backend **S3‑compatível** (Cloudflare R2, AWS S3, MinIO, Backblaze B2 ou qualquer outro provedor equivalente). Ele mantém metadados dos objetos em **MongoDB**, executa scan antivírus assíncrono via **ClamAV** e delega o armazenamento dos bytes ao backend S3, sem acoplamento a tecnologias on‑premise específicas.

A estratégia de transferência adotada é baseada em **URLs pré‑assinadas de curta duração**: tanto o download quanto as partes do multipart upload são feitas diretamente entre o cliente e o backend S3, reduzindo carga de banda e CPU no Storage Service. O serviço permanece como ponto único de autenticação, autorização, geração de metadados e coordenação do ciclo de vida dos arquivos. A autenticação service‑to‑service é feita com tokens JWT emitidos pelo LogTo, do qual extraímos `tenant_id` e escopos de acesso.

## Arquitetura do Sistema

### Visão Geral dos Componentes

```
┌─────────────────┐      JWT (LogTo)      ┌──────────────────┐
│  Microsserviço  │◄─────────────────────►│  Storage Service │
│     Cliente     │  presigned URLs (S3)  │   (Go REST API)  │
└─────────────────┘                       └────────┬─────────┘
                                                   │
           ┌───────────────────────────────────────┼───────────┐
           │                                       │           │
           ▼                                       ▼           ▼
       ┌──────────────┐                       ┌──────────────┐  ┌──────────┐
       │    MongoDB   │                       │ Backend S3‑  │  │  ClamAV  │
       │  (metadados) │                       │ compatível   │  │ (clamd)  │
       └──────────────┘                       └──────────────┘  └──────────┘
```

**Componentes principais:**

- **API HTTP (Go + chi/echo)**: expõe endpoints REST, valida autenticação/escopo, enforça rate limiting e limites de tamanho.
- **Auth Middleware**: valida JWT do LogTo, extrai `sub` (cliente), `tenant_id` (claim customizada) e `scope`, rejeita requisições não autorizadas. Não lida com permissões de negócio nem identidade de usuários finais.
- **Domain Services**: `UploadService`, `MultipartService`, `DownloadService`, `MetadataService`, `DeleteService`, `ScanService`.
- **Repositories**: acesso ao MongoDB para coleções `files`, `multipart_sessions` e `scan_jobs`.
- **Storage Client**: AWS SDK for Go v2 configurado para endpoint S3 interno (exposto via camada de balanceamento/SSL da infraestrutura).
- **Scan Worker**: worker assíncrono que consome jobs do MongoDB, executa `clamdscan`/`clamd` e atualiza status.
- **Job Queue**: fila leve implementada na coleção `scan_jobs` do MongoDB (status `pending`, `running`, `done`, `failed`), suficiente para o volume projetado (~1.000 arquivos/dia).

### Fluxo de dados

1. **Upload simples**: cliente POST arquivo → Storage Service valida auth/limite → gera ULID e key opaca → faz `PutObject` ao S3 → insere metadados com status `pending_scan` → enfileira scan.
2. **Multipart**: cliente POST `/multipart` para iniciar sessão → recebe `uploadId` e URL por parte → cliente faz PUT direto no S3 para cada parte → POST `/multipart/{id}/complete` finaliza o objeto → metadados são criados → scan enfileirado.
3. **Download**: cliente GET `/files/{id}/download` → autorização e verificação de status `clean` → gera presigned URL (15 min) → cliente baixa direto do S3.
4. **Exclusão**: DELETE `/files/{id}` → verifica propriedade/tenant → `DeleteObject` no S3 → remove metadados.

## Design de Implementação

### Interfaces Principais

```go
// Storage abstrai operações no backend S3.
type Storage interface {
    PutObject(ctx context.Context, key string, body io.Reader, size int64,
        contentType, originalFilename string) error
    DeleteObject(ctx context.Context, key string) error
    HeadObject(ctx context.Context, key string) (*ObjectInfo, error)
    CreateMultipartUpload(ctx context.Context, key, contentType string) (uploadID string, err error)
    CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []CompletedPart) error
    AbortMultipartUpload(ctx context.Context, key, uploadID string) error
    PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32,
        expiry time.Duration) (url string, err error)
    PresignGetObject(ctx context.Context, key string, expiry time.Duration,
        disposition string) (url string, err error)
}

// FileRepository persiste metadados dos arquivos.
type FileRepository interface {
    Create(ctx context.Context, f *File) error
    GetByID(ctx context.Context, id, tenantID string) (*File, error)
    List(ctx context.Context, tenantID string, filter ListFilter) ([]File, error)
    Delete(ctx context.Context, id, tenantID string) error
    UpdateScanStatus(ctx context.Context, id, tenantID, status string, details string) error
}

// Scanner executa scan antivírus em um objeto.
type Scanner interface {
    Scan(ctx context.Context, reader io.Reader) (ScanResult, error)
}
```

### Modelos de Dados

**Entidade `File`:**

```go
type File struct {
    ID               string    // ULID público exposto aos clientes
    TenantID         string
    OwnerService     string    // extraído do claim 'sub' do JWT
    Bucket           string
    ObjectKey        string    // <2-char-prefix>/<ULID>.<ext> (ADR-009)
    OriginalName     string
    SizeBytes        int64
    ContentType      string
    Status           string    // pending_scan | clean | infected | deleted
    ScanDetails      string
    ChecksumSHA256   string
    CreatedAt        time.Time
    ScannedAt        *time.Time
}
```

**Coleção `files` (documento de exemplo):**

```json
{
  "_id": "01HK7P3M4R8XQYZ2N5VTBCDEFG",
  "tenant_id": "arrecadacao",
  "owner_service": "svc-cobranca-prd",
  "bucket": "arrecadacao-cobranca-prd-uploads",
  "object_key": "01/01HK7P3M4R8XQYZ2N5VTBCDEFG.pdf",
  "original_name": "contrato.pdf",
  "size_bytes": 1048576,
  "content_type": "application/pdf",
  "status": "pending_scan",
  "scan_details": "",
  "checksum_sha256": "sha256...",
  "created_at": "2026-06-13T10:00:00Z",
  "scanned_at": null
}
```

**Coleção `multipart_sessions` (documento de exemplo):**

```json
{
  "_id": "0192abc...",
  "upload_id": "upload-id-retornado-pelo-s3",
  "tenant_id": "arrecadacao",
  "owner_service": "svc-cobranca-prd",
  "bucket": "arrecadacao-cobranca-prd-uploads",
  "object_key": "01/01HK7P3M4R8XQYZ2N5VTBCDEFG.pdf",
  "content_type": "application/pdf",
  "original_name": "contrato.pdf",
  "total_parts": 10,
  "status": "started",
  "created_at": "2026-06-13T10:00:00Z",
  "expires_at": "2026-06-20T10:00:00Z"
}
```

**Coleção `scan_jobs` (documento de exemplo):**

```json
{
  "_id": "0192def...",
  "file_id": "01HK7P3M4R8XQYZ2N5VTBCDEFG",
  "status": "pending",
  "attempts": 0,
  "error_message": "",
  "created_at": "2026-06-13T10:00:00Z",
  "updated_at": "2026-06-13T10:00:00Z"
}
```

**Índices obrigatórios:**

| Coleção | Índice | Tipo | Finalidade |
|---------|--------|------|------------|
| `files` | `{ tenant_id: 1, created_at: -1 }` | compound | Listagem por tenant ordenada por data. |
| `files` | `{ tenant_id: 1, status: 1 }` | compound | Filtro por status dentro do tenant. |
| `files` | `{ object_key: 1, bucket: 1 }` | unique | Garantir unicidade da key no bucket. |
| `multipart_sessions` | `{ tenant_id: 1, status: 1, expires_at: 1 }` | compound | Limpeza de sessões expiradas. |
| `scan_jobs` | `{ status: 1, created_at: 1 }` | compound | Consumo ordenado de jobs pendentes. |
| `scan_jobs` | `{ file_id: 1 }` | single | Busca rápida de job por arquivo. |

### Endpoints de API

Todos os endpoints exigem autenticação Bearer (LogTo).

| Método | Caminho | Descrição |
|--------|---------|-----------|
| `POST` | `/api/v1/files` | Upload simples (form-data, campo `file`). Retorna metadados e status `pending_scan`. |
| `POST` | `/api/v1/files/multipart` | Inicia sessão multipart. Body JSON com `fileName`, `contentType`, `totalParts`. Retorna `uploadId` e `presignedUrls` por parte. |
| `POST` | `/api/v1/files/multipart/{id}/complete` | Finaliza multipart. Body JSON com `parts` (`ETag`, `partNumber`). Retorna metadados do arquivo. |
| `DELETE` | `/api/v1/files/multipart/{id}` | Aborta sessão multipart no S3 e remove sessão. |
| `GET` | `/api/v1/files/{id}` | Retorna metadados do arquivo (somente do tenant). |
| `GET` | `/api/v1/files` | Lista arquivos do tenant com paginação (`cursor`) e filtros (`status`, `from`, `to`). |
| `GET` | `/api/v1/files/{id}/download` | Retorna presigned URL para download (15 min). Só permitido se status = `clean`. |
| `DELETE` | `/api/v1/files/{id}` | Remove arquivo do S3 e metadados. |

**Contrato de resposta padrão:**

```json
{
  "id": "01HK7P3M4R8XQYZ2N5VTBCDEFG",
  "tenantId": "arrecadacao",
  "originalName": "contrato.pdf",
  "sizeBytes": 1048576,
  "contentType": "application/pdf",
  "status": "pending_scan",
  "createdAt": "2026-06-13T10:00:00Z"
}
```

## Pontos de Integração

### LogTo (Autenticação)

- O Storage Service atua como **resource server** OAuth2/OIDC.
- Valida JWT via JWKS do LogTo.
- Escopos esperados: `storage:read`, `storage:write`, `storage:delete`.
- Claims obrigatórias:
  - `sub`: identificador do microsserviço caller.
  - `tenant_id`: claim customizada configurada no LogTo por aplicação M2M, representando o tenant ao qual o microsserviço pertence.
- Tokens sem `tenant_id` são rejeitados com 401.
- **O Storage Service não gerencia permissões de negócio nem identidade de usuários finais**. A autorização sobre "Fulano pode acessar doc-123.pdf" é responsabilidade exclusiva do microsserviço de negócio; o Storage Service apenas garante que o microsserviço só veja/arquive arquivos do seu `tenant_id`.

### Backend S3‑compatível

- AWS SDK for Go v2 com `endpoint` apontando para o FQDN interno do provedor S3 (ex.: `https://s3.tasso.dev.br`), configurável por ambiente.
- `region` fixo conforme contrato do provedor (ex.: `us-east-1`, `auto` ou valor arbitrário exigido por SigV4).
- Virtual-hosted style ativado quando suportado pelo provedor; path-style como fallback.
- Retry adaptativo com mínimo 5 tentativas (conforme ADR-014).
- Buckets seguem convenção `<equipe>-<sistema>-<ambiente>-<proposito>` (conforme ADR-002).

### MongoDB

- Driver oficial `go.mongodb.org/mongo-driver/v2` (ou v1 conforme disponibilidade na época da implementação).
- Banco dedicado `storage_service` com coleções `files`, `multipart_sessions` e `scan_jobs`.
- Schema validation opcional no MongoDB para garantir tipos e campos obrigatórios.
- Transações apenas quando necessário (ex.: criação de `file` + `scan_job`); a maioria das operações usa updates atômicos por documento.
- Read concern `majority` e write concern `majority` para consistência em ambiente replicado.

### ClamAV

- Comunicação TCP com `clamd` via biblioteca `github.com/dutchcoders/go-clamd` ou socket local.
- O worker de scan baixa o objeto do S3 via `GetObject` e envia stream para o ClamAV.
- Se infectado: remove objeto no S3, remove metadados, loga evento de segurança.
- Se limpo: atualiza `status` para `clean`.
- Se o ClamAV estiver indisponível: job fica em `error` com retry exponencial (máx. 5 tentativas); arquivo permanece indisponível para download até conclusão.

## Análise de Impacto

| Componente Afetado | Tipo de Impacto | Descrição & Nível de Risco | Ação Requerida |
|--------------------|-----------------|----------------------------|----------------|
| Microsserviços clientes | Nova dependência | Passam a usar Storage Service em vez de S3 direto. Risco baixo — API REST simples. | Documentar SDK/cURL de integração. |
| Backend S3‑compatível | Carga adicional | Downloads/uploads passam a usar presigned URLs; carga de dados sai do Storage Service. Risco baixo. | Monitorar throughput e latência. |
| LogTo | Nova audience/resource server | Configurar escopos `storage:*` e mapear `tenant_id` por cliente. Risco médio. | Coordenar com time de identidade. |
| MongoDB | Nova base de metadados | Requer provisionamento de cluster/replica set, backups e conectividade. Risco médio. | Criar coleções, índices, schema validation e políticas de backup. |
| ClamAV | Nova dependência crítica | Indisponibilidade bloqueia disponibilização de arquivos. Risco médio. | Garantir HA ou fila de retry tolerante. |

## Abordagem de Testes

### Testes Unitários

- Camada de domínio (`UploadService`, `DeleteService`, `ScanService`) com repositórios e storage mockados.
- Middleware de autenticação com JWTs de teste.
- Geração de keys opacas e ULIDs.
- Validação de limites de tamanho (1 GB) e tipos MIME.

### Testes de Integração

- Localização: `tests/integration/`.
- Containers via Testcontainers:
  - MongoDB para metadados.
  - MinIO como backend S3-compatível.
  - ClamAV (`clamav/clamav`) para scan real.
- Cenários:
  - upload simples → metadados → scan → download.
  - multipart upload completo e abortado.
  - download rejeitado enquanto status != `clean`.
  - exclusão remove objeto do S3 e metadados.
  - isolamento entre tenants.

## Sequenciamento de Desenvolvimento

### Ordem de Construção

1. **Bootstrap e infraestrutura**: setup do projeto Go, configuração, MongoDB, criação de coleções/índices, containerização.
2. **Autenticação**: middleware JWT, integração com LogTo, extração de `tenant_id` e escopos.
3. **Upload simples + metadados**: endpoint `POST /files`, repository, storage client, geração de ULID/key opaca.
4. **Download por presigned URL**: endpoint `GET /files/{id}/download` e validação de status.
5. **Multipart upload**: iniciação, presigned URLs por parte, finalização e abort.
6. **Scan assíncrono**: worker, integração ClamAV, transições de status e remoção de infectados.
7. **Listagem, exclusão e observabilidade**: endpoints de metadados, delete, métricas, logs e tracing.
8. **Testes de integração e documentação**: contratos OpenAPI, exemplos de uso e runbook.

### Dependências Técnicas

- Endpoint S3‑compatível provisionado para o ambiente (FQDN, credenciais e buckets).
- MongoDB provisionado com banco `storage_service`, usuário e replica set (mesmo que single-node para dev/hml).
- Instância ClamAV (`clamd`) acessível pela rede do serviço.
- LogTo configurado com resource server, escopos e claims `tenant_id`.
- Rede interna permitindo acesso ao endpoint S3 a partir do Storage Service e dos clientes.

## Monitoramento e Observabilidade

- **Métricas Prometheus** expostas em `/metrics`:
  - `storage_request_total{method, path, status}`
  - `storage_s3_operation_total{operation, bucket, status}`
  - `storage_scan_total{status}`
  - `storage_file_size_bytes{operation}` histograma
  - `storage_scan_duration_seconds` histograma
- **Logs estruturados JSON** com: `trace_id`, `request_id` (S3), `tenant_id`, `file_id`, `operation`, `duration_ms`.
- **Tracing OpenTelemetry** propagado via W3C Trace Context.
- **Health checks**:
  - `/health/live`: aplicação viva.
  - `/health/ready`: MongoDB (`ping`), S3 (HeadBucket) e ClamAV respondendo.
- **Alertas sugeridos**:
  - Taxa de erro S3 > 5% por 5 min.
  - Scan falhando por > 10 min.
  - Latência p99 de upload/download > 5s por 10 min.

## Considerações Técnicas

### Decisões Principais

1. **Go 1.22+ com AWS SDK for Go v2**: performance, tipagem forte e alinhamento com ADR-010.
2. **`tenant_id` via claim customizada no JWT do LogTo**: cada aplicação M2M é cadastrada com um `tenant_id` fixo. É a forma mais simples, auditável e self-contained. O Storage Service não mantém mapeamento de serviço para tenant.
3. **Storage Service ignorante de regras de negócio**: o serviço autoriza apenas o microsserviço caller e isola por tenant. Permissões granulares ("usuário X pode acessar arquivo Y") ficam no microsserviço de negócio.
4. **Presigned URLs para transferência de bytes**: evita proxy de grandes volumes, reduz custo do serviço e escala com o backend S3 (ADR-012/013).
5. **Key opaca com ULID**: segue ADR-009; nome original preservado em metadados e `Content-Disposition`.
6. **Fila de scan em MongoDB**: a coleção `scan_jobs` funciona como fila leve via queries periódicas de `findAndModify` (`status: pending`), suficiente para o volume projetado (~1.000 arquivos/dia) e evita adicionar infra de message broker.

### Riscos Conhecidos

| Risco | Mitigação |
|-------|-----------|
| ClamAV indisponível | Retry com backoff; arquivo permanece indisponível para download; alerta crítico. |
| Presigned URL vazada | TTL curto (15 min padrão, máx. 1 hora); log de geração; TLS obrigatório. |
| Multipart abandonado | Lifecycle rule de 7 dias no bucket (ADR-005); endpoint de abort explícito. |
| Clock skew causando 403 | NTP nos nodes; logs de `SignatureDoesNotMatch` (ADR-014). |
| Throttling no S3 | Retry adaptativo; rate limiting por tenant no API gateway/serviço. |

### Requisitos Especiais

- **Rate limiting**: por `tenant_id` e por `client_id` para evitar abuso. Sugestão: 100 uploads/hora por tenant, 1.000 downloads/hora.
- **Tamanho máximo**: 1 GB por arquivo no upload simples; multipart até 1 GB total, partes de 16 MB.
- **TLS 1.2+** em todas as comunicações; tokens e credenciais nunca logados.
- **Sanitização de metadados**: validar `originalName` para evitar path traversal e injeção em headers.

### Conformidade com Padrões

- Segue ADR-001 a ADR-015 do repositório (isolamento por SVM, nomenclatura de buckets/prefixos, identidade, retenção, tagging, observabilidade, SDK oficial, multipart, presigned URLs, retry e erros).
- Não há `AGENTS.md`, `.rules` ou padrões de código formais no projeto; esta spec propõe adotar convenções Go idiomaticas, lint (`golangci-lint`), testes com cobertura mínima de 70% e commits semânticos.

## Questões em Aberto / Follow-ups

- Definir valores permitidos de `tenant_id` e processo de cadastro das aplicações M2M no LogTo com a claim customizada.
- Confirmar nome do bucket padrão do Storage Service (ex.: `shared-storage-<ambiente>-uploads`) e regras de lifecycle no provedor S3.
- Definir se haverá rate limiting no API Gateway ou dentro do serviço.
- Decidir estratégia de deploy (Kubernetes com HPA? VM?)
- Avaliar necessidade de cache de metadados (Redis) se a latência do MongoDB se tornar gargalo.
