# Casos de uso

Este guia reúne combinações comuns dos comandos de `hcl-utils`. Execute os
exemplos a partir da raiz do projeto.

## Síntese direta

### HCL para JSON

Converte todos os arquivos `.hcl` e `.tf` sob `assets/terraform` para JSON,
preservando a estrutura de diretórios em `assets/output`.

```bash
hcl-utils synth \
  --input assets/terraform \
  --input-format hcl \
  --output assets/output \
  --output-format json
```

### JSON para HCL

Converte um documento JSON canônico em HCL.

```bash
hcl-utils synth \
  --input assets/output/example.json \
  --input-format json \
  --output assets/hcl-output/example.hcl \
  --output-format hcl
```

### YAML para HCL Terraform

Gera arquivos `.tf` a partir de YAML canônico.

```bash
hcl-utils synth \
  --input assets/yaml \
  --input-format yaml \
  --output assets/terraform-output \
  --output-format tf
```

### HCL para YAML

```bash
hcl-utils synth \
  --input assets/hcl \
  --input-format hcl \
  --output assets/yaml-output \
  --output-format yaml
```

### Sobrescrever saídas calculadas

Por padrão, a CLI falha se um destino já existir. Use `--overwrite` somente
quando quiser substituir as saídas daquela execução.

```bash
hcl-utils synth \
  --input assets/terraform \
  --output assets/output \
  --output-format json \
  --overwrite
```

## Validação de entrada

Valida todos os arquivos HCL de uma árvore sem criar saída:

```bash
hcl-utils validate --input assets/terraform --input-format hcl
```

Para uso em automação, obtenha diagnósticos em JSON:

```bash
hcl-utils validate \
  --input assets/json \
  --input-format json \
  --diagnostic-format json
```

## Contratos de síntese

Contratos salvam receitas em `.hcl-utils/contracts/` e podem ser executados de
qualquer subdiretório do projeto.

### Criar HCL para JSON

```bash
hcl-utils contract create hcl-para-json \
  --input assets/hcl \
  --input-format hcl \
  --output assets/json-output \
  --output-format json
```

### Criar JSON para HCL

```bash
hcl-utils contract create json-para-hcl \
  --input assets/json \
  --input-format json \
  --output assets/hcl-output \
  --output-format hcl
```

### Criar HCL para arquivos Terraform

```bash
hcl-utils contract create hcl-para-tf \
  --input assets/hcl \
  --input-format hcl \
  --output assets/terraform-output \
  --output-format tf
```

### Listar e executar contratos

```bash
hcl-utils contract list
hcl-utils contract run hcl-para-json
```

Para substituir somente os destinos daquela execução:

```bash
hcl-utils contract run hcl-para-json --overwrite
```

## Schemas de contrato

O schema é um JSON Schema Draft 2020-12 em JSON, YAML ou HCL. Ele é aplicado a
cada documento após a leitura e antes de addons e escrita.

Exemplo de `.hcl-utils/schemas/infra.yaml`:

```yaml
type: object
required: [resource]
properties:
  resource:
    type: array
```

Contrato com schema:

```bash
hcl-utils contract create infra-validada \
  --input assets/hcl \
  --output assets/json-output \
  --output-format json \
  --schema .hcl-utils/schemas/infra.yaml
```

Execute-o normalmente:

```bash
hcl-utils contract run infra-validada
```

Se qualquer documento violar o schema, a CLI mostra todos os diagnósticos e não
executa addons nem publica arquivos.

## Addons de contrato

Addons são módulos Python em `.hcl-utils/addons/`, executados depois do schema
e antes da saída.

### Criar e listar addons

```bash
hcl-utils addons create adicionar-origem
hcl-utils addons list
```

Edite `.hcl-utils/addons/adicionar-origem.py` para incluir um atributo em cada
documento:

```python
from hcl_utils.addons import AddonData


def run(data: AddonData) -> AddonData:
    for document in data.documents:
        document.data["generated_by"] = "hcl-utils"
    return data
```

### Contrato com addon em lote

`batch` é o padrão: o addon recebe todos os documentos em `data.documents`.

```bash
hcl-utils contract create json-com-origem \
  --input assets/hcl \
  --output assets/json-output \
  --output-format json \
  --addons adicionar-origem
```

### Contrato com addon por documento

No modo `each`, o addon usa `data.document`.

```bash
hcl-utils contract create json-com-normalizacao \
  --input assets/hcl \
  --output assets/json-output \
  --output-format json \
  --addons normalizar-nomes \
  --addons-mode each
```

Um addon deve retornar `AddonData`, preservar os documentos e seus caminhos, e
alterar apenas `document.data`.

## Fluxo completo

O exemplo abaixo combina schema, addon e conversão para Terraform:

```bash
hcl-utils contract create terraform-validado \
  --input assets/json \
  --input-format json \
  --output assets/terraform-output \
  --output-format tf \
  --schema .hcl-utils/schemas/infra.yaml \
  --addons normalizar-nomes \
  --addons-mode each

hcl-utils contract run terraform-validado
```

O fluxo é:

```text
input -> schema -> addons -> output
```
