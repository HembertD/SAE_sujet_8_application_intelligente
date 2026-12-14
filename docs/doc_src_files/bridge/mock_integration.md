# Simulation de l'intégration de branches

Fichier source associé : src/bridge/mock_integration.go

## Description

Implémentation de `ListBranches`, `AnalyzeIntegration`, `Integrate` et `ContinueRebase` par `MockClient`, pour le mode `--mockInterface` (issues #135 et #137). La branche courante simulée est `interface-cli`.

| Branche cible | Écart simulé | Résultat |
|---|---|---|
| `main` | déjà intégrée | « rien à intégrer » |
| `dev` | 4 commits propres, 3 à intégrer | merge ou rebase terminé sans conflit |
| `feature/oauth` | 4 commits propres, 2 à intégrer | conflits : alimente l'écran des conflits simulé (2 fichiers pour un merge, 1 pour un rebase) |
| `origin/main` | aucun commit propre | avance rapide |

## Points clés

- **Même contrat que le mode réel** : pré-vérifications (opération en cours, branche courante, branche inconnue), stratégie inconnue refusée, refus métier renvoyé en erreur.
- **Cohérence avec les conflits simulés** : un merge ou rebase en conflit renseigne l'état utilisé par `ListConflicts`, `GetRepoStatus`, `ApplyConflict` et `AbortOperation` ; `ContinueRebase` n'aboutit qu'une fois tous les fichiers résolus.

## Dépendances

- [mock_client.md](mock_client.md), [types.md](models/types.md)
