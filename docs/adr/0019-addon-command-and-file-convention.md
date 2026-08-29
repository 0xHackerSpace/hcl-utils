# ADR 0019: Comandos e arquivos de addons

## Status

Aceito. Substituída pela ADR 0031.

## Decisão

A CLI exporá:

```text
hcl-utils addons create <nome>
hcl-utils addons list
```

Cada addon será o arquivo `.hcl-utils/addons/<nome>.py` e deverá expor uma
função `run`.

## Consequências

O nome de addon pode ser mapeado diretamente para um arquivo. `addons create`
pode gerar um esqueleto de implementação com a assinatura definida depois.
