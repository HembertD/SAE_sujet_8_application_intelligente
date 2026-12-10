# Vue Menu Principal

Fichier source associé : src/cli/views/menu_view.go

## Description

Ce module gère l'affichage de la page d'accueil et la capture du premier niveau d'interaction de l'utilisateur.

## Responsabilités

- effacer l'écran et afficher la bannière contextuelle du projet ;
- présenter les choix d'actions :
  - `[1]` Générer un message de commit (IA Conventional Commits) ;
  - `[2]` Générer les Release Notes (Synthèse entre tags) ;
  - `[3]` Configuration (Modèle, URL Ollama, Timeout) ;
  - `[4]` Quitter ;
  - `[C]` Résoudre les conflits (merge, rebase, cherry-pick, revert), voir `conflict_view.md`. L'option est une lettre et non `[5]` pour ne pas décaler `[4]` Quitter, utilisé par les habitués et les tests E2E ;
- quand un merge, rebase, cherry-pick ou revert est en cours (`RepoStatus.HasOperationInProgress()`), afficher sous le menu un avertissement rouge avec le nombre de fichiers en conflit et l'option `[C]` à utiliser ;
- signaler distinctement si le mode simulation de l'interface (`Mock Interface actif`) et/ou la simulation de l'IA (`Mock IA actif`) sont actifs (les deux s'affichent si les deux options sont activées) ;
- capturer la saisie utilisateur de manière robuste via `ReadChoice`.

## Points clés

- **Simplicité d'utilisation** : navigation rapide par touche directe (`1`, `2`, `3`, `4`, `c` ou `q`, sans distinction de casse) ;
- **Contexte temps réel** : actualisation de la branche et du nombre de fichiers modifiés à chaque retour sur le menu ;
- **Saisie stable** : utilisation de `ReadChoice` avec prompt mono-ligne empêchant tout défilement en cascade lors d'appuis répétés sur Entrée à vide.

## Rôle dans l’architecture

Écran racine du CLI, point de départ de toutes les fonctionnalités applicatives.

## Commentaires de fonction (dupliqués du code source)

- `ShowMainMenu()` : Affiche le menu principal et retourne le choix utilisateur.
