# Tests de l'emplacement des release notes

Fichier source associé : test/cli/release_notes_test.go

## Description

Ce fichier vérifie où et sous quel nom le CLI enregistre les release notes générées : dans le dossier `release-notes/` du dépôt analysé, avec un fichier par intervalle, au lieu de l'ancien `RELEASE_NOTES.md` unique à la racine, écrasé à chaque sauvegarde.

## Tests couverts

1. **`TestReleaseNotesFilePathUsesTagsThenSha`** : vérifie le nom construit par `views.ReleaseNotesFilePath` :
   - le tag de chaque borne quand il existe (`v1.0.0_v1.1.0.md`) ;
   - le SHA à défaut de tag (`v1.0.0_e4f5a6b.md`) ;
   - le remplacement par `-` des caractères interdits dans un nom de fichier (`release/2.0` → `release-2.0`, `v2:rc` → `v2-rc`) ;
   - le repli sur `inconnu` pour une borne dont le nom ne contient rien d'utilisable (`..`), ce qui empêche aussi de remonter d'un dossier.
2. **`TestSaveMarkdownFileCreatesReleaseNotesDir`** : vérifie que `SaveMarkdownFile` crée le dossier `release-notes/` s'il n'existe pas, y écrit le contenu exact, et n'écrit plus de `RELEASE_NOTES.md` à la racine.
3. **`TestSaveMarkdownFileFromSubdirWritesAtGitRoot`** : avec `--repo` pointant sur un sous-dossier (`src/sub`), le fichier est écrit dans `release-notes/` à la racine du dépôt (dossier contenant `.git`), pas dans le sous-dossier.
4. **`TestFindGitRootOutsideRepoReturnsDir`** : hors de tout dépôt, `FindGitRoot` renvoie le dossier de départ tel quel.

## Vérification de bout en bout

En plus de ces tests, le flux complet a été rejoué avec le **vrai backend Python** (IA simulée) sur un dépôt réel tagué `v1.0.0`, `v1.1.0` et `release/2.0`, lancé une fois depuis un sous-dossier et une fois depuis la racine. Dans les deux cas, on obtient `release-notes/v1.0.0_v1.1.0.md` et `release-notes/v1.1.0_release-2.0.md` à la racine du dépôt. Le premier fichier n'est pas écrasé par la seconde génération, et aucun dossier n'est créé dans le sous-dossier.

## Exécution des tests

```bash
cd test/cli
go test -v -run 'TestReleaseNotesFilePath|TestSaveMarkdownFile|TestFindGitRoot' ./...
```
