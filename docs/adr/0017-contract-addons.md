# ADR 0017: Addons de contratos

## Status

Aceito.

## Contexto

Contratos atualmente reproduzem uma síntese diretamente de entrada para saída.
É necessário incluir validações e ações extensíveis no fluxo.

## Decisão

O esquema de contratos receberá o atributo `addons`, uma lista de strings. Os
addons referenciados serão executados entre a leitura da entrada e a escrita da
saída:

```text
input -> addons (validações e ações) -> output
```

Os addons serão armazenados em `.hcl-utils/addons/`. A CLI terá o grupo de
comandos `addons` com `create` e `list`.

## Consequências

Contratos poderão declarar extensões por nome. O formato, a política de
execução e a segurança dos addons precisam ser definidos antes da
implementação.
