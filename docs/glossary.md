# Glossário

## HCL

HashiCorp Configuration Language, formato de configuração processado pela CLI.

## Validação

Verificação de que uma entrada HCL pode ser analisada e atende às regras
definidas para a ferramenta.

## Síntese

Produção de uma representação derivada a partir de uma ou mais entradas HCL.
Por padrão, o resultado é escrito como HCL. Também pode ser escrito como JSON
ou YAML.

## Formato de saída

Formato de serialização do resultado da síntese, escolhido por
`--output-format`. Os formatos disponíveis incluem `hcl` (padrão), `json`,
`yaml` e `tf`. O formato `tf` usa serialização HCL e extensão `.tf`.

## Formato de entrada

Formato selecionado por `--input-format`, que também define quais extensões são
descobertas em diretórios: `hcl` usa `*.hcl` e `*.tf`; `json` usa `*.json`; e
`yaml` usa `*.yaml`.

## Diagnóstico

Erro ou informação de validação associado a uma entrada, incluindo localização
quando ela estiver disponível.

## Caminho relativo

Parte do caminho de um arquivo abaixo do diretório de entrada. Na síntese em
lote, é preservado sob o diretório de saída.

## Sobrescrita

Substituição de um arquivo de saída já existente. É bloqueada por padrão e só
é permitida por `--overwrite`.

## Chave reservada

Chave iniciada por `__`, destinada a representar metadados necessários para
converter JSON ou YAML em HCL. Seu uso é validado pela CLI.

## Modelo canônico

Representação JSON/YAML para estruturas HCL que usa `__is_block__`,
`__labels__` e `__expression__`. Atributos de usuário não podem começar por
`__` nesse modelo.

## Código de saída

Código retornado pela CLI: `0` para sucesso, `1` para erro de entrada ou
formato e `2` para uso inválido da linha de comando.

## Colisão de destino

Situação em que duas entradas seriam sintetizadas no mesmo caminho de saída.
É um erro detectado antes da escrita.

## Raiz de entrada

Único arquivo ou diretório informado por `--input` em uma execução da CLI.

## Contrato

Receita declarativa e reutilizável de síntese, gerenciada pelo grupo de
comandos `hcl-utils contract`.

## Diretório de contratos

Diretório `.hcl-utils/contracts/` no projeto atual, que armazena um arquivo
YAML para cada contrato.

## Nome de contrato

Identificador único de um contrato, limitado a letras minúsculas, números e
hífens (`[a-z0-9-]+`).

## Projeto de contratos

Diretório que contém `.hcl-utils/`. A CLI o localiza procurando do diretório
atual em direção aos diretórios ancestrais.

## Caminho de contrato

Caminho de entrada ou saída armazenado em uma receita. Deve ser relativo ao
projeto de contratos.

## Contrato inválido

Arquivo YAML em `.hcl-utils/contracts/` que não atende ao esquema de uma
receita de síntese. É reportado por `contract list` e impede o status de
sucesso da listagem.

## Addon

Extensão referenciada por nome em `contract.addons`, executada entre a leitura
da entrada e a escrita da saída de uma síntese. É um programa executável e
confiável do projeto, escrito em qualquer linguagem.

## Diretório de addons

Diretório `.hcl-utils/addons/` no projeto, contendo um arquivo executável por
addon, sem extensão.

## Escopo de addons

Modo de execução dos addons de um contrato: `batch` para o lote de documentos
ou `each` para cada documento individualmente. O padrão é `batch`.

## Requisição de addon

Objeto JSON entregue no `stdin` de todo addon e devolvido, transformado, no
`stdout`. Expõe `version`, `context` e, conforme o escopo, `document` ou
`documents`; o campo que não se aplica tem valor `null`.

## Contexto de addon

Informações imutáveis sobre a execução, expostas em `context` e também nas
variáveis de ambiente `HCL_UTILS_*`: raiz do projeto, nome do contrato,
formatos de entrada e saída e escopo de addons.

## Addon inválido

Arquivo em `.hcl-utils/addons/` que não é um executável comum de nome válido,
ou execução que falha, devolve uma resposta ilegível ou não preserva o contexto
e a identidade dos documentos. Impede o sucesso de uma execução que o
referencia.

## Schema de contrato

Arquivo referenciado por `contract.schema` que define a estrutura que cada
entrada deve obedecer. Pode ser escrito em JSON, YAML ou HCL e é validado antes
dos addons. Suas regras seguem a semântica de JSON Schema.

## Diretório de schemas

Diretório `.hcl-utils/schemas/` no projeto, que armazena schemas JSON Schema
em JSON, YAML ou HCL.

## Violação de schema

Incompatibilidade entre um documento de entrada e seu JSON Schema. É reportada
com o arquivo de origem e o caminho da propriedade inválida.

## Formato de schema

Formato inferido pela extensão: JSON (`.json`), YAML (`.yaml` ou `.yml`) ou
HCL (`.hcl`).

## Perfil

Especificação de domínio aplicada a uma execução por `--profile` ou pelo campo
`profile` de um contrato. Um perfil traduz a escrita em HCL para a forma que a
especificação define, valida o documento contra ela e aplica as regras que o
schema não expressa. O único perfil desta versão é `ows@0.8`.

## OWS

Open Workflow Specification, versão 0.8. Define um documento de workflow com
`specVersion` e `states` obrigatórios, oito tipos de estado e expressões na
forma `${ ... }`.

## Bloco rotulado

Bloco cuja identidade vem dos rótulos e cujo nome é o singular da coleção OWS:
`state`, `function`, `event`, `retry`, `error`, `auth`, `action`, `branch`,
`dataCondition` e `eventCondition`. Um bloco sem rótulo usa o nome exato do
campo da especificação.

## Coleção externa

Coleção de definições (`functions`, `events`, `retries`, `errors`, `auth` ou
`secrets`) declarada como URI em vez de lista. É resolvida quando usa `file://`
dentro da raiz do projeto; `http://` e `https://` exigem `--resolve-remote`.

## Aviso

Diagnóstico de uma checagem que não pôde ser feita, como uma referência a uma
coleção declarada fora do documento. É relatado e não altera o código de saída.
