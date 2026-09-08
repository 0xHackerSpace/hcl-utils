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

Addons são programas executáveis em `.hcl-utils/addons/`, executados depois do
schema e antes da saída. Podem ser escritos em qualquer linguagem: o addon lê
uma requisição JSON no `stdin` e escreve a requisição transformada no `stdout`.

### Criar e listar addons

```bash
hcl-utils addons create adicionar-origem
hcl-utils addons list
```

O esqueleto gerado é um script `sh` que devolve a requisição sem alterações e
documenta o protocolo. Edite `.hcl-utils/addons/adicionar-origem` para incluir
um atributo em cada documento:

```python
#!/usr/bin/env python3
import json
import sys

data = json.load(sys.stdin)
for document in data["documents"]:
    document["data"]["generated_by"] = "hcl-utils"
json.dump(data, sys.stdout)
```

O arquivo precisa do bit de execução:

```bash
chmod +x .hcl-utils/addons/adicionar-origem
```

### Contrato com addon em lote

`batch` é o padrão: o addon recebe todos os documentos em `documents` e recebe
`document` como `null`.

```bash
hcl-utils contract create json-com-origem \
  --input assets/hcl \
  --output assets/json-output \
  --output-format json \
  --addons adicionar-origem
```

### Contrato com addon por documento

No modo `each`, o addon recebe um documento em `document` e `documents` como
`null`.

```bash
hcl-utils contract create json-com-normalizacao \
  --input assets/hcl \
  --output assets/json-output \
  --output-format json \
  --addons normalizar-nomes \
  --addons-mode each
```

Um addon deve devolver a mesma estrutura, preservar `context`, a quantidade de
documentos, `source` e `relative_path`, e alterar apenas cada `data`.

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

## Casos de uso avançados

Os exemplos abaixo mostram quando schemas e addons são necessários: o schema
bloqueia estruturas inválidas; o addon aplica regras ou transforma dados já
válidos; e o contrato torna o fluxo repetível no CI.

### 1. Governança de tags em recursos Terraform

Objetivo: converter JSON canônico para `.tf`, exigindo que exista uma coleção
de recursos e incluindo tags obrigatórias em todo recurso que já tenha o
atributo `tags`.

Crie `.hcl-utils/schemas/terraform-resources.yaml`:

```yaml
type: object
required: [resource]
properties:
  resource:
    type: array
    minItems: 1
    items:
      type: object
      required: [__is_block__, __labels__]
```

Crie o addon:

```bash
hcl-utils addons create aplicar-tags-governanca
```

Edite `.hcl-utils/addons/aplicar-tags-governanca` e torne-o executável:

```python
#!/usr/bin/env python3
import json
import sys

REQUIRED_TAGS = {
    "ManagedBy": "hcl-utils",
    "Environment": "production",
}

data = json.load(sys.stdin)
for document in data["documents"]:
    for resource in document["data"].get("resource", []):
        tags = resource.get("tags")
        if isinstance(tags, dict):
            for key, value in REQUIRED_TAGS.items():
                tags.setdefault(key, value)
json.dump(data, sys.stdout)
```

```bash
chmod +x .hcl-utils/addons/aplicar-tags-governanca
```

Crie e execute o contrato:

```bash
hcl-utils contract create recursos-com-governanca \
  --input assets/json \
  --input-format json \
  --output assets/terraform-output \
  --output-format tf \
  --schema .hcl-utils/schemas/terraform-resources.yaml \
  --addons aplicar-tags-governanca

hcl-utils contract run recursos-com-governanca
```

Use este padrão quando a organização precisa garantir atributos mínimos sem
permitir que arquivos fora da estrutura esperada sejam publicados.

### 2. Normalização de configurações por ambiente

Objetivo: receber vários JSONs de serviços, exigir um nome e um ambiente, e
normalizar o nome por documento antes de gerar HCL.

Crie `.hcl-utils/schemas/service-config.json`:

```json
{
  "type": "object",
  "required": ["service_name", "environment"],
  "properties": {
    "service_name": { "type": "string", "minLength": 3 },
    "environment": { "enum": ["dev", "staging", "production"] }
  }
}
```

Crie o addon por documento:

```bash
hcl-utils addons create normalizar-servico
```

Edite `.hcl-utils/addons/normalizar-servico` e torne-o executável:

```python
#!/usr/bin/env python3
import json
import re
import sys

data = json.load(sys.stdin)
document = data["document"]
name = document["data"]["service_name"].lower().strip()
document["data"]["service_name"] = re.sub(r"[^a-z0-9-]+", "-", name).strip("-")
json.dump(data, sys.stdout)
```

```bash
chmod +x .hcl-utils/addons/normalizar-servico
```

Crie e execute o contrato:

```bash
hcl-utils contract create servicos-normalizados \
  --input assets/service-json \
  --input-format json \
  --output assets/service-hcl \
  --output-format hcl \
  --schema .hcl-utils/schemas/service-config.json \
  --addons normalizar-servico \
  --addons-mode each

hcl-utils contract run servicos-normalizados
```

Este modo é útil quando cada arquivo representa uma unidade independente e a
transformação depende apenas do próprio documento.

### 3. Auditoria de regras de rede antes da síntese

Objetivo: impedir a geração de configurações Terraform se uma regra de rede
expuser a porta SSH para toda a internet. O schema garante que os campos
existem; o addon executa a política de segurança sobre o lote.

Crie `.hcl-utils/schemas/network-rules.yaml`:

```yaml
type: object
required: [security_rules]
properties:
  security_rules:
    type: array
    items:
      type: object
      required: [port, cidr]
      properties:
        port:
          type: integer
        cidr:
          type: string
```

Crie o addon:

```bash
hcl-utils addons create bloquear-ssh-publico
```

Edite `.hcl-utils/addons/bloquear-ssh-publico` e torne-o executável:

```python
#!/usr/bin/env python3
import json
import sys

data = json.load(sys.stdin)
violations = []
for document in data["documents"]:
    for rule in document["data"].get("security_rules", []):
        if rule["port"] == 22 and rule["cidr"] == "0.0.0.0/0":
            violations.append(document["relative_path"])
if violations:
    print("SSH público não permitido: " + ", ".join(violations), file=sys.stderr)
    sys.exit(1)
json.dump(data, sys.stdout)
```

```bash
chmod +x .hcl-utils/addons/bloquear-ssh-publico
```

Crie e execute o contrato:

```bash
hcl-utils contract create rede-segura \
  --input assets/network-json \
  --input-format json \
  --output assets/network-tf \
  --output-format tf \
  --schema .hcl-utils/schemas/network-rules.yaml \
  --addons bloquear-ssh-publico

hcl-utils contract run rede-segura
```

Se o schema falhar, o addon não executa. Se o addon encontrar SSH público, ele
sai com status diferente de zero, a execução falha e nenhum arquivo de saída é
publicado.

## Workflows OWS

O perfil `ows@0.8` traduz blocos HCL para a forma da Open Workflow
Specification e valida o resultado.

### Publicar um workflow escrito em HCL

```bash
hcl-utils synth \
  --input assets/workflows \
  --input-format hcl \
  --output publicado \
  --output-format json \
  --profile ows@0.8
```

### Validar workflows já escritos em JSON ou YAML

Um documento que já usa listas e objetos atravessa o mapeamento inalterado, e
por isso o perfil também serve para conferir definições existentes:

```bash
hcl-utils validate \
  --input assets/workflows \
  --input-format json \
  --profile ows@0.8
```

### Guardar o perfil em um contrato

```bash
hcl-utils contract create workflows \
  --input assets/workflows \
  --output publicado \
  --output-format yaml \
  --profile ows@0.8

hcl-utils contract run workflows
```

### Coleções guardadas fora do workflow

```hcl
functions = "file://definicoes/functions.json"
```

O arquivo apontado declara a mesma chave na raiz:

```json
{"functions": [{"name": "notificar", "operation": "file://apis/notificacao.json#enviar"}]}
```

Para buscar uma coleção em `http://` ou `https://`, acrescente
`--resolve-remote`. Sem a flag, a execução falha em vez de acessar a rede.
