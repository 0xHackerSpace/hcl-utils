# ADR 0006: Caminhos de saída e fidelidade HCL

## Status

Aceito.

## Decisão

- `synth` aceitará arquivo para arquivo, arquivo para diretório e diretório para
  diretório; diretório para arquivo será rejeitado.
- Diretórios de saída e subdiretórios necessários serão criados
  automaticamente.
- JSON/YAML usarão chaves reservadas iniciadas por `__` para elementos HCL que
  não possuem representação natural. Essas chaves serão documentadas e
  validadas.
- A síntese priorizará HCL válido e formatação consistente. Não garantirá a
  preservação de comentários, espaços ou layout da entrada.

## Consequências

O formato intermediário precisa identificar explicitamente blocos e expressões
HCL. A escrita de HCL será validada novamente antes de ser entregue como
resultado.
