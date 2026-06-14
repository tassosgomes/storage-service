---
status: pending
parallelizable: false
blocked_by: ["2.0", "4.0", "5.0", "6.0"]
---

<task_context>
<domain>engine/download</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>medium</complexity>
<dependencies>external_apis|database|http_server</dependencies>
<unblocks>["13.0"]</unblocks>
</task_context>

# Tarefa 7.0: Download por presigned URL (GET /api/v1/files/{id}/download)

## Visão Geral

Implementar o endpoint de download que, dado um identificador de arquivo, verifica autenticação, tenant, status do scan e gera uma URL pré-assinada de curta duração (15 minutos) para o cliente baixar o arquivo diretamente do backend S3.

## Requisitos

- Endpoint `GET /api/v1/files/{id}/download`.
- Validar autenticação e escopo `storage:read`.
- Verificar que o arquivo pertence ao tenant autenticado.
- Rejeitar download se status for diferente de `clean` (HTTP 409 ou 403).
- Gerar presigned URL com TTL de 15 minutos.
- Retornar URL no JSON ou redirecionar 302 (decidir contrato e documentar).
- Incluir `Content-Disposition` baseado no `originalName` sanitizado.

## Subtarefas

- [ ] 7.1 Implementar handler `GET /api/v1/files/{id}/download`.
- [ ] 7.2 Implementar `DownloadService` com busca de metadados e validação de status.
- [ ] 7.3 Integrar geração de presigned URL via cliente S3.
- [ ] 7.4 Garantir isolamento por tenant (arquivo só é encontrado se `tenant_id` coincidir).
- [ ] 7.5 Definir e implementar contrato de resposta (`{ "downloadUrl": "...", "expiresAt": "..." }` ou redirect 302).
- [ ] 7.6 Sanitizar `Content-Disposition` para evitar injeção.
- [ ] 7.7 Testes unitários do DownloadService e handler.
- [ ] 7.8 Testes de integração validando rejeição de arquivos `pending_scan`.

## Sequenciamento

- Bloqueado por: 2.0, 4.0, 5.0, 6.0
- Desbloqueia: 13.0
- Paralelizável: Não (depende de upload e storage)

## Detalhes de Implementação

A Tech Spec adota a estratégia de URLs pré-assinadas de curta duração. O download só é permitido quando `status == clean`. TTL padrão é 15 minutos. A URL é gerada pelo Storage Service mas o download do conteúdo ocorre diretamente entre o cliente e o backend S3.

## Critérios de Sucesso

- Arquivo com status `clean` retorna presigned URL válida.
- Arquivo com status `pending_scan` retorna erro (409 Conflict).
- Arquivo inexistente ou de outro tenant retorna 404.
- URL expira após o TTL configurado.
- Apenas usuários com escopo `storage:read` podem baixar.
- Contrato de resposta está documentado.
