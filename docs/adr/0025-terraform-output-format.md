# ADR 0025: Formato de saída tf

## Status

Aceito.

## Contexto

A CLI já sintetiza os formatos de saída `hcl`, `json` e `yaml`. É necessário
oferecer um valor adicional para artefatos Terraform.

## Decisão

`tf` será adicionado como valor de `--output-format`. Os arquivos gerados
usarão a extensão `.tf`.

O formato `tf` usará a mesma serialização HCL e a mesma reanálise do HCL
gerado. A CLI não executará `terraform validate`.

O formato será aceito somente em `--output-format`; `--input-format` continuará
aceitando apenas `hcl`, `json` e `yaml`.

## Consequências

Uma entrada como `modules/app/main.hcl` ou `modules/app/main.tf` gerará
`modules/app/main.tf` com `--output-format tf`. Colisões de destino continuam
sendo detectadas antes da escrita.
