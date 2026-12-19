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
- `TestAppSprintReport` : validation de `GetSprintReport`, de l'enregistrement `SaveSprintReportMarkdown` (`sprint/sprint-02.md`) et du garde-fou `client == nil`.
- `TestAppConfigAndPingMock` : configuration `.env`, ping Ollama, notifications et export Markdown.
- `TestAppSetTargetRepo` : validation chemin vide et changement dynamique de dépôt.
- `TestAppDockerOperationsMock` : statut, démarrage, redémarrage, logs et arrêt Docker simulés.
- `TestAppConflictsAndProgressMock` : liste des conflits, résolution IA, progression temps réel (`GetGenerationProgress` sur `conflict`, `commit`, `release-notes`), `ApplyConflictResolution`, `TakeSide` (`ours`/`theirs`) et `AbortOperation`.
- `TestAppConflictPreviewRealAndSecurity` : lecture réelle de fichier texte, binaire, troncature > 512 Ko, fichier absent, chemin vide et blocage de traversée de chemin (`../`).
- `TestAppLifecycleProgressDesktopEntryAndNilClient` : cycle de vie `startup`, abonnement/émission `subscribeProgress`, garde-fous `client == nil` sur toutes les méthodes `App`.
- `TestAppErrorBranchesAndProgressCallbacks` : `stubBackendClient` couvrant l'auto-staging et les erreurs de `GenerateCommit`, les callbacks et erreurs de `GetReleaseNotes`, `ResolveConflict`, `TakeSide`, `AbortOperation`, `SaveConfig` hors `--dev`, la saturation du buffer `subscribeProgress`, les erreurs d'écriture `SaveNotifications` et le mode `SavePythonBin` automatique.
- `TestAppMergeRebaseMockAndDispatch` : `ListBranches`, `AnalyzeIntegration`, `Integrate`, `RunMergeQuickFix` et leur routage HTTP via `dispatchAppCall`.
- `TestAppRealPythonEnvironment` : validation réelle contre `.venv` (`GetRepoStatus`, `GetDiff`, `VerifyPythonEnvironment`, `VerifyPythonCandidate`, `ImposeCommitType`).
