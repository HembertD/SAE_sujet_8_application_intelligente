# `test/test_pr_generator.py`

Tests unitaires Pytest couvrant à 100 % `pr_generator.py` et `pr_service.py` :
- les helpers Git de `GitWrapper` (`get_current_branch`, `list_base_branches`, `is_branch_pushed`, `get_commits_between`, `get_diff_summary_between` avec troncature et erreurs),
- la génération IA de PR en mode `MOCK_AI`, le retry sur `MalformedResponseError` ou champ vide et la levée de `PRGenerationError`,
- `pr_service.check_gh_status` (authentifié, non authentifié, absent, timeout, `OSError`) et `pr_service.create_pull_request` (succès, draft, reviewers/labels, branche non poussée, validations, PR déjà existante, timeouts/erreurs),
- les actions `list-pr-branches`, `generate-pr` et `create-pr` (avec `--body-file`) de `service/core.py`.
