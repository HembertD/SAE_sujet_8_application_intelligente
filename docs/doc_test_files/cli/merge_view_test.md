# Tests de l'intégration de branches (CLI et bridge)

Fichier de test associé : test/cli/merge_view_test.go

## Description

Tests Go de l'écran `[4] Intégrer une branche` (#137), de l'action `[C] Continuer le rebase` de l'écran des conflits, de la simulation `MockClient` et du décodage `PythonClient` (#135). Les vues sont pilotées par une saisie simulée avec le faux client `fakeViewClient`.

## Tests

1. **`TestIntegrationFlowRunsRecommendedStrategyAfterConfirmation`** : la branche courante n'est pas proposée, l'analyse et la recommandation sont affichées, `Integrate` est appelée avec la branche et la stratégie choisies.
2. **`TestIntegrationFlowRequiresExplicitConfirmation`** : sans `o`, aucune opération Git.
3. **`TestIntegrationFlowWarnsBeforeRebasingPublishedBranch`** : avertissement explicite (`--force-with-lease`) avant de rebaser une branche publiée.
4. **`TestIntegrationFlowFastForwardDetail`** : merge en avance rapide.
5. **`TestIntegrationFlowShowsBlockersWithoutRunning`** : un blocage est affiché, aucune stratégie n'est proposée.
6. **`TestIntegrationFlowNothingToIntegrate`** : branche déjà à jour.
7. **`TestIntegrationFlowConflictsOpenConflictScreen`** : un merge en conflit ouvre directement l'écran des conflits.
8. **`TestIntegrationFlowRedirectsWhenOperationInProgress`** : une opération en cours mène à l'écran des conflits sans lister les branches.
9. **`TestIntegrationFlowErrorsAndReturn`** : erreurs du backend, aucune autre branche, retours sans effet, échec et « rien à intégrer » à l'exécution.
10. **`TestConflictFlowContinuesRebaseAfterConfirmation`** / **`TestConflictFlowContinueRebaseRefusalNextConflictsAndError`** : `[C]` n'est proposé qu'une fois les conflits du rebase résolus, demande confirmation, rafraîchit l'écran si l'étape suivante est en conflit et affiche les erreurs.
11. **`TestMockClientSimulatesBranchIntegration`** / **`TestBridgeClientDelegatesIntegrationToMock`** : scénarios simulés complets (rebase en conflit résolu puis poursuivi, merge en conflit vu par `ListConflicts`) et délégation par `BridgeClient`.
12. **`TestPythonClientIntegrationActionsDecodeAndErrors`** : décodage JSON des 4 actions, refus métier jamais présenté comme un succès, réponse non JSON et échec du processus.
