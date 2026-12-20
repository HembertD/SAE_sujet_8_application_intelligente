# Orchestrateur d'application GUI (`src/gui/app.go`)

Fichier source associé : `src/gui/app.go`

## Description

Définit la structure centrale `App` exposée au frontend (via bindings Wails v2 ou RPC HTTP) ainsi que `GenerationProgressEvent` pour la remontée de progression LLM en temps réel.

## Responsabilités

- **Cycle de vie & dépôt cible** : `NewApp`, `startup`, `ChooseDirectory`, `SetTargetRepo`, `GetTargetRepo`, `GetAppRoot`, `IsDevMode`, `GetSystemSpecs`.
- **Workflow Git & Commits** : `GetRepoStatus`, `GetDiff`, `StageAll`, `GenerateCommit` (avec auto-staging si aucun fichier n'est indexé et remontée temps réel via `GenerateCommitWithProgress`), `ImposeCommitType`, `ApplyCommit`, `Push`, `CancelGeneration` (interrompt immédiatement la génération LLM en cours ; les méthodes `GenerateCommit`, `GetReleaseNotes`, `GetSprintReport` et `ResolveConflict` n'émettent pas de notification d'erreur système lorsque `errors.Is(err, bridge.ErrGenerationCanceled)`).
- **Release Notes & Historique** : `GetReleaseNotes` (via `GetReleaseNotesWithProgress`), `GetRecentCommits`, `SaveReleaseNotesMarkdown`.
- **Intégration de branches (Merge / Rebase)** : `ListBranches`, `AnalyzeIntegration`, `Integrate` (avec notifications de succès ou de détection de conflits) et `RunMergeQuickFix` (`stash`, `stash_u`, `restore`, `fetch`, `unrelated`).
- **Création de Pull Request** : `ListPRBranches` (branche courante, branches cibles, état `gh`), `GeneratePR` (via `GeneratePRWithProgress`, progression temps réel `kind: "pr"`) et `CreatePR` (validation de `base_branch` et `title`, délégation au backend `gh pr create`, notification de succès).
- **Review de Pull Request** : `ListReviewTargets` (PR ouvertes via `gh`, branches locales/distantes, branche recommandée et avertissements `gh`), `GeneratePRReview` (force systématiquement `opts.UseWorktree = true`, appelle `GeneratePRReviewWithProgress` avec progression temps réel `kind: "pr-review"`) et `PublishPRReview` (valide `prNumber > 0`, `verdict` et `body` non vides, publie sur GitHub via `gh` et notifie le succès).
- **Comptes rendus de sprint** : `GetSprintReport` (normalise `sprintNumber < 1` à `1`, appelle `client.GetSprintReport` avec remontée temps réel via `emitProgress("sprint-report", p)` et notifications), `SaveSprintReportMarkdown` (enregistre dans `sprint/sprint-XX.md` via `client.SaveMarkdownFile`).
- **Résolution de conflits Git** : `ListConflicts`, `GetConflictFilePreview` (lecture sécurisée du fichier brut pour la visionneuse façon VS Code), `ResolveConflict` (via `ResolveConflictWithProgress`), `ApplyConflictResolution` (délègue à `BackendClient.ApplyConflict`), `TakeSide` (`ours` / `theirs`), `AbortOperation`.
- **Configuration, Python & Docker Ollama** : `GetConfig`, `SaveConfig` (silencieux : aucune notification système envoyée lors de la sauvegarde automatique du `.env`), `SaveLLMKeyConfig` (détection automatique du fournisseur depuis la clé API via `bridge.DetectProviderFromAPIKey`, écriture sécurisée dans `.env` via `bridge.WriteLLMKeyConfig` et réinitialisation du client), `SetOllamaProvider` (bascule le fournisseur actif vers Ollama), `SaveNotifications`, `VerifyPythonEnvironment`, `VerifyPythonCandidate`, `SavePythonBin`, `PingOllama`, `DockerOllamaStatus`, `StartDockerOllama`, `StopDockerOllama`, `StopDockerOllamaWithVolumes` (arrêt et suppression complète des volumes façon `docker compose down -v`), `RestartDockerOllama`, `GetDockerLogs`.
- **Progression temps réel** : `emitProgress`, `subscribeProgress`, `GetGenerationProgress` — diffuse simultanément sur les événements Wails (`generation:progress`) et sur les abonnés SSE du mode `--serve`.

## Sécurité & concurrence

- Accès au client et aux chemins protégés par `sync.RWMutex` (`mu`).
- Diffusion de progression isolée sur un mutex dédié (`progressMu`) pour éviter tout interblocage pendant les appels LLM.
