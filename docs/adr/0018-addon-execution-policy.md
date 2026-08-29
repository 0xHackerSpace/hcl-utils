# ADR 0018: Política de execução de addons

## Status

Aceito. Substituída pela ADR 0031.

## Decisão

Addons serão código Python executável. Eles serão executados exatamente na
ordem em que aparecem em `contract.addons`.

Se qualquer addon falhar, a síntese falhará antes da publicação de qualquer
arquivo de saída.

## Consequências

Addons são código confiável do projeto e têm os mesmos privilégios do processo
da CLI. A API Python, o arquivo de cada addon e o escopo de processamento ainda
precisam ser especificados.
