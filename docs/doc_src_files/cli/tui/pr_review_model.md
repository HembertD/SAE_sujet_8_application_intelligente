# `src/cli/tui/pr_review_model.go`

Studio Bubble Tea de review de Pull Request, accessible depuis l'accueil Workbench et la palette (`[6]`).

## Parcours

1. Charge les PR ouvertes et les branches, puis propose une PR ou une comparaison manuelle base/head.
2. Après la sélection d'une PR ou la comparaison manuelle de branches, passe directement à la saisie facultative d'une commande de vérification à exécuter dans une worktree temporaire; une saisie vide n'exécute aucune vérification.
3. Lance la génération avec progression en direct et annulation par `Échap`.
4. Affiche le Markdown défilable; permet son export local. `R` revient à la sélection des PR et branches dans le studio. La publication d'une review sur GitHub demande une confirmation dédiée (Entrée ou `Y`; `N` ou Échap annule) et reste indisponible pour une comparaison de branches sans numéro de PR.

Le modèle utilise `BackendClient`, `core.StreamSub` et les messages dédiés de `messages.go`. Il ne porte aucune logique de review métier.
