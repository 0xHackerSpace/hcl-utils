# ADR 0014: Esquema, descoberta e colisão de contratos

## Status

Aceito.

## Decisão

Um contrato YAML terá o esquema mínimo:

```yaml
version: 1
input: assets/hcl
output: assets/output
input_format: hcl
output_format: yaml
```

`input_format` e `output_format` são opcionais e assumem `hcl`. O nome vem do
nome do arquivo.

A partir do diretório atual, a CLI procurará `.hcl-utils/` em cada ancestral.
Se nenhum for encontrado, retornará erro claro. A criação falhará se o nome já
existir, salvo com `contract create --overwrite`.

## Consequências

Contratos podem ser chamados de subdiretórios e seu esquema permanece pequeno.
A criação não substitui uma receita existente sem ação explícita.
