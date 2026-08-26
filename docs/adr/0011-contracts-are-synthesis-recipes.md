# ADR 0011: Contratos são receitas de síntese

## Status

Aceito.

## Contexto

O grupo `contract` precisa de uma semântica clara para `create`, `list` e
`run`.

## Decisão

Um contrato será uma receita declarativa de síntese. Ele armazenará os
argumentos necessários para reproduzir uma execução de `synth`.

## Consequências

`contract create` criará a receita, `contract list` mostrará as receitas
disponíveis e `contract run` executará uma receita sem exigir que todos os
argumentos de síntese sejam repetidos.
