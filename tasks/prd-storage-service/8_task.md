---
status: pending
parallelizable: false
blocked_by: ["2.0", "4.0", "5.0"]
---

<task_context>
<domain>engine/upload</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>high</complexity>
<dependencies>external_apis|database|http_server</dependencies>
<unblocks>["13.0"]</unblocks>
</task_context>

# Tarefa 8.0: Multipart upload (iniciar, completar e abortar)

## Visão Geral

Implementar o fluxo completo de multipart upload: iniciação da sessão, geração de presigned URLs por parte, finalização do objeto no S3 e persistência de metadados, além do endpoint de aborto para limpar sessões pendentes.

## Requisitos

- Endpoint `POST /api/v1/files/multipart` para iniciar sessão.
- Endpoint `POST /api/v1/files/multipart/{id}/complete` para finalizar.
- Endpoint `DELETE /api/v1/files/multipart/{id}` para abortar.
- Validar autenticação e escopo `storage:write`.
- Limitar tamanho total a 1 GB e partes a 16 MB.
- Gerar ULID/key opaca na iniciação.
- Criar sessão multipart no S3 e persistir `multipart_sessions`.
- Retornar `uploadId` e array de presigned URLs por parte.
- Na finalização, receber `ETag` e `partNumber` de cada parte, completar no S3, criar metadados e enfileirar scan.
- No aborto, chamar `AbortMultipartUpload` no S3 e remover sessão local.

## Subtarefas

- [ ] 8.1 Implementar handler `POST /api/v1/files/multipart` (iniciar sessão).
- [ ] 8.2 Implementar `MultipartService` com criação de sessão e geração de presigned URLs por parte.
- [ ] 8.3 Implementar repositório `MultipartSessionRepository`.
- [ ] 8.4 Implementar handler `POST /api/v1/files/multipart/{id}/complete`.
- [ ] 8.5 Implementar handler `DELETE /api/v1/files/multipart/{id}` (abort).
- [ ] 8.6 Validar número de partes, tamanho por parte e total.
- [ ] 8.7 Garantir que finalização e aborto verifiquem tenant da sessão.
- [ ] 8.8 Criar metadados do arquivo e enfileirar scan ao completar.
- [ ] 8.9 Testes unitários do MultipartService.
- [ ] 8.10 Testes de integração completando e abortando multipart em MinIO.

## Sequenciamento

- Bloqueado por: 2.0, 4.0, 5.0
- Desbloqueia: 13.0
- Paralelizável: Não (depende de storage, auth e banco)

## Detalhes de Implementação

Documento de sessão multipart:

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

A sessão expira em 7 dias. O cliente faz PUT diretamente no S3 para cada presigned URL de parte.

## Critérios de Sucesso

- Sessão multipart é iniciada e retorna `uploadId` + presigned URLs.
- Finalização correta combina as partes e cria metadados do arquivo.
- Aborto remove a sessão no S3 e no MongoDB.
- Arquivos maiores que 1 GB ou partes maiores que 16 MB são rejeitados.
- Apenas o tenant dono da sessão pode completá-la ou abortá-la.
