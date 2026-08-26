# ADR 0010: Grupo de comandos contract

## Status

Aceito.

## Contexto

A CLI possui os comandos de primeiro nível `validate` e `synth`. É necessário
adicionar operações relacionadas a contratos.

## Decisão

Será adicionado o grupo de comandos de primeiro nível `contract`, com os
subcomandos `create`, `list` e `run`.

## Consequências

A interface seguirá a forma `hcl-utils contract <create|list|run>`. O contrato,
seu armazenamento e a semântica de cada subcomando serão definidos antes da
implementação.
