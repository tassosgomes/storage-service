---
status: pending
parallelizable: true
blocked_by: ["1.0"]
---

<task_context>
<domain>engine/auth</domain>
<type>implementation</type>
<scope>middleware</scope>
<complexity>medium</complexity>
<dependencies>external_apis|http_server</dependencies>
<unblocks>["6.0", "7.0", "8.0", "9.0", "10.0"]</unblocks>
</task_context>

# Tarefa 5.0: Middleware de autenticação JWT/LogTo e extração de escopos/tenant

## Visão Geral

Implementar middleware que valida tokens Bearer JWT emitidos pelo LogTo, extrai `sub` (identificador do microsserviço), `tenant_id` (claim customizada) e escopos (`storage:read`, `storage:write`, `storage:delete`), rejeitando requisições não autenticadas ou sem tenant.

## Requisitos

- Validar JWT via JWKS do LogTo (cache de chaves públicas).
- Extrair claims obrigatórias: `sub`, `tenant_id`, `scope`.
- Rejeitar tokens sem `tenant_id` com HTTP 401.
- Armazenar informações de autenticação no contexto da requisição.
- Verificar escopo mínimo por endpoint (read/write/delete).
- Não logar tokens completos em logs.

## Subtarefas

- [ ] 5.1 Implementar cliente JWKS com cache e refresh de chaves do LogTo.
- [ ] 5.2 Implementar middleware de validação JWT e extração de claims.
- [ ] 5.3 Criar estrutura `AuthContext` para armazenar `sub`, `tenant_id` e escopos no request context.
- [ ] 5.4 Implementar helper para verificação de escopos nos handlers.
- [ ] 5.5 Configurar escopos esperados (`storage:read`, `storage:write`, `storage:delete`).
- [ ] 5.6 Testes unitários com JWTs de teste (válido, expirado, sem tenant, escopo incorreto).

## Sequenciamento

- Bloqueado por: 1.0
- Desbloqueia: 6.0, 7.0, 8.0, 9.0, 10.0
- Paralelizável: Sim (após o bootstrap)

## Detalhes de Implementação

A Tech Spec define que o Storage Service atua como resource server OAuth2/OIDC, validando JWT via JWKS do LogTo. Claims obrigatórias:

- `sub`: identificador do microsserviço caller.
- `tenant_id`: claim customizada por aplicação M2M.
- `scope`: escopos de acesso.

Tokens sem `tenant_id` são rejeitados com 401. O serviço não gerencia permissões de negócio nem identidade de usuários finais.

## Critérios de Sucesso

- Requisições sem token retornam 401.
- Token sem `tenant_id` retorna 401.
- Token expirado retorna 401.
- Token com escopo insuficiente retorna 403.
- Informações de autenticação estão disponíveis nos handlers via context.
- Tokens nunca aparecem em logs.
