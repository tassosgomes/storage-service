---
status: pending
parallelizable: true
blocked_by: ["1.0"]
---

<task_context>
<domain>engine/storage</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>high</complexity>
<dependencies>external_apis</dependencies>
<unblocks>["6.0", "7.0", "8.0", "10.0", "11.0"]</unblocks>
</task_context>

# Tarefa 4.0: Cliente S3-compatível com retry e presigned URLs

## Visão Geral

Implementar o cliente de armazenamento que abstrai operações no backend S3-compatível (R2, S3, MinIO, etc.), incluindo upload, download via presigned URL, multipart upload, abort e retry adaptativo conforme ADR-014.

## Requisitos

- Configurar AWS SDK for Go v2 com endpoint, region, credenciais e virtual/path-style conforme provedor.
- Implementar interface `Storage` com todas as operações definidas na Tech Spec.
- Suportar retry adaptativo com no mínimo 5 tentativas.
- Gerar keys opacas no formato `<2-char-prefix>/<ULID>.<ext>` conforme ADR-009.
- Implementar geração de presigned URLs para upload de partes e download.
- Implementar verificação de existência via HeadObject.

## Subtarefas

- [ ] 4.1 Configurar AWS SDK for Go v2 com endpoint S3 interno, credenciais e region.
- [ ] 4.2 Implementar `PutObject`, `DeleteObject`, `HeadObject`.
- [ ] 4.3 Implementar `CreateMultipartUpload`, `CompleteMultipartUpload`, `AbortMultipartUpload`.
- [ ] 4.4 Implementar `PresignUploadPart` e `PresignGetObject` com TTL configurável.
- [ ] 4.5 Implementar geração de object key opaca com ULID e prefixo de 2 caracteres.
- [ ] 4.6 Configurar retry adaptativo com mínimo 5 tentativas e logging de falhas.
- [ ] 4.7 Testes unitários com mock do S3 (ou MinIO via testcontainers).

## Sequenciamento

- Bloqueado por: 1.0
- Desbloqueia: 6.0, 7.0, 8.0, 10.0, 11.0
- Paralelizável: Sim (após o bootstrap)

## Detalhes de Implementação

A interface `Storage` definida na Tech Spec:

```go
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
```

O endpoint S3 é configurável por ambiente. Buckets seguem convenção `<equipe>-<sistema>-<ambiente>-<proposito>`.

## Critérios de Sucesso

- Cliente S3 conecta e executa operações em MinIO local.
- Presigned URLs são geradas com TTL configurável (padrão 15 minutos).
- Retry executa pelo menos 5 tentativas em falhas transientes.
- Object keys seguem o padrão `<2-char-prefix>/<ULID>.<ext>`.
- Testes unitários cobrem put, get presigned, delete e multipart.
