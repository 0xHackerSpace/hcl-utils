# ADR 0002: Formatos de saída da síntese

## Status

Aceito.

## Contexto

A CLI sintetiza dados obtidos de HCL e precisa escrever o resultado em arquivo
ou diretório de saída.

## Decisão

O formato de saída padrão será HCL. A opção `--output-format` aceitará os
valores `hcl`, `json`, `yaml` e `tf`.

## Consequências

A CLI manterá uma representação intermediária independente do formato de
saída. A serialização HCL, JSON, YAML e TF usará essa mesma representação. O
formato `tf` gera HCL com extensão `.tf`.
