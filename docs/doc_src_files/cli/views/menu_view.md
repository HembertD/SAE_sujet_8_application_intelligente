# Vue Menu Principal

Fichier source associé : src/cli/views/menu_view.go

## Description

Ce module gère l'affichage de la page d'accueil et la capture du premier niveau d'interaction de l'utilisateur.

## Responsabilités

- effacer l'écran et afficher la bannière contextuelle du projet ;
- présenter les choix d'actions :
  - `[1]` Générer un message de commit (IA Conventional Commits) ;
  - `[2]` Générer les Release Notes (Synthèse entre tags) ;
  - `[3]` Résoudre les conflits (merge, rebase, cherry-pick, revert), voir `conflict_view.md` ;
  - `[4]` Intégrer une branche (merge ou rebase guidé), voir `merge_view.md` ;
  - `[5]` Créer une Pull Request (génération IA et création via `gh`), voir `pr_view.md` ;
  - `[6]` Review assistée de branche ou Pull Request ;
  - `[7]` Configuration (Modèle, URL Ollama, Timeout) ;
  - `[8]` Quitter ;
- quand un merge, rebase, cherry-pick ou revert est en cours (`RepoStatus.HasOperationInProgress()`), afficher sous le menu un avertissement rouge avec le nombre de fichiers en conflit et l'option `[3]` à utiliser ;
- signaler distinctement si le mode simulation de l'interface (`Mock Interface actif`) et/ou la simulation de l'IA (`Mock IA actif`) sont actifs (les deux s'affichent si les deux options sont activées) ;
- capturer la saisie utilisateur de manière robuste via `ReadChoice`.

## Points clés

- **Simplicité d'utilisation** : navigation rapide par touche directe (`1` à `8`, ou `q`/`Q` pour quitter) ;
- **Contexte temps réel** : actualisation de la branche et du nombre de fichiers modifiés à chaque retour sur le menu ;
- **Saisie stable** : utilisation de `ReadChoice` avec prompt mono-ligne empêchant tout défilement en cascade lors d'appuis répétés sur Entrée à vide.

## Rôle dans l’architecture

Écran racine du CLI, point de départ de toutes les fonctionnalités applicatives.

## Commentaires de fonction (dupliqués du code source)

- `ShowMainMenu()` : Affiche le menu principal et retourne le choix utilisateur.
