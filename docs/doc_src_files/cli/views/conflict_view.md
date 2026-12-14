# Vue Résolution des Conflits

Fichier source associé : src/cli/views/conflict_view.go

## Description

Ce module gère l'écran `[3]` du menu principal : la résolution assistée des conflits d'un merge, rebase, cherry-pick ou revert. Il s'appuie sur les actions du backend décrites dans `core.md` (`list-conflicts`, `resolve-conflict`, `apply-conflict`, `take-side`, `abort-operation`, `apply-commit`).

**Règle de l'écran : rien n'est écrit dans le dépôt sans confirmation explicite.** Chaque action qui modifie le dépôt (appliquer une résolution, garder une version, terminer ou annuler l'opération) demande `[o/N]`. Seul `o` ou `oui` vaut accord. `Entrée`, toute autre saisie ou la fin de l'entrée valent refus.

## Parcours

Chaque étape présente ses actions avec `ui.SelectMenuItem` (voir `ui/menu_selector.md`) : un cadre dans le style du sélecteur de commits des release notes (`SelectCommit`), navigable aux flèches ou par la touche de l'action, avec une ligne d'aide sur l'action sélectionnée. Hors terminal, le même menu s'affiche en texte et se pilote par une touche suivie d'Entrée.

1. **Liste des fichiers en conflit** (`ShowConflictFlow`) : une carte « Conflits Git » avec l'opération en cours et, pour chaque fichier, son type de conflit (modifié des deux côtés, supprimé d'un côté…) et la résolution possible.
   - `[1-N]` ouvrir un fichier ;
   - `[F]` terminer l'opération, proposé seulement quand il ne reste aucun conflit (merge, cherry-pick, revert) ;
   - `[C]` continuer le rebase (`git rebase --continue`), proposé seulement pendant un rebase sans conflit restant, après confirmation. Si le commit suivant est à son tour en conflit, l'écran affiche les nouveaux fichiers ; sinon le rebase est terminé ;
   - `[X]` annuler l'opération (`git <op> --abort`), après confirmation ;
   - `[R]` retour au menu principal.
   Sans opération en cours, l'écran l'indique et revient au menu.
2. **Fichier en conflit** (`showConflictFile`) :
   - `[I]` demander une proposition à l'IA (fichiers texte uniquement). Pendant la génération, `ui.NewLiveProgress` affiche la phase en cours (section analysée, tokens, durée) à partir des événements de progression du backend (`ResolveConflictWithProgress`, mode `--stream`). La carte « Métriques IA » (`ui.PrintGenerationMetricsCard`) suit, comme pour les commits et les release notes. En cas d'échec, les tokens consommés sont rappelés dans la carte d'erreur ;
   - `[O]` garder ma version, `[T]` garder la version entrante. Si la version choisie est une suppression, le libellé l'indique (« supprimer le fichier ») ;
   - `[R]` retour à la liste, sans rien modifier.
   Un fichier binaire ou une suppression ne peut être résolu qu'avec `[O]` / `[T]`.
3. **Relecture de la proposition** (`reviewProposal`) : pour chaque section, l'écran affiche ma version, la version entrante, la proposition de l'IA et son explication (25 lignes au plus par bloc).
   - `[V]` appliquer la proposition ;
   - `[E]` modifier le fichier complet dans un éditeur, puis `[V]` pour appliquer la version modifiée ;
   - `[O]` / `[T]` garder une version entière à la place ;
   - `[R]` refuser : le fichier reste en conflit.
4. **Fin de l'opération** (`finishOperation`) : `[F]` propose le message préparé par Git (ex : `Merge branch 'feature'`), modifiable, puis crée le commit via `ApplyCommit`. Le backend en fait un vrai commit de merge à 2 parents.

## Points clés

- **Acceptation, modification ou refus** : la granularité retenue est le fichier. La proposition de l'IA s'accepte (`[V]`), se modifie (`[E]`) ou se refuse (`[R]`, ou `[O]` / `[T]`). Pour ne garder qu'une partie des sections, on passe par `[E]`. Choisir section par section aurait obligé l'interface Go à reconstruire le fichier à partir des marqueurs, ce qui dupliquerait la logique du backend (`build_resolved_file_content`) et contredirait la règle « zéro logique métier en Go ».
- **Éditeur** (`EditorCommand`) : même ordre de priorité que Git, `GIT_EDITOR`, puis `VISUAL`, puis `EDITOR`. À défaut, `notepad` sous Windows, et `nano` (ou `vi`) ailleurs. La commande peut contenir des guillemets et des options (`EDITOR="code --wait"`, découpée par `SplitCommandLine`). Le fichier temporaire garde l'extension d'origine pour la coloration syntaxique. Un éditeur graphique lancé sans option d'attente rend la main tout de suite : si le contenu est inchangé au retour, l'écran laisse le temps d'enregistrer avant de relire le fichier.
- **Marqueurs restants** : un contenu qui contient encore une ligne `<<<<<<<` ou `>>>>>>>` est refusé avant tout appel. C'est la même règle que le backend (`_CONFLICT_MARKER_LINE`) : une ligne `=======` seule est acceptée, car elle est légitime ailleurs (titre Markdown souligné, par exemple).
- **Rebase** : Git y inverse `ours` et `theirs`. `[O]` / `[T]` sont donc masqués (le backend les refuse aussi), et `[F]` aussi, car un rebase se termine avec `git rebase --continue`. La proposition de l'IA reste disponible pour les fichiers texte.
- **Refus du backend** : toutes les actions d'écriture (`ApplyConflict`, `TakeSide`, `AbortOperation`, `ApplyCommit`) passent par `actionFailure`, qui traite comme une erreur une erreur Go, un résultat `nil` ou un résultat `Success=false` (même sans erreur Go), comme `commit_view.go`. L'erreur s'affiche dans une carte et l'écran reste ouvert. Rien n'est annoncé comme réussi à tort.
- **Tests** : `OpenEditor` est une variable, ce qui permet aux tests de remplacer l'éditeur externe par une fonction.

## Rôle dans l'architecture

Vue de la résolution assistée des conflits (issue #84, cartes Trello #69/#70). Comme les autres vues, elle ne lance aucune commande Git : tout passe par `BackendClient`.

## Commentaires de fonction (dupliqués du code source)

- `ShowConflictFlow()` : Orchestre l'écran de résolution des conflits (liste, résolution fichier par fichier, fin ou annulation de l'opération).
- `printConflictList()` : Affiche l'opération en cours et ses fichiers en conflit.
- `conflictSummary()` : Décrit en une ligne le type de conflit et la résolution possible.
- `showConflictFile()` : Affiche les choix de résolution d'un fichier. Revient à la liste dès que le fichier est résolu ou sur [R].
- `takeSideItems()` : Renvoie les entrées « garder ma version » / « garder la version entrante ».
- `requestProposal()` : Interroge l'IA en affichant la progression en temps réel (tokens, durée), comme pour un commit. Renvoie nil après avoir affiché l'erreur.
- `reviewProposal()` : Affiche la proposition et laisse l'appliquer, la modifier ou la refuser.
- `printProposal()` / `printCodeBlock()` : Affichent chaque section (ma version, version entrante, proposition, explication).
- `takeSide()` : Garde une version entière après confirmation.
- `finishOperation()` : Crée le commit qui termine le merge, cherry-pick ou revert.
- `continueRebase()` : Poursuit le rebase après confirmation. Renvoie true s'il est terminé ; false s'il est refusé ou si l'étape suivante est à son tour en conflit.
- `abortOperation()` : Annule l'opération en cours après confirmation.
- `actionFailure()` : Ramène tout échec d'une action (erreur Go, résultat absent, `Success == false` sans erreur Go) à une erreur : une action d'écriture n'est jamais annoncée comme réussie sur la seule absence d'erreur Go.
- `confirm()` : Pose une question fermée dont la réponse par défaut est non.
- `editContent()` : Ouvre le contenu dans l'éditeur de l'utilisateur et renvoie le texte enregistré.
- `EditorCommand()` : Renvoie la commande de l'éditeur selon l'ordre de priorité de Git.
- `SplitCommandLine()` : Découpe une commande en arguments en respectant les guillemets.
- `hasConflictMarkers()` : Détecte un marqueur de conflit Git restant.
- `actionError()` : Extrait le message d'erreur d'un `ActionResult` en échec (partagé avec `commit_view.go`).
