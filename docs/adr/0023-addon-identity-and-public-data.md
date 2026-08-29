# ADR 0023: Identidade e dados públicos dos addons

## Status

Aceito. Substituída parcialmente pela ADR 0031.

## Decisão

- Nomes de addons obedecerão a `[a-z0-9-]+` e mapearão diretamente para
  `.hcl-utils/addons/<nome>.py`.
- `AddonData.context` exporá `project_root`, `contract_name`, `input_format`,
  `output_format` e `addons_mode`.
- `data.document` e os itens de `data.documents` exporão `data`, `source` e
  `relative_path`.

## Consequências

Addons recebem uma API explícita e pequena. O pipeline continua responsável por
serialização, caminhos de saída e publicação.
