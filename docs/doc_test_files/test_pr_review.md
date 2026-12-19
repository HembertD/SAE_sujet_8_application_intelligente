# `test/test_pr_review.py`

## Rôle
Suite de tests unitaires Pytest couvrant la review assistée de branche / Pull Request (#121) :
- Validation JSON, retry unique sur réponse malformée et gestion des verdicts invalides dans `pr_reviewer.py`.
- Construction du prompt, validation des champs, sections Markdown vides et actions du service avec le transport IA simulé.
- Dégradation gracieuse lorsque `gh` est absent et parsing JSON de `gh pr list`.
- Création et nettoyage garanti de `isolated_worktree()` sans altérer la branche courante.
- Exécution bout-en-bout de `action_review_pr` avec `MOCK_AI=true` et vérifications locales.
- Absence d'exécution de vérifications lorsqu'aucune commande n'est fournie.
- Publication via `gh pr review` mockée et rejet des verdicts invalides.
