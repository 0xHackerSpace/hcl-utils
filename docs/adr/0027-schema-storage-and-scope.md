# ADR 0027: Armazenamento e escopo de schemas

## Status

Aceito.

## Decisão

Schemas serão armazenados em `.hcl-utils/schemas/` e referenciados por
`contract.schema` com caminho relativo ao projeto, por exemplo:

```yaml
schema: .hcl-utils/schemas/infra.yaml
```

O atributo `schema` será opcional. Quando presente, o schema validará cada
documento de entrada individualmente antes dos addons.

## Consequências

Contratos existentes continuam válidos. Diagnósticos de schema podem apontar
para o arquivo de entrada específico que não atende à estrutura esperada.
