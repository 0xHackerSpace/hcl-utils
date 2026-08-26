# ADR 0012: Armazenamento e criação de contratos

## Status

Aceito.

## Decisão

Cada contrato será armazenado como YAML em
`.hcl-utils/contracts/<nome>.yaml`, dentro do projeto atual.

`hcl-utils contract create` receberá argumentos explícitos, no mesmo estilo de
`synth`, em vez de abrir um assistente interativo.

## Consequências

Os contratos podem ser revisados e versionados junto ao projeto. A criação e a
automação não dependem de terminal interativo.
