# Implementação Storage Service — Resumo de Tarefas

## Visão Geral

O Storage Service é um microsserviço REST em Go 1.22+ que abstrai o acesso a um backend S3-compatível, mantém metadados em MongoDB, executa scan antivírus assíncrono via ClamAV e utiliza URLs pré-assinadas de curta duração para upload/download de arquivos. Este conjunto de tarefas cobre desde o bootstrap do projeto até a documentação final, incluindo autenticação service-to-service via LogTo.

## Fases de Implementação

### Fase 1 — Fundação e Infraestrutura
Configuração do projeto Go, containers, banco de dados, cliente S3 e health checks básicos.

### Fase 2 — Autenticação e Autorização
Middleware JWT para validar tokens do LogTo, extrair `tenant_id`, escopos e identificar o microsserviço caller.

### Fase 3 — Funcionalidades Core de Arquivos
Upload simples, multipart upload, download por presigned URL, consulta/listagem de metadados e exclusão de arquivos.

### Fase 4 — Scan e Observabilidade
Worker de scan com ClamAV, transições de status, remoção de infectados, métricas Prometheus, logs estruturados e tracing.

### Fase 5 — Integração e Documentação
Testes de integração end-to-end com Testcontainers e documentação OpenAPI/runbook.

## Tarefas

- [x] 1.0 Bootstrap do projeto Go e configuração por ambiente
- [x] 2.0 Setup do MongoDB, coleções e índices
- [x] 3.0 Containerização e health checks básicos
- [x] 4.0 Cliente S3-compatível com retry e presigned URLs
- [x] 5.0 Middleware de autenticação JWT/LogTo e extração de escopos/tenant
- [x] 6.0 Upload simples de arquivo (POST /api/v1/files)
- [x] 7.0 Download por presigned URL (GET /api/v1/files/{id}/download)
- [x] 8.0 Multipart upload (iniciar, completar e abortar)
- [x] 9.0 Consulta e listagem de metadados (GET /api/v1/files)
- [x] 10.0 Exclusão de arquivo (DELETE /api/v1/files/{id})
- [x] 11.0 Scan assíncrono de antivírus com ClamAV
- [ ] 12.0 Observabilidade: métricas, logs estruturados e tracing
- [ ] 13.0 Testes de integração end-to-end
- [ ] 14.0 Documentação OpenAPI, exemplos de uso e runbook

## Análise de Paralelização

### Lanes de Execução Paralela

| Lane | Tarefas | Descrição |
|------|---------|-----------|
| Lane A — Fundação | 1.0, 2.0, 3.0 | Setup independente do projeto, banco e containers. |
| Lane B — Infra S3/Auth | 4.0, 5.0 | Cliente S3 e middleware de auth podem evoluir em paralelo após o bootstrap. |
| Lane C — Features de API | 6.0, 7.0, 8.0, 9.0, 10.0 | Funcionalidades da API que dependem das camadas base. |
| Lane D — Scan/Obs | 11.0, 12.0 | Worker de scan e observabilidade podem ser desenvolvidos em paralelo às features da API. |
| Lane E — Validação/Docs | 13.0, 14.0 | Testes de integração e documentação finais. |

### Caminho Crítico

1.0 → 2.0 → 4.0 → 5.0 → 6.0 → 7.0 → 11.0 → 13.0

Esse caminho representa o fluxo mínimo para ter um arquivo sendo enviado, baixado, escaneado e validado de ponta a ponta.

### Diagrama de Dependências

```
1.0 Bootstrap
├── 2.0 MongoDB
├── 3.0 Containerização
├── 4.0 Cliente S3
└── 5.0 Auth Middleware
    ├── 6.0 Upload Simples ──┬── 7.0 Download
    │                        ├── 9.0 Metadados
    │                        ├── 10.0 Delete
    │                        └── 11.0 Scan Worker
    └── 8.0 Multipart Upload

11.0 Scan Worker ── 13.0 Testes de Integração
12.0 Observabilidade ── 13.0 Testes de Integração
13.0 Testes de Integração ── 14.0 Documentação
```
