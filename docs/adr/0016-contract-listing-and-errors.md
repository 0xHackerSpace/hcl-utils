# ADR 0016: Listagem e erros de contratos

## Status

Aceito.

## Decisão

- Sem contratos, `contract list` terá sucesso e exibirá `Nenhum contrato
  encontrado.`.
- Com arquivos de contrato inválidos, `contract list` exibirá os contratos
  válidos, relatará todos os erros em `stderr` e retornará código `1`.
- `contract run` aceitará `--diagnostic-format text|json`.
- Contrato inexistente produzirá `contract not found: <nome>` e código `1`.

## Consequências

Listagem vazia não é tratada como falha. Erros de receitas não ficam ocultos e
as integrações automatizadas podem consumir diagnósticos de execução.
