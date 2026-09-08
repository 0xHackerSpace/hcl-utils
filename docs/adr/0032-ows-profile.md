# ADR 0032: Perfil OWS 0.8

## Status

Aceito. Revisa parcialmente a ADR 0028.

## Contexto

A CLI valida e sintetiza documentos genéricos. A Open Workflow Specification
0.8 define um documento com estrutura própria: `states` obrigatório e
ordenado, nove campos que aceitam mais de um tipo, oito tipos de estado e
expressões escritas como `${ ... }`. Escrever essa definição em HCL é o
objetivo; publicá-la como JSON ou YAML conforme é o resultado.

## Decisão

A OWS entra como **perfil**, não como formato. `--input-format` escolhe parser
e extensões; `--output-format` escolhe serialização. OWS não é serialização: é
a forma do documento, publicável tanto em JSON quanto em YAML.

`validate` e `synth` recebem `--profile ows@0.8`, e o contrato ganha o campo
`profile`. O perfil ativa três coisas de uma vez:

1. **Mapeamento.** Blocos rotulados usam o nome singular e carregam a
   identidade nos rótulos: `state "<tipo>" "<nome>"` vira um elemento de
   `states` com `type` e `name`; o mesmo vale para `function`, `event`,
   `retry`, `error`, `auth`, `action`, `branch`, `dataCondition` e
   `eventCondition`. Todo bloco sem rótulo usa o nome exato do campo OWS. O
   schema decide se repetir o bloco constrói uma lista ou é erro. Declarar
   `name` ou `type` como atributo de um bloco rotulado é erro, assim como
   declarar a mesma coleção inline e por URI.
2. **Schema.** Os nove arquivos de `schema/` da especificação são embutidos no
   binário e resolvidos entre si por `$id`, sem rede. Cada estado é validado
   contra o schema do seu próprio tipo antes do documento inteiro.
3. **Regras semânticas.** Nomes de estado únicos, referências que resolvem
   (`transition`, `compensatedBy`, `refName`, `retryRef`, `errorRef`,
   `eventRefs`) e expressões que ocupam o valor inteiro.

Uma coleção declarada por URI é resolvida quando usa `file://` e aponta para
dentro da raiz do projeto. `http://` e `https://` falham, salvo
`--resolve-remote`. Quando uma coleção não pode ser conferida, suas
referências viram **aviso**: são relatadas e não falham a execução.

Expressões OWS são escritas em HCL como `"$${ ... }"`. `${ }` é interpolação
em HCL, então a forma sem escape não chega a ser lida.

## Consequências

Um workflow escrito em HCL é publicado conforme, e um workflow em JSON ou YAML
é validado sem alteração, porque um documento que já usa listas e objetos
atravessa o mapeamento inalterado.

Atualizar para uma versão nova da especificação é substituir os schemas
embutidos: o mapeamento acompanha, porque deriva deles. Só a tabela de dez
blocos rotulados é escrita à mão.

A validação por estado é o que mantém o diagnóstico legível: `states` é um
`anyOf` sobre os oito tipos, e um único campo errado falharia em todos os
ramos. A ADR 0028 continua valendo para schemas de contrato, mas a afirmação
de que a validação usa Draft 2020-12 passa a valer só quando o documento não
declara `$schema`: os schemas da OWS são draft-07 e compilam como tal.
