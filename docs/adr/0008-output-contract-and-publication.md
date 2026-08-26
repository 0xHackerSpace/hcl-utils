# ADR 0008: Contrato de saída e publicação em lote

## Status

Aceito.

## Decisão

- A extensão de cada destino será substituída por `.hcl`, `.json`, `.yaml` ou
  `.tf`, conforme `--output-format`.
- Colisões entre destinos calculados serão detectadas e causarão falha antes
  de qualquer escrita.
- JSON e YAML produzidos pela CLI usarão o modelo canônico, permitindo voltar a
  sintetizar HCL sem perder a distinção entre blocos, rótulos e expressões.
- Todo documento JSON/YAML de entrada deverá ter objeto/mapa na raiz.
- Após a validação, todos os resultados serão serializados em arquivos
  temporários. A publicação só começará depois que a serialização completa tiver
  sucesso. Caso a publicação falhe, serão informados os destinos já publicados.

## Consequências

A operação em lote não promete transação total durante a publicação, mas evita
falhas de serialização depois de qualquer destino definitivo ser escrito.
