---
status: pending
parallelizable: false
blocked_by: ["1.0", "2.0", "4.0", "5.0"]
---

<task_context>
<domain>engine/upload</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>high</complexity>
<dependencies>external_apis|database|http_server</dependencies>
<unblocks>["7.0", "9.0", "10.0", "11.0"]</unblocks>
</task_context>

# Tarefa 6.0: Upload simples de arquivo (POST /api/v1/files)

## Visão Geral

Implementar o endpoint de upload simples, onde o cliente envia o arquivo diretamente para o Storage Service, que valida tamanho máximo (1 GB), autenticação/escopo, gera metadados, faz upload para o backend S3 e enfileira job de scan.

## Requisitos

- Endpoint `POST /api/v1/files` com form-data campo `file`.
- Validar autenticação e escopo `storage:write`.
- Limitar tamanho máximo para 1 GB.
- Gerar ULID público e object key opaca.
- Fazer `PutObject` no backend S3.
- Persistir metadados na coleção `files` com status `pending_scan`.
- Enfileirar job de scan na coleção `scan_jobs`.
- Retornar metadados no contrato padrão JSON.
- Calcular checksum SHA256 opcional (se viável no stream).

## Subtarefas

- [ ] 6.1 Implementar handler `POST /api/v1/files` com parsing multipart.
- [ ] 6.2 Validar tamanho máximo de arquivo (1 GB) e content-type.
- [ ] 6.3 Implementar `UploadService` com geração de ULID/key opaca e upload para S3.
- [ ] 6.4 Implementar `FileRepository` para criação de metadados.
- [ ] 6.5 Implementar criação de `scan_job` na coleção `scan_jobs` (preferencialmente em transação com criação do file).
- [ ] 6.6 Sanitizar `originalName` para evitar path traversal e injeção em headers.
- [ ] 6.7 Testes unitários do UploadService e handler com mocks.
- [ ] 6.8 Testes de integração básicos com MinIO e MongoDB.

## Sequenciamento

- Bloqueado por: 1.0, 2.0, 4.0, 5.0
- Desbloqueia: 7.0, 9.0, 10.0, 11.0
- Paralelizável: Não (depende das camadas base)

## Detalhes de Implementação

O modelo `File` definido na Tech Spec:

```go
type File struct {
    ID               string
    TenantID         string
    OwnerService     string
    Bucket           string
    ObjectKey        string
    OriginalName     string
    SizeBytes        int64
    ContentType      string
    Status           string // pending_scan | clean | infected | deleted
    ScanDetails      string
    ChecksumSHA256   string
    CreatedAt        time.Time
    ScannedAt        *time.Time
}
```

Resposta padrão:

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

## Critérios de Sucesso

- Upload de arquivo pequeno retorna identificador e metadados.
- Arquivos maiores que 1 GB retornam 413 Payload Too Large.
- Metadados são persistidos no MongoDB com status `pending_scan`.
- Job de scan é criado na fila.
- Apenas usuários com escopo `storage:write` podem fazer upload.
- `tenant_id` do metadado corresponde ao claim do token.
