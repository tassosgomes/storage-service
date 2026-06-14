---
status: pending
parallelizable: false
blocked_by: ["2.0", "5.0", "6.0"]
---

<task_context>
<domain>engine/metadata</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>medium</complexity>
<dependencies>database|http_server</dependencies>
<unblocks>["13.0"]</unblocks>
</task_context>

# Tarefa 9.0: Consulta e listagem de metadados (GET /api/v1/files)

## Visão Geral

Implementar os endpoints de consulta de metadados: busca por identificador único e listagem paginada por tenant com filtros por status e intervalo de datas.

## Requisitos

- Endpoint `GET /api/v1/files/{id}` para consultar metadados de um arquivo.
- Endpoint `GET /api/v1/files` para listar arquivos do tenant.
- Validar autenticação e escopo `storage:read`.
- Garantir isolamento por tenant em ambos os endpoints.
- Listagem com paginação por cursor.
- Filtros: `status`, `from`, `to` (data de criação).
- Ordenação padrão por `created_at` descendente.
- Retornar contrato padrão JSON.

## Subtarefas

- [ ] 9.1 Implementar handler `GET /api/v1/files/{id}`.
- [ ] 9.2 Implementar handler `GET /api/v1/files` com query params.
- [ ] 9.3 Implementar `MetadataService` com métodos GetByID e List.
- [ ] 9.4 Implementar paginação por cursor no `FileRepository`.
- [ ] 9.5 Implementar filtros por status e intervalo de datas.
- [ ] 9.6 Garantir que arquivos só sejam retornados se `tenant_id` coincidir.
- [ ] 9.7 Testes unitários do MetadataService.
- [ ] 9.8 Testes de integração validando isolamento entre tenants.

## Sequenciamento

- Bloqueado por: 2.0, 5.0, 6.0
- Desbloqueia: 13.0
- Paralelizável: Não (depende de banco, auth e existência de metadados)

## Detalhes de Implementação

O `FileRepository` deve expor:

```go
type FileRepository interface {
    GetByID(ctx context.Context, id, tenantID string) (*File, error)
    List(ctx context.Context, tenantID string, filter ListFilter) ([]File, error)
    // ... métodos de outras tarefas
}
```

A listagem deve usar o índice composto `{ tenant_id: 1, created_at: -1 }`. Paginação por cursor é preferível a offset para performance e consistência.

## Critérios de Sucesso

- Consulta por ID retorna metadados apenas do tenant autenticado.
- Listagem retorna apenas arquivos do tenant.
- Filtros por status e datas funcionam corretamente.
- Paginação por cursor não duplica nem omite resultados.
- Arquivo de outro tenant retorna 404 na consulta por ID.
