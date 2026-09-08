# Chamado 0001: OWS — Open Workflow Specification

## Status

Aberto. Aguardando escolha de estratégia.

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

Permitir escrever definições de workflow OWS em HCL e publicá-las como JSON ou
YAML conformes, e validar definições já existentes em qualquer um dos três
formatos.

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

## Atrito com o modelo atual

1. **Draft.** As ADRs 0026 e 0028 fixam Draft 2020-12. Os schemas da OWS são
   draft-07. `jsonschema/v6` compila os dois, mas a decisão registrada
   precisa ser revista para aceitar o draft declarado em `$schema`.
2. **Blocos versus arrays.** O modelo canônico representa blocos HCL com
   `__is_block__` e `__labels__`. A OWS não tem blocos: `states`, `functions`
   e `events` são arrays de objetos planos. Escrever workflow em HCL exige uma
   regra de conversão de blocos rotulados para elementos de array.
3. **Referências externas.** `functions: "http://host/defs.json"` é válido. Uma
   validação que resolva URIs sai do modelo atual, em que cada documento é
   lido e validado isoladamente do sistema de arquivos.

---

## Estratégia A — OWS como formato de primeira classe

Um pacote `internal/ows` com o modelo tipado da especificação e um formato de
saída próprio.

### Como funciona

1. `internal/ows/model.go` traduz as tabelas da especificação em structs Go:
   `Workflow`, `State` (com os 8 tipos), `Action`, `FunctionRef`, `EventRef`,
   `Retry`, `Transition`, `End`, `Timeouts`, `Error`, `Auth`. Campos
   poliformes viram tipos com `UnmarshalJSON`/`UnmarshalYAML` próprios
   (`StringOrObject`, `InlineOrURI[T]`).
2. `internal/ows/decode.go` converte um `*canonical.Object` no modelo tipado e
   `encode.go` faz o caminho de volta, preservando a ordem dos `states`.
3. `internal/ows/hcl.go` define a convenção de autoria em HCL: cada bloco
   `state "operation" "MyState"` vira `{"type": "operation", "name":
   "MyState", ...}` no array `states`; o mesmo vale para `function`, `event`,
   `retry` e `error`. Atributos com `__expression__` viram a string
   `${ ... }`.
4. `internal/ows/validate.go` aplica as regras que schema nenhum expressa:
   `id` XOR `key`; `start` aponta para um estado existente; nomes de estados
   únicos; toda `transition` e `compensatedBy` resolvem; exatamente um estado
   inicial; todo `functionRef`/`eventRef` referencia algo declarado; toda
   expressão está na forma `${ }`.
5. `internal/cli` ganha `--input-format ows` e `--output-format ows` e um
   grupo `hcl-utils ows` com `validate` e `synth`. Contratos passam a aceitar
   `ows` nos formatos.

### Consequências

Saída conforme por construção, diagnósticos que citam o campo da
especificação (`$.states[2].transition: estado "Approve" não existe`) e uma
base pronta para gerar HCL a partir de workflows já existentes.

O custo é uma segunda representação a manter: entre 1.500 e 2.500 linhas de Go
mais testes, e uma revisão do modelo a cada versão da especificação. Campos
poliformes exigem `Unmarshal` manual e são a maior fonte de bug.

### Esforço

De 5 a 8 dias de trabalho, aproximadamente. O caminho crítico é o modelo dos
8 estados e das definições relacionadas (3 a 4 dias); a convenção HCL e a CLI
levam de 1 a 2 dias; o resto é teste contra os exemplos da especificação.

---

## Estratégia B — schemas oficiais embutidos e lint semântico

Nenhum formato novo. A OWS entra como um schema conhecido do pipeline que já
existe, mais uma camada fina de regras.

### Como funciona

1. Os nove arquivos de `schema/` da branch `0.8.x` são copiados para
   `internal/ows/schema/` e incorporados com `go:embed`, resolvidos entre si
   por `$id` num `jsonschema.Compiler` pré-carregado — sem rede em tempo de
   execução.
2. `internal/schemas` passa a respeitar o `$schema` declarado no arquivo em
   vez de assumir Draft 2020-12, e ganha `LoadBuiltin("ows@0.8")`.
3. `contract create --schema ows@0.8` passa a ser aceito: o nome reservado
   resolve para o schema embutido em vez de um caminho em
   `.hcl-utils/schemas/`.
4. Um comando `hcl-utils ows validate --input <caminho>` roda o schema
   embutido mais o lint semântico — as mesmas regras do item 4 da Estratégia
   A, porém operando direto sobre `*canonical.Object`, sem modelo tipado
   (aproximadamente 300 linhas).
5. A conversão de HCL para OWS fica com o autor do documento: quem escreve em
   HCL usa listas de objetos (`states = [{...}, {...}]`), não blocos. A
   síntese continua sendo `synth --output-format json|yaml`.

### Consequências

Cobertura de estrutura completa desde o primeiro dia, porque vem dos schemas
oficiais, e atualizar para 0.9 é trocar arquivos embutidos. O pipeline de
contratos e addons funciona sem alteração.

Em troca, não há modelo tipado: os diagnósticos de estrutura têm a redação da
biblioteca de schema, a autoria em HCL fica menos idiomática (listas de
objetos em vez de blocos rotulados) e nada garante que a saída de um addon
continue conforme, a menos que o contrato revalide.

### Esforço

Cerca de 2 dias. Um dia para embutir e resolver os schemas mais o ajuste de
draft em `internal/schemas`; um dia para o lint semântico e o comando.

---

## Comparação

| Critério | A: formato de primeira classe | B: schemas embutidos |
| --- | --- | --- |
| Esforço inicial | 5 a 8 dias | ~2 dias |
| Cobertura de estrutura | o que for modelado | total, vinda dos schemas |
| Regras semânticas | sim | sim |
| Autoria em HCL | blocos rotulados | listas de objetos |
| Saída conforme garantida | por construção | por validação |
| Custo por versão da spec | revisar o modelo | trocar arquivos |
| Superfície nova de código | 1.500 a 2.500 linhas | ~400 linhas |
| ADRs afetadas | 0002, 0007, 0026, 0028 | 0026, 0028 |

## Recomendação

Começar por B e manter A como evolução. B entrega validação conforme em dois
dias, reaproveita contratos, schemas e addons sem alterar o contrato de saída,
e o lint semântico que ela cria é exatamente o que A precisaria depois. A só
se justifica quando existir demanda por autoria em HCL com blocos rotulados ou
por converter workflows OWS existentes de volta para HCL.

## Pendências antes de implementar

- Confirmar se a autoria em HCL é requisito ou se validar JSON e YAML basta.
- Decidir o comportamento diante de `functions`/`events`/`auth`/`retries` como
  URI: falhar, ignorar ou resolver.
- Decidir se `ows` vira formato de contrato ou apenas um schema reservado.
