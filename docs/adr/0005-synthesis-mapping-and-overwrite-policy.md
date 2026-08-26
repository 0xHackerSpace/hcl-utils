# ADR 0005: Mapeamento da síntese e política de sobrescrita

## Status

Aceito.

## Decisão

- Cada arquivo de entrada produz exatamente um arquivo de saída.
- Para entrada em diretório, o caminho relativo do arquivo será preservado sob
  o diretório de saída.
- `synth` aceitará qualquer combinação dos formatos de entrada e saída
  suportados.
- Na ausência de `--input-format`, o formato assumido será `hcl`.
- A execução falhará se um destino já existir. A sobrescrita exige
  `--overwrite`.

## Consequências

Não haverá mesclagem implícita entre documentos. A implementação deverá
determinar todos os destinos e detectar colisões antes de iniciar as escritas.
