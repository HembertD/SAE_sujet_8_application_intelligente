# `src/cli/tui/merge_model.go`

## Rôle
Studio TUI Bubble Tea dédié à l'intégration de branches (`merge`, `merge --no-ff`, `rebase`) dans la branche courante (issue #137).

## Composants principaux
- `MergeModel` : modèle Bubble Tea gérant les étapes :
  1. `mergeStepLoadingBranches` / `mergeStepSelectBranch` : récupération et sélection de la branche cible (locales et distantes, hors branche courante).
  2. `mergeStepAnalyzing` / `mergeStepStrategy` : affichage de l'analyse (`ahead` / `behind`, blocages éventuels, recommandation du backend) et sélection de la stratégie (`Merge`, `Merge --no-ff`, `Rebase`), avec bandeau d'avertissement si `Rebase` est choisi sur une branche déjà poussée.
  3. `mergeStepConfirm` : confirmation explicite requise avant toute opération Git.
  4. `mergeStepRunning` / `mergeStepDone` : exécution de `Integrate` et affichage du résultat.
  5. `mergeStepConflicts` : en cas de conflits (ou d'opération déjà en cours), bascule directe vers le studio Conflits Git (`openConflictsFromMergeMsg`) ou annulation (`AbortOperation`).
