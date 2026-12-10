# Conflits Git

Quand un merge, un rebase, un cherry-pick ou un revert s’arrête sur un conflit, Gitelligence vous aide à le résoudre depuis l’option `[3]` du menu principal.

> **À retenir** : la résolution est toujours validée par un humain. Gitelligence ne modifie jamais un fichier sans que vous l’ayez confirmé avec `o`. Une simple pression sur `Entrée` vaut toujours « non ».

## Repérer un conflit dans Gitelligence

Pendant une opération en cours, le bandeau affiche une ligne rouge, par exemple :

```text
⚔️  Opération en cours : merge  |  Conflits : 2
```

et le menu principal rappelle l’option à utiliser. L’option `[1]` (générer un commit) est bloquée tant qu’il reste des conflits : elle aurait sinon proposé d’indexer les fichiers avec leurs marqueurs `<<<<<<<`.

## Résoudre avec l’option `[3]`

Tapez `3` dans le menu principal. L’écran liste les fichiers en conflit, avec pour chacun le type de conflit (modifié des deux côtés, supprimé d’un côté, binaire…).

### Naviguer dans les menus

Chaque étape (liste des fichiers, choix de résolution, relecture de la proposition) affiche ses actions dans un cadre, comme le sélecteur de commits des release notes :

- `↑` / `↓` déplacent le curseur `❯`, `Début` / `Fin` vont à la première ou à la dernière action ;
- taper la touche d’une action (`1`, `I`, `V`…) place le curseur dessus ;
- `Entrée` valide l’action sélectionnée ;
- `Échap` ou `q` reviennent en arrière.

La ligne du bas du cadre explique l’action sélectionnée avant que vous la validiez. Si le terminal ne permet pas la navigation aux flèches (sortie redirigée, certaines consoles Windows), le même menu s’affiche en texte : tapez la touche puis `Entrée`.

### Étapes

1. **Ouvrez un fichier** en sélectionnant son numéro.
2. **Choisissez comment le résoudre** :

   | Touche | Action |
   |---|---|
   | `I` | Demander une proposition à l’IA (fichiers texte uniquement). Rien n’est écrit à ce stade. |
   | `O` | Garder ma version (celle de votre branche) en entier. |
   | `T` | Garder la version entrante (celle de l’autre branche) en entier. |
   | `R` | Revenir à la liste sans rien modifier. |

   Pendant la demande à l’IA, une barre de progression indique l’étape en cours (section analysée, génération). À la fin, une carte **Métriques IA** affiche la durée et les tokens consommés, comme pour les commits et les release notes. Elle s’affiche aussi quand la proposition échoue.

3. **Relisez la proposition de l’IA.** Pour chaque zone en conflit, l’écran affiche votre version, la version entrante, la proposition et son explication. Vous pouvez alors :

   | Touche | Action |
   |---|---|
   | `V` | Appliquer la proposition (après confirmation). |
   | `E` | Modifier le fichier complet dans votre éditeur, puis l’appliquer avec `V`. |
   | `O` / `T` | Garder plutôt une des deux versions en entier. |
   | `R` | Refuser : le fichier reste en conflit. |

4. **Terminez l’opération** une fois tous les fichiers résolus : `F` crée le commit qui termine le merge, avec le message préparé par Git (par exemple `Merge branch 'feature'`), que vous pouvez modifier.

À tout moment, `X` annule l’opération (`git merge --abort`, par exemple) et ramène le dépôt à son état d’avant, après confirmation. Les résolutions déjà faites sont alors perdues.

### Choisir l’éditeur utilisé par `E`

Gitelligence utilise le même éditeur que Git : la variable `GIT_EDITOR`, sinon `VISUAL`, sinon `EDITOR`. À défaut, il ouvre le Bloc-notes sous Windows et `nano` sous Linux et macOS. Pour Visual Studio Code, l’option `--wait` est nécessaire pour que Gitelligence attende la fermeture du fichier :

```bash
export EDITOR="code --wait"        # Linux / macOS
```

```powershell
$env:EDITOR = "code --wait"        # Windows PowerShell
```

### Cas particuliers

| Situation | Ce que propose Gitelligence |
|---|---|
| Fichier binaire (image, archive…) | Pas de proposition IA : gardez une des deux versions avec `O` ou `T`. |
| Fichier supprimé d’un côté et modifié de l’autre | `O` ou `T`. Le libellé indique quel choix supprime le fichier. |
| Conflit trop volumineux pour l’IA | Gardez une version, ou résolvez à la main (voir plus bas). |
| Rebase en cours | Git y inverse « ma version » et « la version entrante » : seule la proposition de l’IA est disponible, et le rebase se termine dans un terminal avec `git rebase --continue`. |
| Serveur Ollama injoignable | La proposition IA échoue avec un message clair : `O` et `T` restent disponibles. |

## Résoudre sans Gitelligence

Vous pouvez aussi résoudre un conflit directement avec Git, comme décrit ci-dessous.

## Comment détecter un conflit

```bash
git status
```

Git affiche alors des lignes du type :

```text
Unmerged paths:
  both modified:   src/app.py
```

Pour lister uniquement les fichiers en conflit :

```bash
git diff --name-only --diff-filter=U
```

## Résoudre le conflit manuellement

1. Ouvrez chaque fichier concerné.
2. Recherchez les marqueurs de conflit :

```text
<<<<<<< HEAD
Version présente sur votre branche
=======
Version venant de l’autre branche
>>>>>>> origin/dev
```

3. Choisissez le contenu à conserver ou combinez les deux versions.
4. Supprimez tous les marqueurs `<<<<<<<`, `=======` et `>>>>>>>`.
5. Indiquez à Git que le fichier est résolu :

```bash
git add src/app.py
```

6. Terminez l’opération de fusion :

```bash
git commit
```

Une fois le commit de fusion créé, `git status` ne doit plus afficher de fichier `Unmerged`.

## Relancer Gitelligence

Après résolution :

```bash
./git-generator --repo /chemin/vers/mon-projet
```

L’application peut alors analyser un diff indexé propre et proposer un message de commit cohérent.

## Conflits et commits de fusion

Le plus simple est de terminer le merge avec `F` dans l’écran `[3]`, qui reprend le message préparé par Git. Vous pouvez aussi utiliser `git commit` sans passer par l’application.

## Cas particuliers (résolution manuelle)

| Situation | Comment procéder |
|---|---|
| Fichier binaire en conflit | Git ne peut pas fusionner automatiquement deux images ou deux exécutables. Choisissez la version à garder avec `git checkout --ours` ou `git checkout --theirs`, puis `git add`. |
| Conflit dans un fichier sensible | Ne commitez jamais de secret. Supprimez la donnée sensible avant de résoudre le conflit. |
| Fusion interrompue | Utilisez `git merge --abort` pour revenir à l’état précédent, puis relancez la fusion si nécessaire. |

## Pour aller plus loin

La documentation technique décrit les structures utilisées par le backend pour représenter l’état d’une fusion et les sections de conflit. Elle est destinée aux développeurs qui font évoluer l’outil, pas aux utilisateurs.
