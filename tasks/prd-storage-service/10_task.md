---
status: pending
parallelizable: false
blocked_by: ["2.0", "4.0", "5.0", "6.0"]
---

<task_context>
<domain>engine/lifecycle</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>medium</complexity>
<dependencies>external_apis|database|http_server</dependencies>
<unblocks>["13.0"]</unblocks>
</task_context>

# Tarefa 10.0: Exclusão de arquivo (DELETE /api/v1/files/{id})

## Visão Geral

Implementar o endpoint de exclusão de arquivo, garantindo que apenas o microsserviço proprietário do arquivo (mesmo tenant) possa solicitá-la. A exclusão remove o objeto do backend S3 e os metadados do MongoDB.

## Requisitos

- Endpoint `DELETE /api/v1/files/{id}`.
- Validar autenticação e escopo `storage:delete`.
- Verificar que o arquivo pertence ao tenant autenticado.
- Executar `DeleteObject` no S3.
- Remover metadados da coleção `files`.
- Remover job de scan pendente associado, se existir.
- Retornar 204 No Content em caso de sucesso.
- Retornar 404 se o arquivo não existir ou não pertencer ao tenant.

## Subtarefas

- [ ] 10.1 Implementar handler `DELETE /api/v1/files/{id}`.
- [ ] 10.2 Implementar `DeleteService` com verificação de tenant e remoção no S3.
- [ ] 10.3 Implementar remoção de metadados no `FileRepository`.
- [ ] 10.4 Implementar cancelamento/remoção de job de scan associado.
- [ ] 10.5 Garantir que a remoção no S3 ocorra antes ou de forma atômica com a remoção dos metadados.
- [ ] 10.6 Tratar cenários onde o objeto já não existe no S3 (idempotência).
- [ ] 10.7 Testes unitários do DeleteService.
- [ ] 10.8 Testes de integração validando exclusão e isolamento entre tenants.

## Sequenciamento

- Bloqueado por: 2.0, 4.0, 5.0, 6.0
- Desbloqueia: 13.0
- Paralelizável: Não (depende de storage, auth, banco e upload)

## Detalhes de Implementação

A Tech Spec define que o controle de acesso é por escopo/tenant. O Storage Service não mantém controle granular de propriedade por microsserviço, apenas por tenant. A exclusão deve remover tanto o objeto no S3 quanto os metadados. Se o job de scan ainda estiver pendente, ele deve ser removido ou marcado como cancelado.

## Critérios de Sucesso

- Exclusão remove objeto do S3 e metadados do MongoDB.
- Arquivo de outro tenant retorna 404.
- Escopo `storage:delete` é exigido.
- Resposta é 204 No Content em sucesso.
- Tentativa de exclusão de arquivo inexistente retorna 404.
- Job de scan pendente é removido/cancelado.
