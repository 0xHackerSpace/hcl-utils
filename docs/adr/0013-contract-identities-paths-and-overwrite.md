# ADR 0013: Identidade, caminhos e sobrescrita de contratos

## Status

Aceito.

## Decisão

- O nome de contrato deve ser único e obedecer a `[a-z0-9-]+`.
- Caminhos relativos armazenados no contrato serão resolvidos em relação ao
  diretório do projeto, que contém `.hcl-utils/`.
- `contract run` só poderá sobrescrever destinos com a flag `--overwrite`; o
  contrato não armazenará essa permissão.

## Consequências

Nomes não podem formar caminhos arbitrários. A mesma receita tem resultado
consistente mesmo quando chamada de um subdiretório do projeto. A sobrescrita
continua uma decisão explícita em cada execução.
