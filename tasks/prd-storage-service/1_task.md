---
status: pending
parallelizable: false
blocked_by: []
---

<task_context>
<domain>infra/configuration</domain>
<type>implementation</type>
<scope>configuration</scope>
<complexity>low</complexity>
<dependencies>http_server</dependencies>
<unblocks>["2.0", "3.0", "4.0", "5.0"]</unblocks>
</task_context>

# Tarefa 1.0: Bootstrap do projeto Go e configuração por ambiente

## Visão Geral

Criar a estrutura base do microsserviço Storage Service em Go 1.22+, incluindo módulo, dependências iniciais, configuração centralizada, servidor HTTP com chi (ou echo) e roteamento básico. Esta tarefa é a fundação para todas as demais.

## Requisitos

- Inicializar módulo Go (`go.mod`) com Go 1.22+.
- Configurar logger estruturado (slog) e carregamento de config via variáveis de ambiente.
- Criar servidor HTTP básico com rota de readiness/health placeholder.
- Estruturar pastas do projeto (cmd/, internal/, pkg/, configs/, tests/).
- Adicionar linter (`golangci-lint`) e scripts básicos de build/teste.
- Configurar graceful shutdown.

## Subtarefas

- [ ] 1.1 Inicializar módulo Go e instalar dependências base (chi, viper ou envconfig, slog, aws-sdk-go-v2, mongo-driver).
- [ ] 1.2 Criar estrutura de diretórios do projeto seguindo convenções idiomaticas de Go.
- [ ] 1.3 Implementar carregamento de configuração por ambiente (dev/hml/prod) com validação de campos obrigatórios.
- [ ] 1.4 Implementar servidor HTTP com chi, middlewares básicos (recover, request ID, timeout) e endpoint `/health/live`.
- [ ] 1.5 Configurar graceful shutdown e sinais SIGTERM/SIGINT.
- [ ] 1.6 Adicionar Makefile ou taskfile com comandos de build, test, lint e run local.
- [ ] 1.7 Testes unitários do carregamento de config e do servidor HTTP.

## Sequenciamento

- Bloqueado por: Nenhum
- Desbloqueia: 2.0, 3.0, 4.0, 5.0
- Paralelizável: Não (fundamental para o projeto)

## Detalhes de Implementação

A Tech Spec define Go 1.22+ com AWS SDK for Go v2 e MongoDB driver. O servidor deve expor health checks em `/health/live` e `/health/ready` (este último evoluirá nas tarefas seguintes). A configuração deve suportar: porta HTTP, LogTo JWKS URL, escopos esperados, string de conexão MongoDB, credenciais e endpoint S3, configuração ClamAV.

## Critérios de Sucesso

- Projeto compila com `go build ./...`.
- Servidor inicia e responde `/health/live` com HTTP 200.
- Configurações obrigatórias são validadas e o serviço falha cedo se faltarem.
- Estrutura de pastas permite evolução das demais tarefas sem retrabalho.
