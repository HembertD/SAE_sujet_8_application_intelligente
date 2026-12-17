# `src/cli/tui/sprint_report_model.go`

Studio interactif `[5] Sprint` (`SprintReportModel`) en split-pane.

## Fonctionnalités

- **Panneau gauche (paramètres)** : trois sélecteurs numériques (`◂ ... ▸`) navigables avec `↑`/`↓`/`Tab` et ajustables avec `←`/`→` (±1) ou `Shift+←`/`Shift+→` (±7) :
  - **Numéro du sprint** (`Sprint #1` par défaut, de 1 à 999).
  - **Date début** et **Date fin** au format `jj/mm/aaaa` (par défaut J-7 → aujourd'hui), avec cohérence automatique (`Date début ≤ Date fin`).
- **Panneau droit (aperçu, télémétrie & lecteur)** :
  - Aperçu de la période calculée et du fichier cible (`sprint/sprint-XX.md`).
  - Télémétrie streaming annulable (`Esc`) via `components.RenderTelemetryPanel` et support de la génération en arrière-plan.
  - Lecteur Markdown typographique défilable (`components.RenderMarkdown` dans `viewport`, clavier et souris), sauvegarde `[S]` dans `sprint/sprint-XX.md`, régénération `[R]` et retour aux paramètres `[N]`.
