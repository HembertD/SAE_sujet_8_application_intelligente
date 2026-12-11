# Utilitaires E2E (`helpers.py`)

Fichier source associé : `test/e2e/helpers.py`

## Description

Fournit les fonctions utilitaires partagées entre les suites de tests de bout en bout (`test_e2e_backend_scenarios.py` et `test_e2e_cli_pty.py`).

## Fonctions exposées

| Symbole | Rôle |
|---|---|
| `build_mock_env(...)` | Construit un environnement isolé activant `MOCK_AI=true`, `MOCK_AI_SCENARIO`, `MOCK_AI_CONTEXTUAL_RESPONSES` et optionnellement `MOCK_AI_TRACE_FILE`, avec `PYTHONPATH` pointant vers `src/`. |
| `read_trace_lines(trace_file)` | Lit et décode les entrées JSONL générées par `mock_llm.py` dans `MOCK_AI_TRACE_FILE`. |
