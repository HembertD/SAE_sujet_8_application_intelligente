# `src/cli/tui/messages.go`

Définition des messages asynchrones Bubble Tea et des commandes d'arrière-plan (`loadRepoStatusCmd`, `loadConfigCmd`, `loadDockerStatusCmd`, `loadRecentCommitsCmd`, `probeOllamaCmd`, `animTickCmd`, `clearToastAfterCmd`).

Les événements de progression LLM temps réel utilisent désormais `core.StreamEvent[models.GenerationProgress]` et `core.StreamSub[T]` avec contexte annulable. Les messages `sprintReportGeneratedMsg` et `sprintReportSavedMsg` pilotent le studio `[5] Sprint`.
