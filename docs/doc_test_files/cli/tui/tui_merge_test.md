# `test/cli/tui_merge_test.go`

## Rôle
Tests unitaires Go du studio TUI d'intégration de branches (`MergeModel`, issue #137) via un mock du `BackendClient`.

## Cas testés
- `TestTUIMergeFlowComplete` : ouverture depuis l'accueil (`5`), sélection de branche, affichage de l'analyse (`ahead`/`behind`, recommandation), avertissement `Rebase` sur branche publiée, annulation à la confirmation (`n`), puis exécution effective après confirmation (`o`).
- `TestTUIMergeConflictsTransition` : détection de conflits après `Integrate` et transition directe vers le studio Conflits Git (`c`).
