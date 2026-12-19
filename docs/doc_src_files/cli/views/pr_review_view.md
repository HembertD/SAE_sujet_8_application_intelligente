# `src/cli/views/pr_review_view.go`

Flux de review pour le menu classique non-TTY.

Il récupère les cibles, permet de choisir une PR ou deux branches, puis demande directement une commande facultative de vérification isolée (saisie vide = aucune vérification) avant d'afficher le rapport Markdown. Pour le choix manuel, Entrée seule accepte les branches par défaut affichées dans les invites. Le rapport peut être sauvegardé dans le dossier `review_pr/`; sa publication GitHub exige une confirmation affirmative explicite. En cas d'échec de publication, le détail reste affiché jusqu'à ce que l'utilisateur appuie sur Entrée. `PRReviewExportFilePath` produit un chemin nettoyé à partir du numéro de PR et de la branche cible.
