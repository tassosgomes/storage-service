# Storage Service — Documento de Requisitos de Produto (PRD)

## Visão Geral

O **Storage Service** é um serviço centralizado de armazenamento de objetos para os microsserviços de negócio do MCAD. Ele expõe uma API REST simples e unificada que permite aos desenvolvedores enviar, recuperar e gerenciar arquivos sem precisar implementar diretamente a integração com provedores de objeto storage, como Cloudflare R2, AWS S3 ou qualquer outro backend compatível com a API S3.

O serviço atua como uma camada de abstração: ele mantém os metadados dos arquivos (identificador, nome, tamanho, tipo MIME, bucket, data de criação, `tenant_id`, etc.), executa scan de antivírus de forma assíncrona via ClamAV e delega o armazenamento efetivo dos bytes a um backend S3-compatible. Dessa forma, os times de negócio podem resolver necessidades de upload e download com o mínimo de esforço de integração, mantendo a flexibilidade de trocar ou escalar o provedor de storage no futuro.

## Objetivos

1. **Reduzir o tempo de integração**: qualquer microsserviço do MCAD deve ser capaz de armazenar e recuperar arquivos em poucas horas, sem implementar multipart upload, assinatura de URLs ou SDKs de provedores cloud.
2. **Padronizar a API de armazenamento**: oferecer uma interface única, independente de qual backend S3-compatible estiver sendo utilizado.
3. **Garantir disponibilidade operacional**: manter o serviço disponível em **99,9%** do tempo mensurado mensalmente.
4. **Manter neutralidade de conteúdo de negócio**: o serviço não processa, transforma ou interpreta o conteúdo dos arquivos para fins de negócio, exceto pelo scan de segurança executado no upload.
5. **Suportar arquivos grandes**: permitir o upload e download de arquivos de até **1 GB**, utilizando multipart upload para melhor robustez.
6. **Garantir segurança básica de conteúdo**: executar scan de antivírus assíncrono com ClamAV em todos os arquivos recebidos, excluindo automaticamente arquivos maliciosos e impedindo download de arquivos ainda não analisados.

## Histórias de Usuário

- **HU-1 — Upload simples**: Como desenvolvedor de um microsserviço de negócio, quero enviar um arquivo via uma única chamada HTTP para que meu serviço não precise conhecer a API do R2/S3.
- **HU-2 — Upload grande e confiável**: Como desenvolvedor de um microsserviço de negócio, quero fazer upload de arquivos grandes em partes (multipart) para que envios instáveis não corrompam o arquivo final.
- **HU-3 — Download por identificador**: Como desenvolvedor de um microsserviço de negócio, quero recuperar um arquivo a partir de um identificador único fornecido pelo Storage Service para que eu não precise gerenciar caminhos físicos no S3.
- **HU-4 — Consulta de metadados**: Como desenvolvedor de um microsserviço de negócio, quero consultar os metadados de um arquivo armazenado para validar tamanho, tipo e data de criação antes de processá-lo.
- **HU-5 — Exclusão controlada**: Como desenvolvedor de um microsserviço de negócio, quero remover um arquivo que meu serviço armazenou para garantir conformidade com regras de retenção do meu domínio.
- **HU-6 — Proteção contra malware**: Como desenvolvedor de um microsserviço de negócio, quero que arquivos maliciosos sejam detectados e removidos automaticamente para que meu serviço não propague conteúdo infectado.
- **HU-7 — Isolamento por tenant**: Como desenvolvedor de um microsserviço de negócio, quero que meus arquivos sejam isolados de outros serviços por `tenant_id` para que não haja vazamento de dados entre tenants.

## Funcionalidades Principais

### F-1 — Upload de arquivo
- O serviço aceita upload de arquivos via API REST, validando tamanho máximo de 1 GB e registrando metadados do arquivo.
- Para arquivos pequenos, o upload pode ser feito em uma única requisição.
- Para arquivos grandes, o serviço oferece fluxo de multipart upload.
- Requisito funcional: **RF-1.1** — O sistema deve aceitar upload de arquivos de até 1 GB.
- Requisito funcional: **RF-1.2** — O sistema deve retornar um identificador único para cada arquivo armazenado.
- Requisito funcional: **RF-1.3** — O sistema deve armazenar metadados mínimos: nome original, tamanho em bytes, tipo MIME, data/hora de criação, `tenant_id`, status do scan de antivírus e identificador do objeto no backend S3.

### F-2 — Multipart upload
- O serviço permite iniciar uma sessão de multipart upload, receber partes individualmente e finalizar (completar) o objeto.
- Em caso de falha, o cliente pode abortar a sessão para evitar lixo no backend.
- Requisito funcional: **RF-2.1** — O sistema deve permitir iniciar uma sessão de multipart upload, retornando um `uploadId`.
- Requisito funcional: **RF-2.2** — O sistema deve permitir o envio de partes associadas ao `uploadId`.
- Requisito funcional: **RF-2.3** — O sistema deve permitir finalizar o multipart upload, combinando todas as partes recebidas.
- Requisito funcional: **RF-2.4** — O sistema deve permitir abortar uma sessão de multipart upload pendente.

### F-3 — Download de arquivo
- O serviço permite recuperar um arquivo a partir do identificador único gerado no upload.
- O serviço pode retornar o arquivo diretamente ou fornecer uma URL pré-assinada de curta duração, dependendo da estratégia definida na Tech Spec.
- Requisito funcional: **RF-3.1** — O sistema deve permitir download de arquivo pelo identificador único.
- Requisito funcional: **RF-3.2** — O sistema deve retornar os headers apropriados (`Content-Type`, `Content-Length`, `Content-Disposition`, etc.).

### F-4 — Consulta e listagem de metadados
- O serviço expõe endpoints para consultar os metadados de um arquivo específico ou listar arquivos por critérios (ex: por microsserviço, bucket lógico ou data).
- Requisito funcional: **RF-4.1** — O sistema deve permitir consultar metadados pelo identificador único do arquivo.
- Requisito funcional: **RF-4.2** — O sistema deve permitir listar arquivos com paginação e filtros básicos.

### F-5 — Exclusão de arquivo
- O serviço permite remover um arquivo previamente armazenado, apagando tanto os metadados quanto o objeto no backend S3.
- Requisito funcional: **RF-5.1** — O sistema deve permitir exclusão de arquivo pelo identificador único.
- Requisito funcional: **RF-5.2** — O sistema deve garantir que apenas o microsserviço proprietário do arquivo possa solicitá-la (controle de acesso por escopo).

### F-6 — Autenticação service-to-service
- O serviço utiliza o IDP LogTo para autenticação e autorização entre microsserviços.
- Cada microsserviço deve se identificar através de um token de serviço, e o Storage Service deve validar o escopo de acesso.
- Requisito funcional: **RF-6.1** — O sistema deve exigir autenticação em todos os endpoints da API.
- Requisito funcional: **RF-6.2** — O sistema deve validar o token emitido pelo LogTo e extrair o identificador do cliente/serviço.

### F-7 — Scan de antivírus assíncrono
- O serviço executa scan de antivírus de forma assíncrona em todo arquivo recebido, utilizando **ClamAV**.
- Após o upload, o arquivo fica em estado **aguardando análise** até que um job de scan processe o conteúdo.
- Arquivos considerados maliciosos são **excluídos automaticamente** do backend S3 e dos metadados, e o cliente deve ser notificado.
- Arquivos limpos têm seu metadado atualizado para **analisado** e ficam disponíveis para download.
- Requisito funcional: **RF-7.1** — O sistema deve executar scan de antivírus com ClamAV em todo arquivo recebido via upload simples ou multipart.
- Requisito funcional: **RF-7.2** — O sistema deve manter o arquivo em estado **aguardando análise** até a conclusão do scan.
- Requisito funcional: **RF-7.3** — O sistema deve rejeitar download de arquivos que ainda não tenham sido analisados.
- Requisito funcional: **RF-7.4** — O sistema deve excluir automaticamente arquivos infectados do backend e dos metadados.
- Requisito funcional: **RF-7.5** — O sistema deve registrar o resultado do scan nos metadados do arquivo.

### F-8 — Isolamento por tenant
- O serviço associa cada arquivo a um `tenant_id`, garantindo que um microsserviço só possa listar, consultar, baixar ou excluir arquivos do seu próprio tenant.
- O `tenant_id` deve ser derivado do token de autenticação (claim) ou informado de forma controlada na API, conforme definido na Tech Spec.
- Requisito funcional: **RF-8.1** — O sistema deve armazenar o `tenant_id` nos metadados de cada arquivo.
- Requisito funcional: **RF-8.2** — O sistema deve garantir que operações de leitura/escrita só retornem/arquivem arquivos do tenant autenticado.

## Experiência do Usuário

### Personas
- **Desenvolvedor de microsserviço**: quer integrar armazenamento de arquivos rapidamente, sem entender detalhes de S3.
- **Operador de plataforma**: quer monitorar o serviço, trocar de provedor S3 e garantir disponibilidade de 99,9%.

### Fluxos principais
1. **Upload simples**: microsserviço envia arquivo → Storage Service valida e armazena → retorna identificador e metadados.
2. **Upload multipart**: microsserviço inicia sessão → envia N partes → finaliza upload → recebe identificador.
3. **Download**: microsserviço requisita arquivo por identificador → Storage Service localiza objeto e retorna conteúdo.
4. **Gestão de ciclo**: microsserviço consulta metadados e, quando necessário, solicita exclusão.

### UI/UX e acessibilidade
- O produto é uma API; a experiência se concentra em documentação clara, exemplos de código (cURL, SDKs) e mensagens de erro padronizadas.
- Todos os endpoints devem retornar respostas em JSON com códigos HTTP semânticos e mensagens compreensíveis.
- A documentação deve contemplar fluxos de erro comuns (arquivo muito grande, sessão multipart expirada, token inválido, objeto não encontrado).

## Restrições Técnicas de Alto Nível

- **Backend de armazenamento**: o serviço deve ser 100% compatível com a API S3, permitindo o uso de Cloudflare R2, AWS S3, MinIO ou qualquer outro provedor equivalente.
- **Volume**: suportar aproximadamente 1.000 arquivos por dia, com tamanho máximo de 1 GB por arquivo.
- **Disponibilidade**: SLA alvo de 99,9% de uptime mensal.
- **Autenticação**: integração obrigatória com o IDP LogTo para autenticação service-to-service.
- **Scan de antivírus**: todo arquivo recebido deve ser submetido a scan assíncrono com ClamAV; arquivos infectados são excluídos automaticamente.
- **Isolamento por tenant**: cada arquivo deve estar associado a um `tenant_id` e as operações devem ser restritas ao tenant autenticado.
- **Base de metadados**: será definida na Tech Spec, sem dependência obrigatória de sistemas existentes do MCAD.
- **Segurança**: comunicação apenas sobre HTTPS; tokens não devem ser expostos em logs.

## Não-Objetivos (Fora de Escopo)

- Processamento de mídia (thumbnail, transcodificação, OCR, extração de texto).
- Distribuição de conteúdo via CDN ou geração de URLs públicas permanentes.
- Streaming de vídeo/áudio em tempo real.
- Análise de conteúdo avançada (OCR, extração de texto, classificação de arquivos).
- Sincronização multi-região ativa ou replicação entre provedores.
- Gerenciamento de lifecycle automático (retenção, arquivamento, exclusão programada) — o microsserviço de negócio é responsável por solicitar exclusões quando necessário.
- Interface gráfica de administração no escopo inicial.

## Questões em Aberto

- Qual será a base de dados para armazenar os metadados? (a ser decidido na Tech Spec)
- Qual será a estratégia de rate limiting e proteção contra abuso da API?
- O serviço deve expor URLs pré-assinadas para download direto do backend S3, ou sempre fazer proxy do conteúdo?
- Como o serviço deve se comportar quando o scan de antivírus estiver indisponível? (rejeitar upload, aceitar com risco, fila de retry)
- Qual será a política de retenção de sessões de multipart upload abandonadas?
- Como será feito o controle de escopo/roles no LogTo para limitar quais serviços podem ler/escrever e como o `tenant_id` será mapeado a partir do token?
