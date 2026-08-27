# ADR 0028: CLI, versão e diagnósticos de schemas

## Status

Aceito.

## Decisão

`contract create` receberá a flag opcional `--schema CAMINHO` e armazenará o
caminho em `contract.schema`.

A validação usará JSON Schema Draft 2020-12. Todas as violações em todos os
documentos serão coletadas e relatadas com arquivo e caminho da propriedade.
Se existir qualquer violação, addons e publicação não serão iniciados.

## Consequências

Um contrato pode expor sua estrutura esperada na própria criação. A execução
fornece diagnósticos completos para correção em lote e mantém publicação segura.
