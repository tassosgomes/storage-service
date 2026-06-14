---
status: pending
parallelizable: false
blocked_by: ["3.0", "6.0", "7.0", "8.0", "9.0", "10.0", "11.0", "12.0"]
---

<task_context>
<domain>tests/integration</domain>
<type>testing</type>
<scope>core_feature</scope>
<complexity>high</complexity>
<dependencies>external_apis|database|http_server</dependencies>
<unblocks>["14.0"]</unblocks>
</task_context>

# Tarefa 13.0: Testes de integração end-to-end

## Visão Geral

Criar suite de testes de integração que valida o fluxo completo do Storage Service usando containers reais: MongoDB, MinIO e ClamAV. Cobrir upload simples, multipart, download, scan, exclusão e isolamento por tenant.

## Requisitos

- Localização: `tests/integration/`.
- Usar Testcontainers para subir MongoDB, MinIO e ClamAV.
- Cobrir cenários:
  - Upload simples → metadados → scan → download.
  - Multipart upload completo e abortado.
  - Download rejeitado enquanto status != `clean`.
  - Exclusão remove objeto do S3 e metadados.
  - Isolamento entre tenants.
  - Arquivo infectado (EICAR) é detectado e removido.
- Criar fixtures reutilizáveis para autenticação (JWTs de teste).
- Garantir cobertura mínima de 70% na camada de domínio.

## Subtarefas

- [ ] 13.1 Configurar Testcontainers para MongoDB, MinIO e ClamAV.
- [ ] 13.2 Criar setup de testes de integração com banco e storage limpos por teste.
- [ ] 13.3 Criar helper para gerar JWTs de teste com claims `sub`, `tenant_id`, `scope`.
- [ ] 13.4 Implementar teste de upload simples e consulta de metadados.
- [ ] 13.5 Implementar teste de scan e download (aguardando status clean).
- [ ] 13.6 Implementar teste de multipart upload completo e aborto.
- [ ] 13.7 Implementar teste de exclusão e verificação de remoção no S3/MongoDB.
- [ ] 13.8 Implementar teste de isolamento entre tenants.
- [ ] 13.9 Implementar teste de detecção de malware com arquivo EICAR.
- [ ] 13.10 Integrar testes na CI (GitHub Actions ou equivalente).

## Sequenciamento

- Bloqueado por: 3.0, 6.0, 7.0, 8.0, 9.0, 10.0, 11.0, 12.0
- Desbloqueia: 14.0
- Paralelizável: Não (depende de todas as features)

## Detalhes de Implementação

A Tech Spec define os testes de integração em `tests/integration/` com cenários específicos. Use Testcontainers Go para gerenciar o ciclo de vida dos containers. Arquivos EICAR podem ser usados para validar detecção de malware sem risco real.

## Critérios de Sucesso

- Todos os testes de integração passam localmente e na CI.
- Suite cobre upload simples, multipart, download, scan, delete e isolamento.
- Arquivo EICAR é detectado e removido automaticamente.
- Cobertura de testes na camada de domínio >= 70%.
- Testes são determinísticos e independentes entre si.
