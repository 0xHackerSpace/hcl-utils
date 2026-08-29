# ADR 0004: Empacotamento e interface de comandos

## Status

Aceito. Substituída pela ADR 0030.

## Decisão

O projeto será um pacote Python moderno, definido por `pyproject.toml`,
instalável com `pip` e compatível com Python 3.10 ou superior.

O executável será `hcl-utils` e terá os subcomandos `validate` e `synth`.

## Consequências

Os argumentos de entrada e saída serão definidos no subcomando aplicável. A
documentação e os testes devem cobrir ambos os comandos.
