# Tests de l'écran des conflits (`conflict_view_test.go`)

Fichier source associé : `test/cli/conflict_view_test.go`

## Description

Ce fichier teste l'écran `[3]` (`src/cli/views/conflict_view.go`) avec le faux client `fakeViewClient` (défini dans `ui_views_test.go`) et des saisies simulées. Il vérifie surtout **qu'aucune action qui modifie le dépôt n'est appelée sans confirmation explicite**, et que chaque action reçoit les bons arguments (fichier, contenu, côté gardé, message de commit).

L'éditeur externe est remplacé par une fonction (`views.OpenEditor`), sauf dans `TestConflictFlowLaunchesRealExternalEditor`, qui lance un vrai processus.

## Tests couverts

1. **`TestConflictFlowNothingInProgress`** : sans opération en cours, l'écran l'indique et n'appelle aucune action.
2. **`TestConflictFlowListError`** : une erreur de `ListConflicts` s'affiche dans une carte d'erreur.
3. **`TestConflictFlowShowsFilesAndProposalWithoutWriting`** : la liste décrit chaque type de conflit (texte, binaire, suppression). La proposition affiche ma version, la version entrante, la proposition de l'IA et son explication. `[V]` suivi d'un refus (`Entrée`), puis `[R]`, n'appellent jamais `ApplyConflict`.
4. **`TestConflictFlowAppliesAIProposalAfterConfirmation`** : `[V]` + `o` applique exactement `resolved_full_content` sur le bon fichier.
5. **`TestConflictFlowAppliesEditedProposal`** : `[E]` transmet la proposition à l'éditeur, puis `[V]` applique la version modifiée.
6. **`TestConflictFlowRefusesEditedContentWithMarkers`** : un contenu modifié qui contient encore des marqueurs n'est jamais envoyé.
7. **`TestConflictFlowEditorFailureAndUnchangedContent`** : un éditeur introuvable affiche une carte d'erreur. Un éditeur fermé sans modification laisse la proposition inchangée.
8. **`TestConflictFlowLaunchesRealExternalEditor`** : lance un vrai processus externe désigné par `EDITOR`, entre guillemets (une copie du binaire de test qui se ferme sans rien modifier), et vérifie aussi le message d'erreur quand l'éditeur n'existe pas.
9. **`TestConflictFlowAIErrorAndApplyError`** : un échec de l'IA et un refus d'`ApplyConflict` s'affichent sans quitter l'écran.
10. **`TestConflictFlowTakeSideOnBinaryRequiresConfirmation`** : pour un binaire, `[I]` n'existe pas, `[O]` refusé ne fait rien, et `[T]` accepté envoie `theirs` pour le bon fichier.
11. **`TestConflictFlowTakeSideLabelsDeletionAndError`** : le libellé signale qu'un choix supprime le fichier. Un refus du backend s'affiche.
12. **`TestConflictFlowRebaseHidesTakeSideAndFinish`** : pendant un rebase, `[O]`, `[T]` et `[F]` ne sont pas proposés, l'avertissement sur l'inversion ours/theirs s'affiche, et un fichier non résolvable par l'IA renvoie vers une résolution manuelle.
13. **`TestConflictFlowFinishUsesGitMergeMessage`** : `[F]` + `Entrée` + `o` commite avec le message préparé par Git.
14. **`TestConflictFlowFinishCustomMessageCancelAndFailure`** : un message personnalisé refusé à la confirmation ne crée rien. Un échec du commit s'affiche, et `ApplyCommit` n'est appelé qu'une fois.
15. **`TestConflictFlowFinishRefusedWhileConflictsRemain`** : `[F]` est refusé tant qu'il reste des conflits.
16. **`TestConflictFlowAbortRequiresConfirmation`** : `[X]` + `Entrée` n'annule rien ; `[X]` + `o` annule. Un échec d'annulation s'affiche.
17. **`TestConflictFlowInvalidChoices`** : un numéro de fichier inconnu ou une lettre invalide affichent « Choix non reconnu. » et le menu est redemandé.
18. **`TestCommitFlowRedirectsToConflictScreen`** : pendant un conflit, le flux commit `[1]` s'arrête et renvoie vers `[3]`, sans indexer ni générer.
19. **`TestCommitFlowTreatsBackendRefusalAsError`** : un refus du backend (`Success=false`) sur `StageAll`, `ApplyCommit` ou `Push` s'affiche comme une erreur. Avant, l'écran annonçait « Commit créé avec succès » avec un SHA vide.
20. **`TestMainMenuShowsConflictEntry`** : le menu affiche `[3]` Résoudre les conflits, `[4]` Configuration et `[5]` Quitter, le prompt `(1-5 ou q)` et, pendant un merge, l'avertissement (« option [3] ») et la ligne du bandeau. La saisie `3` renvoie `3`.
21. **`TestEditorCommandPriorityAndQuotes`** : priorité `GIT_EDITOR` > `VISUAL` > `EDITOR`, chemin entre guillemets avec option (`"C:\Program Files\...\code.exe" --wait`), éditeur par défaut, et découpage `SplitCommandLine`.
22. **`TestConflictWriteActionsTreatBackendRefusalAsError`** (revue de la PR #112) : pour `ApplyConflict` (`[V]`), `TakeSide` (`[O]`/`[T]`) et `AbortOperation` (`[X]`), un résultat `Success=false` **sans erreur Go**, avec `Error` ou seulement `Message`, ou un résultat `nil`, s'affiche comme un échec. Aucun « résolu » ou « annulé » n'est annoncé à tort.
23. **`TestConflictProposalShowsLiveProgressAndMetrics`** : `[I]` passe par `ResolveConflictWithProgress`, affiche la progression puis la carte « Métriques IA ».
24. **`TestConflictProposalFailureReportsMetricsBeforeFailure`** : un échec de l'IA rappelle les tokens consommés dans la carte d'erreur.
25. **`TestConflictMenusUseSelectorLayout`** : les trois menus (liste, fichier, proposition) utilisent le cadre du sélecteur (titres « Fichiers et actions », « Résoudre … », « Proposition pour … »).
26. **`TestRenderMenuLinesHighlightsSelectionAndDetail`** : le cadre surligne l'entrée sélectionnée (`❯`) et affiche sa ligne d'aide.
27. **`TestSelectMenuItemTextModeEdgeCases`** : menu texte (touches compactées `1-3`, saisie en minuscules, choix inconnu, fin d'entrée).
28. **`TestApplyMenuKeysKeyboardNavigation`** : flèches, `Début`/`Fin`, `j`/`k`, touche d'action + `Entrée`, `Échap` seul, `q`, `Ctrl+C`, séquences collées (`\x1b[F\x1b[A\r` → `V`), séquence tronquée, et vérification qu'une touche inconnue suivie d'Entrée ne valide pas l'action courante.

## Vérification par mutation

Si l'on fait toujours répondre « oui » à `confirm()`, les tests 3, 10, 14 et 16 échouent. Si l'on retire le garde-fou du flux commit, les tests 18 et `TestConflictFlowRealCommitFlowBlockedDuringConflict` échouent.

## Exécution des tests

```bash
cd test/cli
go test -v -run 'TestConflict|TestCommitFlowRedirects|TestCommitFlowTreats|TestMainMenuShowsConflict|TestEditorCommand|TestRenderMenuLines|TestSelectMenuItem|TestApplyMenuKeys' ./...
```
