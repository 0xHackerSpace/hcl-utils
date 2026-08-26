# hcl-utils

CLI Python para validar e sintetizar documentos HCL, JSON e YAML.

## Instalação

Requer Python 3.10 ou superior.

```bash
pip install .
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
`json` e `yaml`. Os mesmos valores estão disponíveis em `--output-format`, cujo
padrão também é `hcl`.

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
mostrada acima.

Diagnósticos são emitidos em `stderr`; use `--diagnostic-format=json` para uma
lista JSON apropriada para automação.
