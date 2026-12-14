# `src/cli/tui/release_notes_model.go`

Studio interactif `[2] Release Notes` (`ReleaseNotesModel`) en split-pane.

## Fonctionnalités

- **Timeline gauche** : exploration des commits avec recherche floue instantanée (`/` via `core.FuzzyMatch`) et sélection visuelle d'intervalle Départ → Arrivée.
- **Panneau droit** : télémétrie streaming annulable (`Esc`) puis lecteur Markdown typographique défilable (`components.RenderMarkdown` dans `viewport`), export `[S]` en `.md` et régénération `[R]`.
