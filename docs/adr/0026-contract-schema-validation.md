# ADR 0026: Validação por schema no contrato

## Status

Aceito.

## Contexto

Contratos já leem documentos, aplicam addons e escrevem saídas. É necessário
validar se os documentos de entrada obedecem a uma estrutura declarada.

## Decisão

O esquema de contrato receberá o atributo `schema`, que referencia um arquivo
de estrutura esperada para a entrada.

O arquivo de schema poderá ser escrito em JSON, YAML ou HCL e usará a
semântica de JSON Schema.

O fluxo será:

```text
input -> schema (validação) -> addons -> output
```

## Consequências

Uma falha de schema ocorre antes de qualquer addon e antes da publicação. A
implementação deverá interpretar a mesma semântica de JSON Schema nos três
formatos de arquivo.
