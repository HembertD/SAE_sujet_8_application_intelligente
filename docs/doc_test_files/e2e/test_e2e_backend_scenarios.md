# Tests E2E Backend (`test_e2e_backend_scenarios.py`)

Fichier source associé : `test/e2e/test_e2e_backend_scenarios.py`

## Description

Exécute `python -m git_commit_release_notes_generator.service.core` en sous-processus avec `MOCK_AI=true` sur les dépôts créés par `repo_factory.py`, en vérifiant à la fois le contrat JSON pur sur `stdout`, l'état Git résultant et les requêtes HTTP tracées via `MOCK_AI_TRACE_FILE`.

La sortie du sous-processus est décodée explicitement en UTF-8 (`encoding="utf-8"`), car `core.py` force cet encodage sur `stdout` alors que la console Windows utilise cp1252 par défaut.

## Ce qui est testé

- **Commits** : texte simple, masquage des secrets (`[REDACTED_SECRET]`), dépôt non indexé puis `stage-all`, gros diffs tronqués (`[DIFF TRUNCATED: TROP VOLUMINEUX]`), `.pdf` (`add`, `modify`, `rename`, `corrupt`), `.docx` (`add`, `modify`, `rename`), images `.png` (vision `add`, `modify`, `delete`), `.zip` binaire opaque et commit mixte complet.
- **Conflits de merge** : `list-conflicts`, `resolve-conflict` (sans écriture disque préalable) et `apply-conflict` sur conflits `merge`, `diff3` et rejet propre des conflits binaires.
- **Release notes** : scénario chaîné complet (commits successifs texte, gros texte, PDF, DOCX et image puis génération entre tags et par SHA), historique massif de 110 commits avec messages longs, plage vide et tags invalides.
- **Pannes et retries (`MOCK_AI_SCENARIO`)** : validation en sous-processus de `unreachable`, `model_missing`, `http_500`, `malformed_once`, `invalid_schema_once`, `malformed_always` et `incomplete_done`.

## Exécution

```bash
pytest -m e2e test/e2e/test_e2e_backend_scenarios.py -v
```
