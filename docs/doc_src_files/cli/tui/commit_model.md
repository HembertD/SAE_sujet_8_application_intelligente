# `src/cli/tui/commit_model.go`

Studio interactif `[1] Commit IA` (`CommitModel`) en split-pane.

## Fonctionnalités

- **Étape d'inspection préalable (`cmDiffInspect`)** : à l'ouverture de `[1]` (ou après `git add -A`), l'utilisateur parcourt la liste des fichiers indexés à gauche (`↑/↓`), inspecte immédiatement leur diff unifié coloré à droite (`components.RenderUnifiedDiff`, bascule de focus `Tab` pour défiler), puis déclenche explicitement la génération du commit via `[G]` (ou `Entrée` sur la liste).
- **Panneau gauche** : liste des fichiers indexés (`M/A/D/R`), mini-barres proportionnelles `components.RenderDiffMiniBar` et indicateur de secrets masqués.
- **Panneau droit** : visionneuse de diff unifié colorée (`[D]` pour y revenir après génération) ou proposition Conventional Commit.
- **Inférence temps réel annulable** : `core.StreamSub[models.GenerationProgress]` + `core.RingBuffer[float64]` affichés dans `components.RenderTelemetryPanel` (interruption immédiate via `Esc`).
- **Modales overlay** : feedback `[R]`, type forcé `[T]`, édition multi-champs `[M]`, confirmation `git add -A` et confirmation `git push`.
