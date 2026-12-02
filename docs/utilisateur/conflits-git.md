# Conflits Git

Gitelligence travaille sur un dépôt Git dont l’état doit être compréhensible avant de générer un message ou des notes de version. Si votre dépôt contient un conflit de fusion non résolu, l’application ne peut pas produire un résultat fiable.

> **À retenir** : la résolution est toujours validée par un humain. Dans l’interface actuelle, Gitelligence ne résout pas automatiquement les conflits : la résolution doit être faite avec Git, avant de relancer l’application.

## Résolution assistée côté backend

Le backend Python sait désormais :

- lister l’opération Git en cours et les fichiers en conflit (`list-conflicts`) ;
- proposer une résolution LLM par section **sans rien écrire sur disque** (`resolve-conflict`) ;
- appliquer le contenu validé et marquer le conflit comme résolu (`apply-conflict`).

Ces actions ne sont pas encore exposées dans le menu du CLI : elles préparent une future interface de résolution assistée. Pour l’utilisateur, le parcours manuel décrit ci-dessous reste la référence.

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

Le message d’un commit de fusion peut être généré avec Gitelligence, mais seulement après que le conflit a été résolu et les fichiers indexés. Si vous préférez garder le message par défaut de Git, utilisez simplement `git commit` sans passer par l’application.

## Cas particuliers

| Situation | Comment procéder |
|---|---|
| Fichier binaire en conflit | Git ne peut pas fusionner automatiquement deux images ou deux exécutables. Choisissez la version à garder avec `git checkout --ours` ou `git checkout --theirs`, puis `git add`. |
| Conflit dans un fichier sensible | Ne commitez jamais de secret. Supprimez la donnée sensible avant de résoudre le conflit. |
| Fusion interrompue | Utilisez `git merge --abort` pour revenir à l’état précédent, puis relancez la fusion si nécessaire. |

## Pour aller plus loin

La documentation technique décrit les structures utilisées par le backend pour représenter l’état d’une fusion et les sections de conflit. Elle est destinée aux développeurs qui font évoluer l’outil, pas aux utilisateurs.
