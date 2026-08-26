# ADR 0009: Limites dos comandos e segurança no sistema de arquivos

## Status

Aceito.

## Decisão

- Cada execução aceita uma única raiz em `--input`, que pode ser arquivo ou
  diretório.
- `--overwrite` substitui somente destinos calculados na execução e nunca
  remove arquivos antigos.
- A busca recursiva não segue links simbólicos. Um link fornecido diretamente
  como entrada pode ser tratado como arquivo.
- `validate` recebe `--input`, `--input-format` e `--diagnostic-format`.
- `synth` recebe os argumentos de `validate` e também `--output`,
  `--output-format` e `--overwrite`.
- `--input-format` e `--output-format` assumem `hcl` por padrão.

## Consequências

O comportamento de escrita fica limitado aos destinos explicitamente derivados
da raiz de entrada, e a descoberta não atravessa limites inesperados da árvore
de arquivos.
