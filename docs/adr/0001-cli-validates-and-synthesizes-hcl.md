# ADR 0001: A CLI valida e sintetiza HCL

## Status

Aceito. Substituída pela ADR 0030.

## Contexto

O projeto precisa de uma CLI Python baseada em `python-hcl2` que receba arquivos
ou diretórios HCL como entrada e gere resultados em arquivo ou diretório de
saída.

## Decisão

A responsabilidade principal da CLI será validar e sintetizar HCL. A conversão
direta para JSON não é o objetivo do produto.

## Consequências

A especificação precisa definir separadamente quais validações são realizadas e
o que significa sintetizar (por exemplo, mesclar documentos, resolver valores
ou emitir uma representação derivada).
