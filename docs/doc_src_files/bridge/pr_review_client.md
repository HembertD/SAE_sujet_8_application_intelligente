# `src/bridge/pr_review_client.go`

Client Go du backend de review PR introduit par la PR #147.

## Contrat

- `ListReviewTargets()` appelle `list-review-targets` et décode les PR ouvertes, branches, branche courante et base recommandée.
- `GeneratePRReviewWithProgress()` appelle `review-pr` avec `--base`, `--head`, `--pr-number`, `--run-checks`, `--check-cmd` et `--use-worktree` selon les options. Les événements NDJSON sont transmis au callback de progression.
- `GeneratePRReview()` fournit la variante sans callback.
- `PublishPRReview()` écrit le Markdown dans un fichier temporaire, puis appelle `publish-pr-review` avec `--pr-number`, `--verdict` et `--body-file`. L'action n'est lancée que par un appel explicite de l'interface après confirmation.

Les refus métier (`success=false`) et les réponses JSON invalides sont remontés comme erreurs.
