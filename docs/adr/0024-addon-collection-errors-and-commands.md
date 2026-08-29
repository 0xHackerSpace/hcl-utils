# ADR 0024: Coleção, falhas e comandos de addons

## Status

Aceito. Substituída parcialmente pela ADR 0031.

## Decisão

- Addons em `batch` só podem transformar documentos existentes; devem preservar
  quantidade, ordem, `source` e `relative_path`.
- Falhas de carregamento, ausência de `run`, exceções e retornos que não sejam
  `AddonData` produzirão diagnóstico com nome e caminho do addon, código `1` e
  nenhuma publicação.
- `addons create <nome>` gerará um esqueleto Python de `run(data) -> data`.
- `addons list` exibirá uma tabela, terá sucesso com mensagem quando vazio e
  listará addons válidos enquanto reporta inválidos como erro.

## Consequências

O mapeamento de uma entrada para uma saída permanece estável mesmo no modo
`batch`. Addons falhos não podem produzir resultados parciais.
