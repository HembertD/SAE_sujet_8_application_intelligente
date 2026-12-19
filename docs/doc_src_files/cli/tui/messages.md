# `src/cli/tui/messages.go`

Définition des messages asynchrones Bubble Tea et des commandes d'arrière-plan (`loadRepoStatusCmd`, `loadConfigCmd`, `loadDockerStatusCmd`, `loadRecentCommitsCmd`, `probeOllamaCmd`, `animTickCmd`, `clearToastAfterCmd`).

Les événements de progression LLM temps réel utilisent `core.StreamEvent[models.GenerationProgress]` et `core.StreamSub[T]` avec contexte annulable. Les messages `prReviewGeneratedMsg`, `prReviewSavedMsg` et `prReviewPublishedMsg` pilotent le studio `[6] Review PR`, tandis que `reviewTargetsLoadedMsg` reçoit les cibles du backend.
