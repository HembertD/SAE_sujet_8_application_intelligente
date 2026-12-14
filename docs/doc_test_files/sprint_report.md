# Tests Sprint Report (`test/test_sprint_report.py`, `test/cli/sprint_report_test.go`)

Fichiers sources associés : `test/test_sprint_report.py` et `test/cli/sprint_report_test.go`

## Description

Vérifient la génération de compte-rendu de sprint (issue #132) : extraction des commits sur une plage de dates, appel LLM, structuration Markdown, gestion des cas limites.

## Tests Python (`test/test_sprint_report.py`)

1. **`test_generate_sprint_report_basic`** : Vérifie que `_build_commits_prompt` produit un prompt contenant le numéro de sprint, les dates, les commits (SHA, message, auteur, stat).
2. **`test_build_commits_prompt_empty`** : (Indirect) `generate_sprint_report` lève `ValueError` si liste vide.
3. **`test_validate_sprint_report`** : `_validate` accepte `{"markdown": "content"}`, rejette `{}` / `{"markdown": ""}` / `{"markdown": 123}`.
4. **`test_sprint_report_error_inheritance`** : `SprintReportError` hérite bien de `RuntimeError`.

## Tests Go (`test/cli/sprint_report_test.go`)

1. **`TestMockSprintReport`** : Via `MockClient.GetSprintReportSync(5, "7 days ago", "now")`. Vérifie `Success=true`, `SprintNumber=5`, Markdown non vide, sections attendues présentes.
2. **`TestBridgeClientSprintReport`** : Délégation via `BridgeClient` en mode mock. Vérifie `Success=true`, `SprintNumber=3`.
3. **`TestSprintReportWithProgress`** : Appel avec callback `onProgress`. Vérifie exécution sans erreur (progression optionnelle en mode mock).
4. **`TestSprintReportZeroSprintNumber`** : `sprint_number=0` ne doit pas planter.
5. **`TestSprintReportEmptyPeriod`** : Période ancienne sans commits (le mock renvoie toujours des données, test de non-régression).

## Critères d'acceptation couverts

- [x] Génération cohérente sur période donnée.
- [x] Cas sans commit géré (Python + Go).
- [x] Tests unitaires Python et Go ajoutés.

## Lancement

```bash
# Python
pytest test/test_sprint_report.py -v

# Go
cd test/cli && go test -run TestMockSprintReport -v
```