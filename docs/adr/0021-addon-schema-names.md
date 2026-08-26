# ADR 0021: Nomes do esquema e da flag de addons

## Status

Aceito.

## Decisão

O contrato usará `addons` para a lista de nomes e `addons_mode` para o escopo.
`contract create` receberá `--addons`, repetível, e `--addons-mode` com os
valores `batch` e `each`.

## Consequências

O YAML e a linha de comando usam termos equivalentes. A ausência de
`addons_mode` continuará significando `batch`.
