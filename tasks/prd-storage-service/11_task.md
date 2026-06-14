---
status: pending
parallelizable: false
blocked_by: ["2.0", "4.0", "6.0"]
---

<task_context>
<domain>engine/scan</domain>
<type>implementation</type>
<scope>core_feature</scope>
<complexity>high</complexity>
<dependencies>external_apis|database</dependencies>
<unblocks>["7.0", "13.0"]</unblocks>
</task_context>

# Tarefa 11.0: Scan assíncrono de antivírus com ClamAV

## Visão Geral

Implementar worker assíncrono que consome jobs da coleção `scan_jobs`, baixa o objeto do S3, executa scan via ClamAV (`clamd`), atualiza o status do arquivo e remove arquivos infectados automaticamente.

## Requisitos

- Worker que consome jobs pendentes da coleção `scan_jobs` usando `findAndModify`.
- Baixar objeto do S3 via `GetObject` e enviar stream para o ClamAV.
- Se limpo: atualizar `status` para `clean` e registrar `scanned_at`.
- Se infectado: remover objeto no S3, remover metadados, logar evento de segurança.
- Se indisponível: job fica em `error` com retry exponencial (máx. 5 tentativas).
- Atualizar `scan_details` com resultado ou mensagem de erro.
- Garantir que download só seja permitido para arquivos `clean`.

## Subtarefas

- [ ] 11.1 Implementar `Scanner` interface e integração TCP/socket com `clamd`.
- [ ] 11.2 Implementar `ScanWorker` com polling da fila `scan_jobs`.
- [ ] 11.3 Implementar `ScanService` com transições de status.
- [ ] 11.4 Baixar objeto do S3 em stream e enviar ao ClamAV.
- [ ] 11.5 Implementar remoção de arquivos infectados do S3 e MongoDB.
- [ ] 11.6 Implementar retry exponencial com no máximo 5 tentativas.
- [ ] 11.7 Implementar logs estruturados de segurança para arquivos infectados.
- [ ] 11.8 Testes unitários do ScanService com scanner mockado.
- [ ] 11.9 Testes de integração com ClamAV real (container) detectando arquivo EICAR.

## Sequenciamento

- Bloqueado por: 2.0, 4.0, 6.0
- Desbloqueia: 7.0 (download depende de status clean), 13.0
- Paralelizável: Não (depende de banco, storage e upload)

## Detalhes de Implementação

A interface `Scanner` definida na Tech Spec:

```go
type Scanner interface {
    Scan(ctx context.Context, reader io.Reader) (ScanResult, error)
}
```

O worker deve usar a biblioteca `github.com/dutchcoders/go-clamd` ou comunicação socket/TCP direta. O job deve ser pego de forma atômica (`findAndModify` status `pending` → `running`). Em caso de erro/indisponibilidade do ClamAV, o job volta para `pending` ou vai para `error` com contador de tentativas e backoff.

## Critérios de Sucesso

- Worker processa jobs pendentes automaticamente.
- Arquivos limpos ficam com status `clean` e `scanned_at` preenchido.
- Arquivos infectados são removidos do S3 e do MongoDB.
- Download é rejeitado enquanto status for `pending_scan`.
- Retry ocorre até 5 vezes em falhas do ClamAV.
- Logs de segurança registram detecção de malware.
