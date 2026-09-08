# Chamado 0001: OWS — Open Workflow Specification

## Status

Aberto. Aguardando escolha de estratégia. Autoria em HCL é requisito.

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
HCL é requisito, não alternativa: as duas estratégias abaixo precisam entregar
o mapeamento descrito na próxima seção.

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
| `function "<nome>"` | elemento de `functions` com `name` |
| `event`, `retry`, `error`, `auth` com um rótulo | elemento de `events`, `retries`, `errors`, `auth` com `name` |
| `action "<nome>"` dentro de um estado | elemento de `actions` |
| `branch "<nome>"`, `dataCondition "<nome>"`, `eventCondition "<nome>"` | `branches`, `dataConditions`, `eventConditions` |
| `functionRef`, `eventRef`, `subFlowRef`, `transition`, `stateDataFilter`, `actionDataFilter`, `eventDataFilter`, `timeouts` sem rótulo | objeto único, não array |
| `end = true` ou bloco `end { ... }` | `end` booleano ou objeto, conforme escrito |
| `"$${ ... }"` | expressão `"${ ... }"` |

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

## Atrito com o modelo atual

1. **Draft.** A ADR 0028 fixa Draft 2020-12. Os schemas da OWS são draft-07.
   `jsonschema/v6` compila os dois, mas a decisão registrada precisa ser
   revista para aceitar o draft declarado em `$schema`.
2. **Blocos versus arrays.** Tratado na seção anterior.
3. **Referências externas.** `functions: "http://host/defs.json"` é válido. Uma
   validação que resolva URIs sai do modelo atual, em que cada documento é
   lido e validado isoladamente do sistema de arquivos.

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
3. `internal/ows/hcl.go` aplica as regras da tabela acima nas duas direções,
   incluindo o escape `$${`.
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
   rótulos precisam de uma tabela escrita à mão — cerca de dez entradas
   (`state` para `type` e `name`, `function`/`event`/`retry`/`error`/`auth`
   para `name`, e assim por diante). O escape `$${` é tratado aqui.
4. `hcl-utils ows validate --input <caminho>` roda o schema embutido mais o
   lint semântico — as mesmas regras do item 4 da Estratégia A, porém direto
   sobre `*canonical.Object`, sem modelo tipado (aproximadamente 300 linhas).
5. `hcl-utils ows synth` publica JSON ou YAML conforme, aplicando o
   mapeamento antes da escrita. O pipeline de contratos e addons continua
   valendo.

### Consequências

Cobertura de estrutura completa desde o primeiro dia, porque vem dos schemas
oficiais, e atualizar para 0.9 é trocar arquivos embutidos: o mapeamento
acompanha, já que é derivado deles. O contrato de saída atual não muda.

Em troca, não há modelo tipado: os diagnósticos de estrutura têm a redação da
biblioteca de schema, e o caminho inverso (OWS para HCL) depende de percorrer
o schema ao contrário, o que é possível mas menos direto do que em A.

### Esforço

De 3 a 4 dias. Um dia para embutir e resolver os schemas mais o ajuste de
draft em `internal/schemas`; um a dois dias para o mapeamento derivado; um dia
para o lint semântico e o comando.

---

## Comparação

| Critério | A: formato de primeira classe | B: mapeamento derivado do schema |
| --- | --- | --- |
| Esforço inicial | 5 a 8 dias | 3 a 4 dias |
| Autoria em HCL | sim, pelo modelo tipado | sim, derivada dos schemas |
| Cobertura de estrutura | o que for modelado | total, vinda dos schemas |
| Regras semânticas | sim | sim |
| Saída conforme garantida | por construção | por validação |
| Caminho inverso (OWS para HCL) | direto | possível, menos direto |
| Custo por versão da spec | revisar o modelo | trocar arquivos |
| Superfície nova de código | 1.500 a 2.500 linhas | ~700 linhas |
| ADRs afetadas | 0002, 0007, 0026, 0028 | 0002, 0026, 0028 |

## Recomendação

**B**, com **A** como evolução. Com autoria em HCL no escopo, as duas
estratégias precisam do mesmo mapeamento; a diferença é que B o deriva dos
schemas oficiais e paga só a tabela de rótulos, enquanto A o obtém de um
modelo tipado que precisa ser reescrito a cada versão da especificação. B
chega em três a quatro dias e o lint semântico que ela cria é exatamente o que
A reaproveitaria. A passa à frente se importar workflows OWS existentes de
volta para HCL virar requisito, ou se os diagnósticos da biblioteca de schema
se mostrarem insuficientes na prática.

## Pendências antes de implementar

- [x] Autoria em HCL é requisito — confirmado; o mapeamento está definido acima.
- [ ] `functions`/`events`/`auth`/`retries` como URI: falhar, ignorar ou resolver?
- [ ] `ows` vira formato de contrato ou apenas schema reservado?
- [ ] Os rótulos de bloco são obrigatórios ou os campos `name`/`type` também
      podem ser escritos como atributos comuns?
