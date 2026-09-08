# Chamado 0001: OWS — Open Workflow Specification

## Status

Implementado. **Estratégia B.** A decisão de projeto está registrada na
ADR 0032; o que segue é o raciocínio que levou até ela.

## Origem

[Workflow Definition Structure][spec], versão `0.8.x` da Open Workflow
Specification. O documento publicado nessa branch é a Serverless Workflow
Specification 0.8: o título, o campo `specVersion` e o `$id` dos schemas
(`https://serverlessworkflow.io/schemas/0.8/workflow.json`) usam esse nome.

[spec]: https://github.com/open-workflow-specification/specification/blob/0.8.x/specification.md#Workflow-Definition-Structure

## Base de código

Branch `feat/go-port` (`9651d3f`). A CLI em Go traz o que este chamado
reaproveita:

- `internal/canonical` — objeto com ordem de inserção preservada;
- `internal/core` — leitura e escrita de HCL, JSON e YAML e diagnósticos;
- `internal/schemas` — JSON Schema via `santhosh-tekuri/jsonschema/v6`;
- `internal/contracts` e `internal/addons` — pipeline
  `input -> schema -> addons -> output`;
- `internal/cli` — árvore de comandos em `cobra`.

## Objetivo

Escrever definições de workflow OWS **em HCL** e publicá-las como JSON ou YAML
conformes, e validar definições já existentes nos três formatos. A autoria em
HCL é requisito, não alternativa: as duas estratégias precisam entregar o
mapeamento descrito adiante.

Fora de escopo: executar workflows. A especificação descreve um modelo de
execução (instâncias, eventos, funções, retries, compensação); `hcl-utils`
continua sendo uma ferramenta de autoria e validação, não um motor.

## O que a especificação exige

Do documento de topo (seção *Workflow Definition Structure*):

- `specVersion` e `states` são obrigatórios; `id` e `key` são mutuamente
  exclusivos e ao menos um precisa existir;
- `start` é opcional — quando ausente, o estado inicial é **o primeiro do
  array `states`**, ou seja, a ordem dos elementos é semântica;
- nove campos são poliformes: `dataInputSchema` (string ou objeto),
  `constants` (string ou objeto), `secrets` (string ou array), `timeouts`
  (string ou objeto), `errors` (string ou array) e `auth`, `events`,
  `functions`, `retries` (array inline ou URI para um recurso externo);
- expressões usam a forma `${ ... }` com jq 1.6 por padrão, trocável por
  `expressionLang`;
- há 8 tipos de estado (`event`, `operation`, `switch`, `sleep`, `parallel`,
  `inject`, `foreach`, `callback`), cada um com campos próprios, mais as
  definições relacionadas (function, event, auth, correlation, onEvents,
  action, subflow, functionRef, eventRef, retry, transition, end, error,
  timeouts, compensação, continueAs, metadata).

Os schemas oficiais estão em `schema/` da branch `0.8.x`: `workflow.json`,
`common.json`, `functions.json`, `events.json`, `retries.json`, `auth.json`,
`secrets.json`, `timeouts.json` e `errors.json`. Todos declaram
`draft-07`, não Draft 2020-12.

## Autoria em HCL

Esta é a parte que as duas estratégias precisam resolver, e o que muda entre
elas é onde o mapeamento mora, não se ele existe.

### Forma pretendida

```hcl
id          = "greeting"
specVersion = "0.8"
name        = "Greeting Workflow"
start       = "Greet"

function "greetingFunction" {
  operation = "file://myapis/greetingapis.json#greeting"
}

state "operation" "Greet" {
  action "greet" {
    functionRef {
      refName   = "greetingFunction"
      arguments = { name = "$${ .person.name }" }
    }
  }
  end = true
}
```

O alvo é a definição conforme:

```json
{
  "id": "greeting", "specVersion": "0.8", "name": "Greeting Workflow",
  "start": "Greet",
  "functions": [
    {"name": "greetingFunction", "operation": "file://myapis/greetingapis.json#greeting"}
  ],
  "states": [
    {"type": "operation", "name": "Greet", "end": true,
     "actions": [
       {"name": "greet",
        "functionRef": {"refName": "greetingFunction",
                        "arguments": {"name": "${ .person.name }"}}}
     ]}
  ]
}
```

### Regras de conversão

| Construção HCL | OWS |
| --- | --- |
| `state "<tipo>" "<nome>"` | elemento de `states` com `type` e `name` |
| `function`, `event`, `retry`, `error`, `auth` com um rótulo | elemento da coleção plural, com `name` |
| `action "<nome>"` dentro de um estado | elemento de `actions` |
| `branch "<nome>"`, `dataCondition "<nome>"`, `eventCondition "<nome>"` | `branches`, `dataConditions`, `eventConditions` |
| `functionRef`, `eventRef`, `transition`, `stateDataFilter`, `actionDataFilter`, `eventDataFilter`, `timeouts` sem rótulo | objeto único, não array |
| `end = true` ou bloco `end { ... }` | `end` booleano ou objeto, conforme escrito |
| `subFlowRef = "orderworkflow"` ou bloco `subFlowRef { ... }` | string ou objeto, conforme escrito |
| `"$${ ... }"` | expressão `"${ ... }"` |

### Rótulos são a única fonte de identidade

- `state` exige dois rótulos, tipo e nome, porque `type` e `name` são
  obrigatórios na especificação;
- `function`, `event`, `retry`, `error` e `auth` exigem um rótulo;
- `action` aceita rótulo opcional — o `name` de uma action é opcional na
  especificação; sem rótulo, o elemento sai sem `name`;
- declarar `name` ou `type` como atributo dentro de um bloco rotulado é erro,
  para não haver duas fontes de verdade;
- `id`, opcional em estados e actions, continua sendo atributo comum.

### Dois pontos verificados na branch

Rodando a CLI de `feat/go-port` sobre o exemplo acima:

1. **A colisão de sintaxe é real e o escape resolve.** `${ }` é interpolação
   em HCL e é também a forma das expressões OWS. Escrito sem escape, o parser
   recusa o arquivo:

   ```text
   naked.hcl: line 2, column 12: Invalid expression: Expected the start of an
   expression, but found an invalid expression token.
   ```

   Escrito como `"$${ .person.name }"`, o modelo canônico recebe a string
   literal `${ .person.name }`, que é exatamente o que a OWS espera. O escape
   precisa entrar na documentação e o caminho inverso (OWS para HCL) precisa
   reescrever `${` como `$${`.

2. **Todo bloco vira array no modelo canônico**, inclusive os que a OWS define
   como objeto único: `functionRef` sai como
   `[{"__is_block__": true, "__labels__": [], "refName": "..."}]`. Colapsar
   array de um elemento para objeto exige saber, por campo, se a OWS espera
   array ou objeto — é o núcleo do mapeamento e o que separa as estratégias.

## Exemplo de referência

`0001-ows/aprovacao-pedido.hcl` e `0001-ows/aprovacao-pedido.json` são o mesmo
workflow nas duas pontas do mapeamento: verificação de crédito com retry,
decisão por `switch` e dois desfechos. Servem de caso de teste da
implementação.

O HCL passa por `hcl-utils validate` sem diagnóstico, e o JSON foi validado
contra `workflow.json` oficial da 0.8 num spike com
`santhosh-tekuri/jsonschema/v6` — a mesma biblioteca já usada por
`internal/schemas`.

### Blocos sem rótulo usam o nome do campo OWS

O exemplo fecha uma lacuna da tabela de conversão. Blocos rotulados usam o
nome singular (`state`, `function`, `retry`, `error`, `action`,
`dataCondition`); blocos sem rótulo usam o **nome exato do campo OWS**
(`functionRef`, `actionDataFilter`, `onErrors`, `defaultCondition`). Quando o
schema declara array, blocos repetidos são acrescentados na ordem; quando
declara objeto, um segundo bloco é erro.

`transition` aceita as duas formas da especificação: atributo
`transition = "ProximoEstado"` para a forma string, bloco
`transition { ... }` para a forma objeto.

## Referências externas por URI

A especificação usa URI em dois lugares distintos, e só um deles é opcional.

**URI de coleção.** Substitui o array inline. O recurso apontado é um
documento com a chave plural na raiz, não um array solto:

| Campo | Forma inline | Forma URI |
| --- | --- | --- |
| `functions`, `events`, `retries` | array | `"http://myhost:8080/functiondefs.json"` |
| `errors`, `auth`, `secrets` | array | `"file://documents/reusable/errors.json"` |
| `constants`, `timeouts` | objeto | `"file://workflowconstants.json"` |
| `dataInputSchema` | objeto | URI do JSON Schema |

Em HCL: `functions = "file://.hcl-utils/ows/functions.json"`.

**URI de operação.** Dentro de `function.operation`, e sem alternativa inline:
`file://myapi.json#helloWorld` (OpenAPI),
`file://streetlightsapi.yaml#onLightMeasured` (AsyncAPI),
`file://myuserservice.proto#UserService#ListUsers` (gRPC). Aparece em todo
workflow que chame funções.

### Decisão

- `file://` em URI de coleção é **resolvido**, relativo à raiz do projeto de
  contratos; caminho que escape dessa raiz é erro, como já vale para contratos
  e addons.
- `http(s)://` **falha por padrão**. A flag `--resolve-remote` habilita a
  busca. Validação não faz rede sem pedido explícito: CI sem saída para a
  internet, timeout, cache e superfície de SSRF não valem o ganho.
- Quando um recurso não é resolvido, o lint de referências
  (`functionRef.refName` aponta para algo declarado) **degrada para aviso**.
  Nunca silêncio, nunca falso positivo.
- Declarar a coleção nas duas formas — `functions = "file://..."` junto com
  blocos `function "x" { }` — é erro: a especificação trata as duas como o
  mesmo campo.
- URI de operação continua string opaca. Não é resolvida nem validada;
  verificar o alvo exigiria abrir documentos OpenAPI, AsyncAPI ou `.proto` e
  resolver fragmentos, o que está fora do escopo.

## Superfície de CLI

`ows` entra como **perfil**, não como formato. `--input-format` escolhe parser
e extensões descobertas; `--output-format` escolhe serialização — `tf`, por
exemplo, é serialização HCL com outra extensão. OWS não é serialização: é a
forma do documento, publicável tanto em JSON quanto em YAML. Tratá-la como
formato deixaria `--output-format ows` sem resposta para qual arquivo escrever.

- `validate` e `synth` recebem `--profile ows@0.8`; contratos ganham o campo
  `profile`.
- Entrada continua `hcl`, `json` ou `yaml`; saída continua `json` ou `yaml`.
  Saída em HCL só no caminho inverso, quando existir.
- O perfil ativa as três coisas de uma vez: o mapeamento de blocos, o schema
  oficial e o lint semântico. `--schema ows@0.8` deixa de ser necessário.

Esta decisão substitui a menção a `--input-format ows` que constava das
estratégias abaixo.

## Atrito com o modelo atual

1. **Draft.** A ADR 0028 fixa Draft 2020-12; os schemas da OWS são draft-07.
   O spike mostrou que o atrito é menor do que parecia: `DefaultDraft` só vale
   quando o documento não declara `$schema`, então os nove schemas compilam
   sem alteração mesmo com `DefaultDraft(Draft2020)` no lugar. O que precisa
   mudar é o texto da ADR e a redação dos diagnósticos, que hoje dizem
   "Draft 2020-12".
2. **Blocos versus arrays.** Tratado em *Autoria em HCL*.
3. **Leitura fora do documento.** Resolver `file://` quebra a premissa de que
   cada documento é validado isoladamente do sistema de arquivos. O limite é a
   raiz do projeto de contratos, e a resolução acontece antes do schema.

---

## Estratégia A — OWS como formato de primeira classe

O mapeamento mora num modelo tipado da especificação.

### Como funciona

1. `internal/ows/model.go` traduz as tabelas da especificação em structs Go:
   `Workflow`, `State` (com os 8 tipos), `Action`, `FunctionRef`, `EventRef`,
   `Retry`, `Transition`, `End`, `Timeouts`, `Error`, `Auth`. Campos
   poliformes viram tipos com `UnmarshalJSON`/`UnmarshalYAML` próprios
   (`StringOrObject`, `InlineOrURI[T]`). Array ou objeto por campo é
   consequência do tipo declarado.
2. `internal/ows/decode.go` converte um `*canonical.Object` no modelo tipado e
   `encode.go` faz o caminho de volta, preservando a ordem dos `states`.
3. `internal/ows/hcl.go` aplica as regras de conversão nas duas direções,
   incluindo rótulos e o escape `$${`.
4. `internal/ows/resolve.go` resolve URI de coleção conforme a decisão acima.
5. `internal/ows/validate.go` aplica as regras que schema nenhum expressa:
   `id` XOR `key`; `start` aponta para um estado existente; nomes de estados
   únicos; toda `transition` e `compensatedBy` resolvem; exatamente um estado
   inicial; todo `functionRef`/`eventRef` referencia algo declarado; toda
   expressão está na forma `${ }`.
6. `internal/cli` ganha `--profile ows@0.8` em `validate` e `synth`, e o campo
   `profile` no contrato.

### Consequências

Saída conforme por construção, diagnósticos que citam o campo da
especificação (`$.states[2].transition: estado "Approve" não existe`) e o
caminho inverso, de OWS para HCL, sai do mesmo modelo — útil para importar
workflows que já existem em JSON.

O custo é uma segunda representação a manter: entre 1.500 e 2.500 linhas de Go
mais testes, e uma revisão do modelo a cada versão da especificação. Campos
poliformes exigem `Unmarshal` manual e são a maior fonte de bug.

### Esforço

De 5 a 8 dias de trabalho, aproximadamente. O caminho crítico é o modelo dos
8 estados e das definições relacionadas (3 a 4 dias); o mapeamento HCL e a CLI
levam de 1 a 2 dias; o resto é teste contra os exemplos da especificação.

---

## Estratégia B — schemas oficiais embutidos e mapeamento derivado

O mapeamento mora nos schemas oficiais, não em código escrito à mão.

### Como funciona

1. Os nove arquivos de `schema/` da branch `0.8.x` são copiados para
   `internal/ows/schema/` e incorporados com `go:embed`, resolvidos entre si
   por `$id` num `jsonschema.Compiler` pré-carregado — sem rede em tempo de
   execução.
2. `internal/schemas` passa a respeitar o `$schema` declarado no arquivo em
   vez de assumir Draft 2020-12, e ganha `LoadBuiltin("ows@0.8")`.
3. `internal/ows/mapping.go` percorre o documento canônico junto com o schema
   compilado: o `type` de cada propriedade decide se um bloco vira elemento de
   array ou objeto único, e o plural do campo vem do próprio schema. Só os
   rótulos precisam de uma tabela escrita à mão — cerca de dez entradas. O
   escape `$${` e a checagem de coleção declarada em duas formas ficam aqui.
4. `internal/ows/resolve.go` resolve URI de coleção conforme a decisão acima,
   antes da validação de schema.
5. `internal/ows/validate.go` valida cada estado contra o sub-schema do seu
   `type` antes de validar o documento inteiro. Sem isso os diagnósticos são
   inúteis: `states` é um `anyOf` sobre os 8 tipos de estado, e um único campo
   errado produz falha em todos os ramos — no spike, trocar um `condition` de
   string para número gerou mais de trinta linhas de violação, quase todas
   sobre tipos de estado que o documento nem usa.
6. O lint semântico roda direto sobre `*canonical.Object`, sem modelo tipado —
   as mesmas regras do item 5 da Estratégia A, aproximadamente 300 linhas.
7. `--profile ows@0.8` em `validate` e `synth` e o campo `profile` no
   contrato ativam mapeamento, schema e lint. Contratos e addons seguem
   valendo sem alteração.

### Consequências

Cobertura de estrutura completa desde o primeiro dia, porque vem dos schemas
oficiais, e atualizar para 0.9 é trocar arquivos embutidos: o mapeamento
acompanha, já que é derivado deles. O contrato de saída atual não muda.

Em troca, não há modelo tipado: os diagnósticos de estrutura têm a redação da
biblioteca de schema, e o caminho inverso (OWS para HCL) depende de percorrer
o schema ao contrário, o que é possível mas menos direto do que em A.

### Esforço

De 5 a 6 dias. Um dia para embutir e resolver os schemas mais o ajuste de
draft em `internal/schemas`; um a dois dias para o mapeamento derivado; meio
dia para a resolução de `file://`; um dia para a seleção de sub-schema por
tipo de estado; um dia para o lint semântico e o comando.

---

## Comparação

| Critério | A: formato de primeira classe | B: mapeamento derivado do schema |
| --- | --- | --- |
| Esforço inicial | 5 a 8 dias | 5 a 6 dias |
| Autoria em HCL | sim, pelo modelo tipado | sim, derivada dos schemas |
| Cobertura de estrutura | o que for modelado | total, vinda dos schemas |
| Regras semânticas | sim | sim |
| Saída conforme garantida | por construção | por validação |
| Caminho inverso (OWS para HCL) | direto | possível, menos direto |
| Custo por versão da spec | revisar o modelo | trocar arquivos |
| Superfície nova de código | 1.500 a 2.500 linhas | ~800 linhas |
| ADRs afetadas | 0002, 0007, 0026, 0028 | 0002, 0026, 0028 |

## Estratégia escolhida

**B**, com **A** como evolução. Com autoria em HCL no escopo, as duas
estratégias precisam do mesmo mapeamento; a diferença é que B o deriva dos
schemas oficiais e paga só a tabela de rótulos, enquanto A o obtém de um
modelo tipado que precisa ser reescrito a cada versão da especificação. B
chega em cinco a seis dias e o lint semântico que ela cria é exatamente o
que A reaproveitaria. A passa à frente se importar workflows OWS existentes de
volta para HCL virar requisito, ou se os diagnósticos da biblioteca de schema
se mostrarem insuficientes na prática.

## Decisões registradas

- [x] Autoria em HCL é requisito; mapeamento e rótulos definidos.
- [x] URI de coleção: `file://` resolvido dentro da raiz do projeto,
      `http(s)://` só com `--resolve-remote`, lint degrada para aviso quando
      não resolve. URI de operação fica opaca.
- [x] `ows` é perfil (`--profile ows@0.8`), não formato de entrada ou saída.
- [x] Rótulos de bloco são a única fonte de identidade; `name` e `type` como
      atributo em bloco rotulado são erro. Bloco sem rótulo usa o nome exato
      do campo OWS.
- [x] Estratégia B escolhida.

## O que foi entregue

- `internal/ows/schema/` com os nove schemas oficiais embutidos por `go:embed`,
  resolvidos entre si por `$id`, sem rede;
- `internal/ows/mapping.go`, com a tabela de dez blocos rotulados e o resto
  derivado dos schemas;
- `internal/ows/resolve.go`, com `file://` limitado à raiz do projeto e
  `--resolve-remote` como única porta para a rede;
- `internal/ows/validate.go`, com validação por tipo de estado antes do
  documento inteiro e as regras semânticas;
- `--profile ows@0.8` em `validate` e `synth`, e o campo `profile` no contrato;
- ADR 0032, além de README, casos de uso e glossário.

`--schema ows@0.8` não foi implementado: o perfil já carrega o schema, como a
decisão de superfície de CLI previa. A ADR 0028 continua valendo para schemas
de contrato, com a ressalva registrada na ADR 0032 sobre o draft declarado.
