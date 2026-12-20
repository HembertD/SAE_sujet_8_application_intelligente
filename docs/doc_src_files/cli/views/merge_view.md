# Vue d'intégration de branches (merge / rebase)

Fichier source associé : src/cli/views/merge_view.go

## Description

Écran `[4] Intégrer une branche` du menu principal (issue #137). Il permet d'intégrer une branche dans la branche courante par `merge` ou `rebase`, avec une stratégie recommandée par le backend (issue #135), puis bascule directement vers l'écran de résolution des conflits ([conflict_view.md](conflict_view.md)) si l'opération s'arrête sur des conflits.

## Déroulé

1. **Opération déjà en cours** : si un merge, rebase, cherry-pick ou revert est en cours, l'écran l'annonce et ouvre directement l'écran des conflits, sans proposer de nouvelle intégration.
2. **Choix de la branche** (`ListBranches`) : branches locales puis distantes (état du dernier `fetch`), sans la branche courante.
3. **Analyse** (`AnalyzeIntegration`, aucune modification) : commits à intégrer, commits propres, branche publiée ou non, stratégie recommandée et sa raison. Les blocages (modifications non commitées, HEAD détaché, branche inexistante, opération en cours) sont affichés et rien n'est lancé.
4. **Choix de la stratégie** : `[M]` Merge et `[B]` Rebase, la stratégie recommandée étant présélectionnée et marquée « (recommandé) ». Le merge est décrit comme une avance rapide quand la branche n'a aucun commit propre.
5. **Avertissement** : rebaser une branche déjà publiée affiche un avertissement explicite (commits réécrits, `git push --force-with-lease` nécessaire, coéquipiers à resynchroniser).
6. **Confirmation** `[o/N]` : seule une réponse `o` / `oui` lance l'opération (`Integrate`).
7. **Résultat** : succès avec le SHA, « rien à intégrer », ou conflits → ouverture directe de l'écran des conflits.

## Points clés

- **Aucune opération Git sans confirmation explicite** : `ListBranches` et `AnalyzeIntegration` ne modifient rien ; `Integrate` n'est appelée qu'après le `[o/N]`.
- **La recommandation vient du backend** : la vue l'affiche mais laisse l'utilisateur choisir l'autre stratégie.
- **Un rebase en conflit se termine dans l'écran des conflits**, avec l'action `[C] Continuer le rebase`.

## Dépendances

- [client.md](../../bridge/client.md) (`ListBranches`, `AnalyzeIntegration`, `Integrate`, `ContinueRebase`)
- [conflict_view.md](conflict_view.md), [menu_selector.md](../ui/menu_selector.md)
