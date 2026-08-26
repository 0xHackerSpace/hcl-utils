# ADR 0015: Comportamento dos comandos de contrato

## Status

Aceito.

## Decisão

- `contract create` cria automaticamente `.hcl-utils/contracts/` quando
  necessário.
- Os caminhos em contratos devem ser relativos ao projeto; caminhos absolutos
  serão rejeitados.
- `contract list` exibirá uma tabela para humanos, contendo nome, formatos e
  caminhos. Uma saída JSON poderá ser adicionada depois.
- A execução seguirá `hcl-utils contract run <nome>`, com `--overwrite` como a
  única alteração transitória permitida à receita.

## Consequências

Contratos permanecem portáveis e seguros. A interface de listagem atende o uso
interativo sem antecipar um formato de automação ainda não necessário.
