# `src/cli/tui/conflict_model.go`

Studio interactif `[3] Conflits Git` (`ConflictModel`) en split-pane.

## Fonctionnalités

- **Panneau gauche** : badge d'opération (`MERGE`, `REBASE`, `CHERRY-PICK`), liste paginée des fichiers en conflit sur une ligne (fenêtre glissante identique à `Commit Studio`) et actions globales `[F]` Finaliser / `[X]` Annuler l'opération.
- **Aperçu VS Code en direct (`previewVP`)** : dès la navigation dans la liste ou l'ouverture des actions d'un fichier, le panneau droit affiche le contenu réel du fichier avec coloration VS Code (`Current Change` / `Incoming Change` via `components.RenderConflictFile`), bascule de focus `Tab` (Fichiers ↔ Aperçu) et défilement clavier/souris.
- **Résolution & Éditeur** : télémétrie streaming annulable (`Esc`) pendant l'appel IA (`[I]`), inspecteur `components.RenderConflictProposal`, édition externe native (`[E]` via `tea.ExecProcess`), conservation d'un côté (`[O]` / `[T]`) et confirmations de sécurité en overlay.
