# `test/cli/pr_view_test.go`

Tests unitaires Go du frontend CLI/TUI de création de Pull Request (issue #136).

## Scénarios couverts

- `TestPRStudioHomeMenuKeepsConfigLast` : vérifie l'ordre du menu d'accueil (`[6]` Créer une PR, `[7]` Review PR, `[8]` Configuration en dernier).
- `TestPRStudioHappyPathDraftEditAndFeedback` : sélection de branche, prévisualisation, édition du titre (`[T]`), régénération avec *feedback* (`[R]`), refus puis confirmation de création en *draft* (`[D]`) et affichage de l'URL.
- `TestPRStudioUnpushedBranchPushAndCancelGeneration` : proposition de `git push` pour une branche non poussée et annulation de génération (`Esc`).
- `TestPRStudioErrorsAndEmptyBranches` : erreurs de chargement et absence de branche cible.
- `TestShowCreatePRFlowClassic` : flux classique (push, édition titre, création confirmée, et refus de création sans confirmation).
- `TestPRStudioBranchNavigationAndModalsCoverage` : navigation dans la liste des branches, annulation, avertissement `gh`, invite de push refusée, modales feedback/titre, scroll viewport/souris et blocage de création si branche non poussée.
- `TestPRStudioErrorPathsCoverage` : erreurs de push, de génération IA et de création de PR dans le studio TUI.
- `TestShowCreatePRFlowClassicEdgeCases` : erreurs de chargement des branches, absence de branche cible, avertissement `gh`, erreur de génération, régénération et échec de création *draft* en mode classique.
