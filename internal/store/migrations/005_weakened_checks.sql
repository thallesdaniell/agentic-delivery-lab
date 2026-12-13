-- ADR 0013: o run falha com weakened_checks quando o patch apaga ou pula teste,
-- cala o ruff ou mexe na configuração do ruff e do pytest.
ALTER TABLE run DROP CONSTRAINT run_failure_code_check;
ALTER TABLE run ADD CONSTRAINT run_failure_code_check CHECK (failure_code IN (
    'card_invalid', 'workspace_error', 'handoff_invalid', 'agent_blocked', 'agent_error',
    'model_api_error', 'budget_exceeded', 'timeout', 'no_changes', 'forbidden_path',
    'weakened_checks', 'publish_error', 'interrupted', 'pr_closed'));
