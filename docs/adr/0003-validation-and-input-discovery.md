# ADR 0003: Validação e descoberta de entradas

## Status

Aceito.

## Contexto

A CLI precisa aceitar um arquivo ou diretório como entrada e validar conteúdos
HCL antes da síntese.

## Decisão

- A validação inicial verificará sintaxe e análise, sem regras semânticas de
  domínio.
- Diretórios serão percorridos recursivamente.
- `--input-format` selecionará os arquivos elegíveis:
  - `hcl`: `*.hcl` e `*.tf`;
  - `json`: `*.json`;
  - `yaml`: `*.yaml`.
- Em execução sobre várias entradas, todos os arquivos serão analisados antes
  de qualquer saída ser escrita. Os diagnósticos encontrados serão apresentados
  juntos e a operação falhará se houver erros.

## Consequências

As extensões não determinarão o formato por conta própria: `--input-format`
controla a descoberta. A implementação deve separar descoberta, análise,
coleta de diagnósticos e escrita.
