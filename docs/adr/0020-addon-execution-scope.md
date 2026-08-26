# ADR 0020: Escopo configurável de execução de addons

## Status

Aceito.

## Decisão

Contratos terão uma configuração de escopo para addons, com os valores `batch`
e `each`. O padrão será `batch`.

A flag correspondente na criação de contratos aceitará os mesmos valores.

## Consequências

O contrato poderá optar por entregar todos os documentos aos addons ou invocá-
los por documento. A API `run` deverá ter assinaturas compatíveis e o esquema
de contrato precisará guardar a configuração.
