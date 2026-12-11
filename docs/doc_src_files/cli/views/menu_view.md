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
  - `[4]` Configuration (Modèle, URL Ollama, Timeout) ;
  - `[5]` Quitter ;
- quand un merge, rebase, cherry-pick ou revert est en cours (`RepoStatus.HasOperationInProgress()`), afficher sous le menu un avertissement rouge avec le nombre de fichiers en conflit et l'option `[3]` à utiliser ;
- signaler distinctement si le mode simulation de l'interface (`Mock Interface actif`) et/ou la simulation de l'IA (`Mock IA actif`) sont actifs (les deux s'affichent si les deux options sont activées) ;
- capturer la saisie via le sélecteur partagé `SelectMenuItem` : les flèches naviguent, Entrée valide, et les raccourcis historiques restent acceptés ;
- séparer les informations contextuelles dans une carte `Contexte`, affichée seulement en présence d'une opération Git ou d'un mode mock, tandis que `mainMenuItems()` décrit les actions et leurs groupes.

## Points clés

- **Simplicité d'utilisation** : navigation rapide par touche directe (`1` à `5`, ou `q`/`Q` pour quitter) ;
- **Contexte temps réel** : actualisation de la branche et du nombre de fichiers modifiés à chaque retour sur le menu ;
- **Saisie stable** : une touche inconnue suivie d'Entrée ne déclenche pas l'action sélectionnée ; le prompt `Choisissez une option (1-5 ou q)` est conservé en mode texte comme interactif.

## Rôle dans l’architecture

Écran racine du CLI, point de départ de toutes les fonctionnalités applicatives.

## Commentaires de fonction (dupliqués du code source)

- `ShowMainMenu()` : Affiche le tableau de bord et le sélecteur d'actions principal.
- `mainMenuItems()` : Décrit les actions du menu principal, leurs groupes, leurs descriptions et leurs couleurs pour `SelectMenuItem`.
