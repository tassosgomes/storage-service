---
status: pending
parallelizable: true
blocked_by: ["1.0"]
---

<task_context>
<domain>infra/observability</domain>
<type>implementation</type>
<scope>performance</scope>
<complexity>medium</complexity>
<dependencies>http_server</dependencies>
<unblocks>["13.0"]</unblocks>
</task_context>

# Tarefa 12.0: Observabilidade: métricas, logs estruturados e tracing

## Visão Geral

Adicionar observabilidade completa ao Storage Service: métricas Prometheus, logs estruturados JSON com trace_id/request_id, tracing OpenTelemetry e health checks prontos para produção.

## Requisitos

- Expor métricas Prometheus em `/metrics`:
  - `storage_request_total{method, path, status}`
  - `storage_s3_operation_total{operation, bucket, status}`
  - `storage_scan_total{status}`
  - `storage_file_size_bytes{operation}` histograma
  - `storage_scan_duration_seconds` histograma
- Logs estruturados JSON com `trace_id`, `request_id`, `tenant_id`, `file_id`, `operation`, `duration_ms`.
- Tracing OpenTelemetry propagado via W3C Trace Context.
- Health checks:
  - `/health/live`: aplicação viva.
  - `/health/ready`: MongoDB, S3 e ClamAV respondendo.
- Garantir que tokens e credenciais nunca sejam logados.

## Subtarefas

- [ ] 12.1 Configurar exporter Prometheus e endpoint `/metrics`.
- [ ] 12.2 Implementar middleware de métricas HTTP (`storage_request_total`).
- [ ] 12.3 Instrumentar operações S3 (`storage_s3_operation_total`, `storage_file_size_bytes`).
- [ ] 12.4 Instrumentar scan de antivírus (`storage_scan_total`, `storage_scan_duration_seconds`).
- [ ] 12.5 Configurar logger estruturado JSON com campos obrigatórios.
- [ ] 12.6 Configurar OpenTelemetry tracer e propagador W3C Trace Context.
- [ ] 12.7 Implementar readiness check verificando MongoDB, S3 (HeadBucket) e ClamAV.
- [ ] 12.8 Garantir sanitização de logs (não logar tokens, credenciais, presigned URLs completas).
- [ ] 12.9 Testes de integração dos endpoints `/metrics` e `/health/ready`.

## Sequenciamento

- Bloqueado por: 1.0
- Desbloqueia: 13.0
- Paralelizável: Sim (pode evoluir junto com as features, mas o readiness final depende delas)

## Detalhes de Implementação

A Tech Spec define métricas, logs e tracing específicos. O readiness deve verificar as dependências principais. O tracing deve propagar contexto W3C entre requisições HTTP e spans customizados para operações S3 e scan.

## Critérios de Sucesso

- `/metrics` retorna métricas no formato Prometheus.
- Requisições HTTP incrementam `storage_request_total` com labels corretos.
- Logs são emitidos em JSON com trace_id e request_id.
- `/health/ready` reflete corretamente o estado de MongoDB, S3 e ClamAV.
- Nenhum token ou credencial aparece em logs/métricas.
