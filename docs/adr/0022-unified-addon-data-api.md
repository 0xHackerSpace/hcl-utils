# ADR 0022: API unificada AddonData

## Status

Aceito. Substituída pela ADR 0031.

## Decisão

Todo addon exporá a assinatura:

```python
def run(data: AddonData) -> AddonData:
    ...
```

`AddonData` sempre terá `context`. Em `addons_mode: each`, terá `document` e
`documents` será `None`; em `addons_mode: batch`, terá `documents` e
`document` será `None`.

## Consequências

Addons usam uma única assinatura e podem inspecionar o modo pela presença do
atributo adequado. O retorno explícito evita que o pipeline dependa de mutação
implícita.
