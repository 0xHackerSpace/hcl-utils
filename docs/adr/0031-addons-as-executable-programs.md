# ADR 0031: Addons como programas executáveis

## Status

Aceito. Substitui as ADRs 0018, 0019 e 0022, e substitui parcialmente as ADRs
0023 e 0024.

## Contexto

Addons eram módulos Python carregados no processo da CLI, com a assinatura
`run(data: AddonData) -> AddonData`. Com a CLI em Go (ADR 0030) não há
interpretador embutido, e vincular addons a uma única linguagem passou a ser
uma restrição sem contrapartida.

## Decisão

Um addon será um arquivo executável em `.hcl-utils/addons/<nome>`, sem
extensão, com o nome obedecendo a `[a-z0-9-]+`.

A CLI executará o addon com a raiz do projeto como diretório de trabalho,
entregando no `stdin` um objeto JSON e esperando o mesmo objeto, transformado,
no `stdout`:

```json
{
  "version": 1,
  "context": {
    "project_root": "...", "contract_name": "...",
    "input_format": "hcl", "output_format": "json", "addons_mode": "batch"
  },
  "document":  {"data": {}, "source": "...", "relative_path": "..."},
  "documents": [{"data": {}, "source": "...", "relative_path": "..."}]
}
```

Em `addons_mode: each`, apenas `document` é preenchido e `documents` é `null`;
em `batch`, o inverso. Os campos de `context` também são exportados como
`HCL_UTILS_PROJECT_ROOT`, `HCL_UTILS_CONTRACT_NAME`, `HCL_UTILS_INPUT_FORMAT`,
`HCL_UTILS_OUTPUT_FORMAT` e `HCL_UTILS_ADDONS_MODE`.

A resposta precisa preservar `context`, a quantidade e a ordem dos documentos,
`source` e `relative_path`; somente cada `data` pode mudar. Status de saída
diferente de zero, resposta ilegível ou resposta que viole essas regras falham
a síntese antes de qualquer publicação, e o `stderr` do addon entra no
diagnóstico.

`addons create` gerará um esqueleto `sh` executável que devolve a requisição
sem alterações e documenta o protocolo. `addons list` reportará como erro todo
arquivo do diretório que não seja um executável comum de nome válido.

## Consequências

Addons podem ser escritos em qualquer linguagem e são isolados em um processo
próprio, sem acesso ao estado interno da CLI. O custo é uma execução de
processo por addon (por documento no modo `each`) e a serialização do documento
em JSON na ida e na volta.

Addons Python existentes precisam ser reescritos: `run(data)` dá lugar a um
programa que lê `stdin` e escreve `stdout`, e o arquivo perde a extensão `.py`
e ganha o bit de execução.
