# Tests Sprint Report (`test/test_sprint_report.py`, `test/cli/sprint_report_test.go`)

Fichiers sources associés : `test/test_sprint_report.py` et `test/cli/sprint_report_test.go`

## Description

Vérifient la génération de compte-rendu de sprint (issue #132) : extraction des commits sur une plage de dates, appel LLM, structuration Markdown, gestion des cas limites.

## Tests Python

1. **`test_generate_sprint_report_basic`** : Vérifie que `_build_commits_prompt` produit un prompt contenant le numéro de sprint, les dates, les commits (SHA, message, auteur, stat).
2. **`test_build_commits_prompt_empty`** : (Indirect) `generate_sprint_report` lève `ValueError` si liste vide.
3. **`test_validate_sprint_report`** : `_validate` accepte `{"markdown": "content"}`, rejette `{}` / `{"markdown": ""}` / `{"markdown": 123}`.
4. **`test_sprint_report_error_inheritance`** : `SprintReportError` hérite bien de `RuntimeError`.
5. **`test_generate_sprint_report_success`** : Cas nominal avec mock LLM (`mock_call_chat_json`). Vérifie que le markdown généré contient le bon numéro de sprint et le contenu mocké.
6. **`test_generate_sprint_report_retry_on_malformed_json`** : Retry unique sur JSON malformé (`MalformedResponseError`). Vérifie `call_count == 2` et contenu du retry.
7. **`test_generate_sprint_report_retry_on_empty_markdown`** : Retry unique sur markdown vide. Vérifie `call_count == 2` et contenu du retry.
8. **`test_generate_sprint_report_raises_after_two_failures`** : `SprintReportError` levée après 2 échecs consécutifs (`MalformedResponseError`).
9. **`test_generate_sprint_report_empty_commits_raises`** : `ValueError` levée sur liste vide.

## Tests Go

1. **`TestMockSprintReport`** : Via `MockClient.GetSprintReportSync(5, "7 days ago", "now")`. Vérifie `Success=true`, `SprintNumber=5`, Markdown non vide, sections attendues présentes.
2. **`TestBridgeClientSprintReport`** : Délégation via `BridgeClient` en mode mock. Vérifie `Success=true`, `SprintNumber=3`.
3. **`TestSprintReportWithProgress`** : Appel avec callback `onProgress`. Vérifie exécution sans erreur (progression optionnelle en mode mock).
4. **`TestSprintReportZeroSprintNumber`** : `sprint_number=0` ne doit pas planter.
5. **`TestSprintReportEmptyPeriod`** : Période ancienne sans commits (mock return).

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