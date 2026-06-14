---
status: pending
parallelizable: false
blocked_by: ["5.0", "6.0", "7.0", "8.0", "9.0", "10.0", "11.0", "12.0", "13.0"]
---

<task_context>
<domain>docs/api</domain>
<type>documentation</type>
<scope>configuration</scope>
<complexity>low</complexity>
<dependencies>http_server</dependencies>
<unblocks>[]</unblocks>
</task_context>

# Tarefa 14.0: Documentação OpenAPI, exemplos de uso e runbook

## Visão Geral

Gerar a documentação da API REST do Storage Service em formato OpenAPI 3, exemplos de uso com cURL, SDKs de integração e runbook operacional para deploy, monitoramento e troubleshooting.

## Requisitos

- Criar especificação OpenAPI 3 (`openapi.yaml`) cobrindo todos os endpoints.
- Documentar schemas de request/response e códigos de erro.
- Criar exemplos de uso com cURL para upload simples, multipart, download, listagem e delete.
- Criar runbook com:
  - Como subir o ambiente local.
  - Como configurar aplicação M2M no LogTo.
  - Métricas e alertas importantes.
  - Troubleshooting comum (scan indisponível, presigned URL expirada, multipart abandonado).
- Atualizar README principal do projeto.

## Subtarefas

- [ ] 14.1 Criar arquivo `openapi.yaml` com todos os endpoints, schemas e exemplos.
- [ ] 14.2 Documentar fluxo de autenticação e escopos necessários.
- [ ] 14.3 Criar exemplos de cURL para cada operação.
- [ ] 14.4 Documentar fluxo de multipart upload passo a passo.
- [ ] 14.5 Criar runbook de deploy e monitoramento.
- [ ] 14.6 Criar runbook de troubleshooting.
- [ ] 14.7 Atualizar README.md com visão geral, setup e links.
- [ ] 14.8 Validar openapi.yaml com ferramenta (swagger-codegen, redocly ou similar).

## Sequenciamento

- Bloqueado por: 5.0, 6.0, 7.0, 8.0, 9.0, 10.0, 11.0, 12.0, 13.0
- Desbloqueia: Nenhum
- Paralelizável: Não (depende dos contratos finais)

## Detalhes de Implementação

A Tech Spec define os endpoints e o contrato de resposta padrão. A documentação deve contemplar fluxos de erro comuns: arquivo muito grande, sessão multipart expirada, token inválido, objeto não encontrado, arquivo ainda não analisado.

## Critérios de Sucesso

- `openapi.yaml` é válido e cobre todos os endpoints.
- Exemplos de cURL funcionam contra o ambiente local.
- Runbook descreve como configurar LogTo, S3, MongoDB e ClamAV.
- README atualizado e orientador para novos desenvolvedores.
- Documentação revisada e aprovada para uso dos times de negócio.
