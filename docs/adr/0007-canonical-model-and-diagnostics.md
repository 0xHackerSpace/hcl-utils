# ADR 0007: Modelo canônico e diagnósticos da CLI

## Status

Aceito.

## Decisão

O modelo canônico JSON/YAML para HCL usará as chaves reservadas abaixo:

- `__is_block__`: identifica um bloco HCL;
- `__labels__`: lista os rótulos de um bloco;
- `__expression__`: identifica uma expressão HCL, em vez de uma string literal.

Atributos cujo nome começa com `__` serão rejeitados no modelo JSON/YAML.

Os códigos de saída serão `0` (sucesso), `1` (entrada ou formato inválido) e
`2` (uso inválido da CLI). Diagnósticos legíveis por humanos serão enviados a
`stderr`; `--diagnostic-format=json` oferecerá saída adequada para automação.
Diretórios sem arquivos elegíveis serão um erro de entrada.

## Consequências

Conversões para HCL podem ser determinísticas e seguras. Integrações de CI e
outros programas poderão interpretar erros sem processar texto para humanos.
