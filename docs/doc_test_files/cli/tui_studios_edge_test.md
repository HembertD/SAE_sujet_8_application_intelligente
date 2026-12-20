# `test/cli/tui_coverage_boost_test.go`

Tests unitaires Go des cas limites TUI : `CommitModel` (0 fichier staged, push, conflits bloquants, édition manuelle complète, feedback, type forcé), `ConflictModel` (conservation d'un côté, annulation d'opération, état propre), `ConfigModel` (ping injoignable, erreurs de validation URL/timeout, changement de dépôt `Ctrl+O`) et `ReleaseNotesModel` (mode compact, régénération).
