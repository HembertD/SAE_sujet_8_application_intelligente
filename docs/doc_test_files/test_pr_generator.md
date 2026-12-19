# `test/test_pr_generator.py`

Tests unitaires Pytest couvrant :
- les helpers Git de `GitWrapper` (`get_current_branch`, `list_base_branches`, `is_branch_pushed`, `get_commits_between`, `get_diff_summary_between`),
- la génération IA de PR en mode `MOCK_AI` et la gestion du retry/erreur (`PRGenerationError`),
- `pr_service.check_gh_status` et `pr_service.create_pull_request` (succès, draft, branche non poussée, PR déjà existante),
- les actions `list-pr-branches`, `generate-pr` et `create-pr` de `service/core.py`.
