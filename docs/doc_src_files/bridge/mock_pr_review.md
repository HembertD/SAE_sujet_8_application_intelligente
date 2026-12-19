# `src/bridge/mock_pr_review.go`

Implémentation mock des actions de review de PR pour `MockClient`.

Elle fournit des cibles déterministes, une review de démonstration avec progression et un résumé de vérifications optionnel. La publication simulée valide le numéro, le verdict et le contenu avant de renvoyer un résultat. Aucune commande GitHub n'est exécutée en mode mock.
