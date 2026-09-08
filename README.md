# hcl-utils

CLI em Go para validar e sintetizar documentos HCL, JSON e YAML.

## Instalação

Requer Go 1.21 ou superior.

```bash
go install github.com/0xHackerSpace/hcl-utils/cmd/hcl-utils@latest
```

Para compilar a partir deste repositório:

```bash
make build   # gera ./bin/hcl-utils
make test    # executa a suíte de testes
make install # instala em $GOBIN (ou $GOPATH/bin)
```

## Uso

Validar um arquivo ou diretório HCL (a busca em diretórios é recursiva):

```bash
hcl-utils validate --input infra/
```

Converter uma árvore HCL para YAML, preservando seus caminhos relativos:

```bash
hcl-utils synth --input infra/ --output generated/ --output-format yaml
```

Os formatos de entrada disponíveis em `--input-format` são `hcl` (padrão),
`json` e `yaml`. Os formatos de saída são `hcl` (padrão), `json`, `yaml` e
`tf`; `tf` usa a serialização HCL com extensão `.tf`.

Por segurança, destinos existentes causam erro. Use `--overwrite` para
substituir somente os arquivos que seriam gerados nesta execução.

## Modelo JSON/YAML canônico

JSON e YAML representam o corpo de um documento HCL como um objeto na raiz.
Blocos e expressões usam chaves reservadas:

```yaml
resource:
  - __is_block__: true
    __labels__: [aws_s3_bucket, logs]
    bucket: logs
    region:
      __expression__: var.region
```

Strings comuns são literais. Atributos iniciados por `__` são reservados e
rejeitados, exceto `__is_block__`, `__labels__` e `__expression__` com a forma
mostrada acima. A ordem das chaves é preservada em todas as conversões.

Diagnósticos são emitidos em `stderr`; use `--diagnostic-format=json` para uma
lista JSON apropriada para automação. O código de saída é `0` em caso de
sucesso, `1` para erros de documento, contrato, schema ou addon, e `2` para
erros de uso da linha de comando.

## Contratos de síntese

Um contrato salva uma receita de síntese reutilizável no projeto. Crie um com
caminhos relativos ao diretório do projeto:

```bash
hcl-utils contract create gerar-yaml \
  --input assets/hcl \
  --output assets/output \
  --output-format yaml
```

O comando cria `.hcl-utils/contracts/gerar-yaml.yaml`. Liste as receitas e
execute uma delas de qualquer subdiretório do projeto:

```bash
hcl-utils contract list
hcl-utils contract run gerar-yaml
```

Use `--overwrite` em `contract create` ou `contract run` somente quando quiser
substituir explicitamente o arquivo de contrato ou seus destinos de saída.

### Schema de entrada

Um contrato pode validar cada documento de entrada antes de executar addons. O
schema usa JSON Schema Draft 2020-12 e pode ser JSON, YAML ou HCL:

```bash
hcl-utils contract create gerar-json-validado \
  --input assets/hcl \
  --output assets/output \
  --output-format json \
  --schema .hcl-utils/schemas/infra.yaml
```

Uma violação impede a execução de addons e a escrita de qualquer saída. O
diagnóstico indica o arquivo de entrada e o caminho da propriedade inválida.

## Addons de contratos

Addons são **programas executáveis** em `.hcl-utils/addons/`, executados entre
a leitura da entrada e a escrita da saída. Podem ser escritos em qualquer
linguagem: o addon lê uma requisição JSON no `stdin` e escreve a requisição
transformada no `stdout`.

```bash
hcl-utils addons create adicionar-metadado

hcl-utils contract create gerar-json \
  --input assets/hcl \
  --output assets/output \
  --output-format json \
  --addons adicionar-metadado \
  --addons-mode each
```

O arquivo fica em `.hcl-utils/addons/adicionar-metadado` (sem extensão, com o
bit de execução) e recebe:

```json
{
  "version": 1,
  "context": {
    "project_root": "/caminho/do/projeto",
    "contract_name": "gerar-json",
    "input_format": "hcl",
    "output_format": "json",
    "addons_mode": "each"
  },
  "document":  {"data": {}, "source": "...", "relative_path": "main.tf"},
  "documents": null
}
```

No modo `each`, apenas `document` é preenchido e `documents` é `null`; no padrão
`batch`, apenas `documents` é preenchido. Os mesmos valores de `context` também
chegam nas variáveis `HCL_UTILS_PROJECT_ROOT`, `HCL_UTILS_CONTRACT_NAME`,
`HCL_UTILS_INPUT_FORMAT`, `HCL_UTILS_OUTPUT_FORMAT` e `HCL_UTILS_ADDONS_MODE`,
e o diretório de trabalho é a raiz do projeto.

O addon deve devolver a mesma estrutura, preservando `context`, a quantidade de
documentos, `source` e `relative_path`; somente cada `data` pode ser
transformado. Sair com status diferente de zero falha o contrato antes de
qualquer publicação, e o que o addon escrever em `stderr` entra no diagnóstico.

Exemplo em Python que marca todos os documentos:

```python
#!/usr/bin/env python3
import json
import sys

data = json.load(sys.stdin)
for document in data["documents"]:
    document["data"]["generated_by"] = "hcl-utils"
json.dump(data, sys.stdout)
```

```bash
chmod +x .hcl-utils/addons/adicionar-metadado
hcl-utils addons list
```

## Perfil OWS

O perfil `ows@0.8` permite escrever uma definição da Open Workflow
Specification 0.8 em HCL e publicá-la como JSON ou YAML conforme:

```bash
hcl-utils synth \
  --input assets/workflows \
  --output publicado \
  --output-format yaml \
  --profile ows@0.8
```

Blocos rotulados viram elementos das coleções da especificação; blocos sem
rótulo usam o nome exato do campo:

```hcl
id          = "aprovacao"
specVersion = "0.8"
start       = "Aprovar"

function "notificar" {
  operation = "file://apis/notificacao.json#enviar"
}

state "operation" "Aprovar" {
  action "notificar" {
    functionRef {
      refName   = "notificar"
      arguments = { email = "$${ .cliente.email }" }
    }
  }
  end = true
}
```

Expressões OWS são escritas como `"$${ ... }"`, porque `${ }` sozinho é
interpolação de HCL e não chega a ser lido.

`hcl-utils validate --input assets/workflows --profile ows@0.8` confere a mesma
coisa sem escrever nada, e `contract create --profile ows@0.8` guarda o perfil
na receita.

Uma coleção guardada em outro documento (`functions = "file://definicoes.json"`)
é resolvida dentro da raiz do projeto. Endereços `http://` e `https://` só são
buscados com `--resolve-remote`; sem a flag, a execução falha em vez de acessar
a rede. Quando uma coleção não pode ser conferida, as referências a ela são
relatadas como aviso e não falham a execução.
