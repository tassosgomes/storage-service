---
status: pending
parallelizable: true
blocked_by: ["1.0"]
---

<task_context>
<domain>infra/database</domain>
<type>integration</type>
<scope>configuration</scope>
<complexity>medium</complexity>
<dependencies>database</dependencies>
<unblocks>["6.0", "8.0", "9.0", "10.0", "11.0"]</unblocks>
</task_context>

# Tarefa 2.0: Setup do MongoDB, coleções e índices

## Visão Geral

Configurar a conexão com MongoDB, criar o banco dedicado `storage_service` e as coleções `files`, `multipart_sessions` e `scan_jobs` com os índices obrigatórios definidos na Tech Spec. Incluir schema validation opcional e mecanismo de migrations/startup check.

## Requisitos

- Conectar ao MongoDB usando driver oficial com read/write concern `majority`.
- Criar banco `storage_service` e coleções `files`, `multipart_sessions`, `scan_jobs`.
- Criar índices obrigatórios para cada coleção conforme tabela da Tech Spec.
- Implementar schema validation opcional para garantir campos obrigatórios.
- Garantir que a aplicação só fique ready quando o MongoDB responder a `ping`.

## Subtarefas

- [ ] 2.1 Implementar pacote de conexão MongoDB com retry de inicialização.
- [ ] 2.2 Criar função de bootstrap que garante banco e coleções existam no startup.
- [ ] 2.3 Criar índices obrigatórios para `files`, `multipart_sessions` e `scan_jobs`.
- [ ] 2.4 Adicionar schema validation opcional para as coleções.
- [ ] 2.5 Implementar repository base/padrão para operações comuns (find, insert, update, delete).
- [ ] 2.6 Atualizar `/health/ready` para verificar conectividade com MongoDB.
- [ ] 2.7 Testes unitários do repository base com MongoDB em memória (testcontainers ou mongomock).

## Sequenciamento

- Bloqueado por: 1.0
- Desbloqueia: 6.0, 8.0, 9.0, 10.0, 11.0
- Paralelizável: Sim (após o bootstrap do projeto)

## Detalhes de Implementação

A Tech Spec define os seguintes índices obrigatórios:

- `files`: `{ tenant_id: 1, created_at: -1 }`, `{ tenant_id: 1, status: 1 }`, `{ object_key: 1, bucket: 1 }` unique.
- `multipart_sessions`: `{ tenant_id: 1, status: 1, expires_at: 1 }`.
- `scan_jobs`: `{ status: 1, created_at: 1 }`, `{ file_id: 1 }`.

Use `go.mongodb.org/mongo-driver/v2` (ou v1 conforme disponibilidade). Read/write concern majority devem ser configurados no client.

## Critérios de Sucesso

- Aplicação só reporta ready quando MongoDB responde a ping.
- Todos os índices são criados corretamente no startup.
- Schema validation rejeita documentos com campos obrigatórios faltantes.
- Testes unitários cobrem inserção, busca por ID e listagem paginada.
