# `test/cli/pr_review_test.go`

Tests du frontend CLI de review PR.

## Scénarios couverts

- contrat mock des cibles, génération avec progression, résumé des vérifications, absence de vérifications si la commande est vide et publication simulée;
- validation des verdicts et erreurs du client mock; contrat du client Python vérifié avec un faux exécutable isolé (options CLI, flux de progression, publication par fichier temporaire, refus backend et réponses JSON invalides);
- accès au studio depuis le Workbench TUI avec le raccourci `[6]`, puis passage direct après sélection d'une PR ou de branches à la saisie facultative de vérification isolée;
- confirmation de publication TUI par Entrée en mode mock;
- chemin d'export déterministe dans `review_pr/` et création effective du fichier dans ce dossier;
- refus de publier dans le menu classique lorsque l'utilisateur répond négativement à la confirmation; commande de vérification vide = aucune vérification;
- maintien visible du motif d'échec d'une publication jusqu'à validation par l'utilisateur.
- parcours manuel base/head et valeurs par défaut dans le menu classique, affichage des avertissements GitHub, annulation de la sélection, erreurs de chargement/génération/export et publication confirmée dans le menu classique, chemins d'export de secours, réponses de génération inutilisables et erreurs d'export/publication dans le TUI, annulation d'une génération et confirmation que l'annulation d'une cible n'en lance aucune.
