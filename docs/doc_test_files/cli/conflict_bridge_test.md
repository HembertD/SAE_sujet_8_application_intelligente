# Tests du pont des conflits (`conflict_bridge_test.go`)

Fichier source associé : `test/cli/conflict_bridge_test.go`

## Description

Ce fichier teste les actions de conflit du pont Go ↔ Python (`MockClient`, `BridgeClient`, `PythonClient`). Il contient aussi trois tests **de bout en bout** sur un vrai conflit Git, qui passent par le vrai backend Python (IA simulée par `MOCK_AI`) et par la vraie vue `ShowConflictFlow`.

## Tests couverts

1. **`TestMockClientSimulatesMergeConflicts`** : le merge simulé n'apparaît qu'après le premier `ListConflicts`. On parcourt ensuite tout le cycle :
   - refus de proposition IA pour un binaire et pour un fichier hors conflit ;
   - refus d'un contenu avec marqueurs ;
   - commit refusé tant qu'il reste des conflits ;
   - `take-side` avec `deleted` et `kept` ;
   - résolution appliquée ;
   - commit qui termine le merge ;
   - annulation impossible sans opération en cours.
2. **`TestMockClientCustomRebaseAndAbort`** : état imposé par `CustomConflicts` (rebase), refus de `TakeSide` pendant un rebase, annulation, et propagation de `CustomError` par les 5 actions.
3. **`TestBridgeClientDelegatesConflictActionsToMock`** : `BridgeClient` délègue les 5 actions au client actif (mode `--mockInterface`).
4. **`TestPythonClientConflictActionsDecodeAndErrors`** : avec un faux interpréteur (`writeFakePython`), on vérifie :
   - le décodage JSON des 5 actions, avec un contenu de 40 000 caractères pour `ApplyConflict`, au-delà de la limite d'une ligne de commande Windows ;
   - la transformation en erreur d'un refus métier (avec et sans message), d'un JSON invalide et d'un code de sortie non nul.
5. **`TestConflictFlowRealMergeResolvedByAIThenCommitted`** (bout en bout) : vrai dépôt où `git merge feature` laisse `calcul.py` en conflit.
   - Parcours : `[1]` → `[I]` → `[V]` + `o` → `[F]` + `o`.
   - Vérifications : un vrai commit de merge à 2 parents (le premier est l'ancien `HEAD`) ; le message `Merge branch 'feature'` ; `MERGE_HEAD` supprimé ; un fichier sans marqueurs ; un dépôt propre.
6. **`TestConflictFlowRealMergeTakeSideThenAbort`** (bout en bout) : `[T]` garde la version entrante, puis `[X]` annule le merge. `HEAD` est inchangé, `MERGE_HEAD` supprimé, et le fichier revient à la version de la branche courante.
7. **`TestConflictFlowRealCommitFlowBlockedDuringConflict`** (bout en bout) : le flux commit `[1]` s'arrête pendant le conflit. Le fichier n'est pas indexé avec ses marqueurs.

Les tests de bout en bout sont sautés si aucun interpréteur Python n'est trouvé (`PYTHON_BIN` ou `.venv`). En CI, le job Go fournit `PYTHON_BIN`.

## Exécution des tests

```bash
cd test/cli
PYTHON_BIN=/chemin/vers/python go test -v -run 'TestMockClientSimulates|TestMockClientCustom|TestBridgeClientDelegatesConflict|TestPythonClientConflict|TestConflictFlowReal' ./...
```
