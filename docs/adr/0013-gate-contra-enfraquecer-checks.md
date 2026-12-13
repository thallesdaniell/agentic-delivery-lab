# ADR 0013: Gate determinístico contra enfraquecer testes e validações

- **Status:** Aceita
- **Data:** 2026-12-13

## Contexto

A ADR 0011 nasceu de um caso real: numa correção de CI, o agente reverteu um commit feito por uma pessoa. CI verde não é o mesmo que entregar o card.

Até aqui, a regra "não apague teste nem enfraqueça um check" existia só no prompt. O único bloqueio técnico era o `forbidden_path` para `.github/`. Nada impedia o agente de apagar um teste, marcá-lo com `skip` ou `xfail`, calar o ruff com `noqa` ou mudar `[tool.ruff]` e `[tool.pytest.ini_options]` no `pyproject.toml`. Uma instrução não dá a mesma garantia que uma barreira.

O agente precisa poder criar e editar testes, porque a skill trabalha com teste primeiro, e o `pyproject.toml` pode ganhar dependência num card legítimo.

## Opções consideradas

1. Manter só no prompt: sem custo e sem garantia.
2. Ampliar os caminhos proibidos com `pyproject.toml`, `ruff.toml`, `pytest.ini` e afins: simples, mas bloqueia dependência nova e não pega teste apagado nem `skip`.
3. Gate por diff: regras sobre o patch, sem Python, que podem rodar também no publisher.
4. Gate por coleta: o worker compara os testes que o pytest coleta antes e depois do agente.
5. Gate no CI do repo-alvo: vale também para pessoas, mas o lab perde o código de falha e a decisão passa a morar no repo-alvo.

## Decisão

Combinar o diff (3) e a coleta (4), com um código novo, `weakened_checks`:

- **Worker:** antes do agente, `pytest --collect-only` guarda os testes coletados; depois, nenhum deles pode sumir. Num run de correção a base é o branch do PR, com os testes que o próprio agente já escreveu. O diff também é conferido: arquivo de teste apagado, função `test_*` a menos, linha nova com `skip`, `skipif`, `xfail`, `pytest.skip(`, `importorskip`, `collect_ignore`, `__test__ = False` ou `noqa`, arquivo de configuração do ruff e do pytest alterado, e seção `[tool.ruff*]` ou `[tool.pytest*]` do `pyproject.toml` alterada.
- **Publisher:** repete a parte do diff antes de usar a credencial, como já faz com `forbidden_path`. Ele não tem Python, então não coleta.
- Coleta quebrada não conta como enfraquecimento: o CI fica vermelho e mostra o erro.
- O código fica separado de `forbidden_path` para dar para contar os dois casos (ADR 0008).
- Sem exceção nesta versão: um card que legitimamente remove teste falha com `weakened_checks`, e uma pessoa decide pelo board (ADR 0011). Se isso virar rotina, uma ADR nova cria a exceção.
- A regra continua no prompt, para o agente nem tentar.

## Consequências

- No primeiro run, o card vai para Falhou com o código; num run de correção, ele fica em Em revisão com o código na etiqueta.
- Mudança na configuração do ruff e do pytest passa a ser feita por uma pessoa.
- O gate não pega assert enfraquecido nem teste trocado por um trivial: isso continua com a revisão humana.
- Renomear um teste conta como teste que sumiu. É o lado conservador do erro.
- Cada run fica alguns segundos mais longo por causa das duas coletas.
