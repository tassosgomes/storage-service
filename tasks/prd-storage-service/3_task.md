---
status: pending
parallelizable: true
blocked_by: ["1.0"]
---

<task_context>
<domain>infra/container</domain>
<type>implementation</type>
<scope>configuration</scope>
<complexity>low</complexity>
<dependencies>http_server</dependencies>
<unblocks>["13.0"]</unblocks>
</task_context>

# Tarefa 3.0: Containerização e health checks básicos

## Visão Geral

Criar Dockerfile multi-stage otimizado para o Storage Service, docker-compose local com MongoDB, MinIO e ClamAV, e garantir que os endpoints de health check estejam funcionais para orquestração (liveness/readiness).

## Requisitos

- Criar Dockerfile multi-stage (build com golang, runtime distroless ou alpine mínimo).
- Criar `docker-compose.yml` para desenvolvimento local com MongoDB, MinIO e ClamAV.
- Implementar `/health/live` (aplicação viva) e `/health/ready` (verifica dependências).
- Adicionar script de entrypoint para esperar dependências, se necessário.
- Documentar como subir o ambiente local.

## Subtarefas

- [ ] 3.1 Criar Dockerfile multi-stage otimizado (cache de dependências, usuário não-root).
- [ ] 3.2 Criar docker-compose.yml com MongoDB, MinIO e ClamAV.
- [ ] 3.3 Implementar/ajustar endpoints de health check (`/health/live`, `/health/ready`).
- [ ] 3.4 Configurar `.dockerignore` e otimizar build.
- [ ] 3.5 Adicionar scripts ou Makefile para `make docker-build` e `make docker-up`.
- [ ] 3.6 Validar container subindo e respondendo health checks localmente.

## Sequenciamento

- Bloqueado por: 1.0
- Desbloqueia: 13.0
- Paralelizável: Sim (após o bootstrap)

## Detalhes de Implementação

A Tech Spec menciona que a estratégia de deploy ainda está em aberto, mas o container deve estar pronto. O readiness deve evoluir nas tarefas seguintes para incluir MongoDB, S3 e ClamAV. No mínimo, nesta tarefa o readiness deve responder 200 quando a aplicação iniciar (ou incluir verificação de MongoDB se a tarefa 2.0 já estiver integrada).

## Critérios de Sucesso

- `docker build -t storage-service .` executa com sucesso.
- `docker compose up` sobe todos os serviços e a aplicação responde `/health/live`.
- Container final não executa como root.
- Dockerfile segue boas práticas de cache e tamanho reduzido.
