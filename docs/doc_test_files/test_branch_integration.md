# Tests de l'intégration de branches (backend)

Fichier de test associé : test/test_branch_integration.py

## Description

Tests Pytest des actions `branches`, `analyze-integration`, `integrate` et `continue-rebase` de `core.py` (issue #135). Chaque scénario crée un vrai dépôt Git temporaire : aucun mock de Git.

## Tests

1. **Branches** : branche courante, branches locales et distantes (sans `origin/HEAD`).
2. **Avance rapide** : recommandée quand la branche n'a aucun commit propre, puis appliquée (HEAD = cible).
3. **Rebase propre** : recommandé pour une branche locale à l'historique linéaire ; historique linéaire après l'opération.
4. **Commit de merge** : merge recommandé pour une branche publiée (upstream), commit à deux parents créé.
5. **Historique avec merges** : merge recommandé quand la cible contient des commits de merge.
6. **Déjà à jour** : « rien à intégrer », aucune opération.
7. **Pré-vérifications bloquantes** : modifications non commitées (HEAD inchangé), fichiers non suivis non bloquants, branche inexistante, branche courante, paramètre manquant, stratégie inconnue, HEAD détaché.
8. **Conflit de merge** : l'opération reste en cours et `list-conflicts` voit le fichier ; une 2e intégration est refusée.
9. **Conflit de rebase puis reprise** : `continue-rebase` est refusé tant que le conflit n'est pas résolu, puis termine le rebase après `apply-conflict` (historique linéaire, contenu résolu conservé, plus aucune opération en cours).
10. **Dispatch** : `core.main()` route `--action integrate --target --strategy` et n'écrit qu'un objet JSON sur stdout.
