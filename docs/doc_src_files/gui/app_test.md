# Tests unitaires Go de la GUI (`src/gui/app_test.go`)

Fichier source associé : `src/gui/app_test.go`

## Description

Suite de tests unitaires et d'intégration Go validant l'orchestrateur `App` en mode mock et contre l'environnement Python réel (`.venv`).

## Cas couverts

- `TestNewAppAndGetters` : initialisation, accesseurs et `GetSystemSpecs`.
- `TestAppGetRepoStatusMock`, `TestAppGetDiffMock`, `TestAppStageAllMock`.
- `TestAppGenerateCommitMock` : génération initiale et avec feedback.
- `TestAppApplyCommitAndPushMock` : application de commit et push simulés.
- `TestAppReleaseNotesAndRecentCommitsMock` : génération Markdown et historique.
- `TestAppConfigAndPingMock` : configuration `.env`, ping Ollama, notifications et export Markdown.
- `TestAppSetTargetRepo` : validation chemin vide et changement dynamique de dépôt.
- `TestAppDockerOperationsMock` : statut, démarrage, redémarrage, logs et arrêt Docker simulés.
- `TestAppConflictsAndProgressMock` : liste des conflits, résolution IA, progression temps réel (`GetGenerationProgress` sur `conflict`, `commit`, `release-notes`), `ApplyConflictResolution`, `TakeSide` (`ours`/`theirs`) et `AbortOperation`.
- `TestAppRealPythonEnvironment` : validation réelle contre `.venv` (`GetRepoStatus`, `GetDiff`, `VerifyPythonEnvironment`, `VerifyPythonCandidate`, `ImposeCommitType`).
