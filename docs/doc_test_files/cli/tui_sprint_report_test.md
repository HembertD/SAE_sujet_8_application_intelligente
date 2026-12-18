# `test/cli/tui_sprint_report_test.go`

Tests unitaires du studio TUI `[5] Sprint` (`SprintReportModel`) et de son intégration dans `AppModel` :

- **`TestBubbleTeaSprintReportFullFlowAndSave`** : navigation, ajustement des steppers (numéro, date début, date fin), génération, rendu Markdown, défilement souris, actions `[S]`/`[R]`/`[N]` et sauvegarde dans `sprint/sprint-01.md`.
- **`TestBubbleTeaSprintReportErrorsAndCompactMode`** : rendu en terminal compact (`< 100` colonnes), écran d'erreur de génération et d'erreur de sauvegarde.
- **`TestBubbleTeaSprintReportStreamingCancelAndBackground`** : panneau de télémétrie en cours de génération, navigation en arrière-plan et annulation via `Esc`.
- **`TestBubbleTeaAppPaletteCommandsAndMouseNavigation`** : clics souris (cartes d'accueil, barre d'onglets, palette) et commandes `Ctrl+K`.
