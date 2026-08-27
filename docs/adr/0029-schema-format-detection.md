# ADR 0029: Detecção de formato de schema

## Status

Aceito.

## Decisão

A CLI inferirá o formato do schema pela extensão do arquivo:

- `.json` para JSON;
- `.yaml` ou `.yml` para YAML;
- `.hcl` para HCL.

Outras extensões serão rejeitadas.

## Consequências

Não haverá flag de formato de schema. A extensão documenta o conteúdo esperado
e permite que a CLI selecione o parser correto.
