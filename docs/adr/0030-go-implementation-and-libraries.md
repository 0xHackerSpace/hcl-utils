# ADR 0030: Implementação em Go e bibliotecas de base

## Status

Aceito. Substitui as ADRs 0001 e 0004.

## Contexto

A CLI foi escrita em Python, distribuída com `pip` e apoiada em `python-hcl2`,
`PyYAML` e `jsonschema`. A distribuição exigia um interpretador Python no
ambiente de destino, e a representação intermediária de `python-hcl2` era um
detalhe da biblioteca que vazava para o modelo canônico.

## Decisão

A CLI será escrita em Go, distribuída como um binário único e construída sobre:

- `github.com/hashicorp/hcl/v2` (`hclsyntax` na leitura, `hclwrite` na escrita),
  a implementação de referência de HCL;
- `github.com/santhosh-tekuri/jsonschema/v6` para JSON Schema Draft 2020-12;
- `gopkg.in/yaml.v3` para YAML;
- `github.com/spf13/cobra` para a árvore de comandos.

O modelo canônico será representado por um mapa com ordem de inserção
explícita, e não pelo mapa nativo de Go.

Os nomes de comandos, flags, formatos e o contrato de saída permanecem os
mesmos. Os códigos de saída são `0` em sucesso, `1` em falha de documento,
contrato, schema ou addon, e `2` em erro de uso.

## Consequências

O binário não tem dependências de runtime e a leitura de HCL passa a usar o
parser oficial, o que elimina as heurísticas necessárias para interpretar a
forma intermediária de `python-hcl2`.

A ordem das chaves é preservada em todas as conversões porque o modelo a
carrega explicitamente; mapas planos, usados apenas na fronteira com o
validador de schema, são ordenados alfabeticamente.

As mensagens de diagnóstico de schema passam a vir da biblioteca Go e têm
redação diferente das anteriores; o caminho da propriedade inválida continua no
formato `$.a[0].b`.
