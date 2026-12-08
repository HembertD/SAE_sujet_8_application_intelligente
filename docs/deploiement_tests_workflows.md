# Tests automatisés via GitHub Actions

Cette page décrit comment les tests du projet sont lancés automatiquement par les workflows GitHub Actions.

## Objectif

Le projet utilise l’intégration continue pour vérifier automatiquement la qualité du code à chaque pull request et pour exécuter les tests importants dans un environnement standardisé.

## Workflows disponibles

Un seul workflow est présent dans le dossier `.github/workflows/` :

- `ci.yml` : tests Go, tests Python et build/déploiement de la documentation (jobs `go-tests`, `python-tests`, `documentation-build`, `deploy-docs`)

## Workflow CI

Le fichier `.github/workflows/ci.yml` est déclenché sur les `push` (toutes branches), les `pull_request` ciblant `main` et `dev`, et manuellement via `workflow_dispatch`.

### Jobs

#### `python-tests`

Ce job exécute la suite de tests Python (module C) :

1. installation des dépendances depuis `requirements.txt` (dont `pytest`)
2. exécution de :

```bash
python -m pytest -q
```

`pytest.ini` exclut par défaut les tests marqués `slow` (ceux qui appellent le vrai serveur Ollama de l'IUT), via `addopts = -m "not slow"`. Le job CI ne lance donc que les tests mockés, qui ne dépendent d'aucune connexion réseau — c'est précisément pour ça que la distinction `slow` / non-`slow` existe.

#### `go-tests`

Ce job vérifie le CLI Go et exécute ses tests :

1. configuration de Go à partir de `src/cli/go.mod`, avec cache des dépendances de `src/cli` et `test/cli` ;
2. dans `src/cli` : `go build ./...` puis `go vet ./...`. Ce dossier ne contient aucun fichier de test : un `go test` lancé ici répond « no test files » et passait donc au vert sans rien vérifier ;
3. installation de Python 3.12 et des dépendances du backend, car certains tests lancent le vrai backend Python sur le dépôt (`TestPythonClientRealIntegration`, `TestVerifyPythonEnvironmentReal`, `TestPythonClientStreamingCommitIntegration`) ;
4. dans `test/cli` : `go test ./...`, avec `PYTHON_BIN` pointant sur l'interpréteur installé, puisqu'il n'y a pas de `.venv` en CI.

Les tests sont dans `test/cli` parce que c'est un **module Go séparé** (`test/cli/go.mod`, avec `replace sae-git-cli => ../../src/cli`) : un `go test ./...` lancé dans `src/cli` ne les exécute jamais. Sans ce job, `help_test.go`, `release_notes_test.go`, `fake_python_test.go`, `bridge_test.go`, `notification_test.go` et `progress_test.go` ne tournaient pas sur GitHub.

## Vérification locale

Pour lancer les tests rapides localement :

```bash
python -m pytest -m "not slow" -q
```

Pour lancer les tests lents :

```bash
python -m pytest -m slow -q
```

Avant de lancer ces tests, `test/conftest.py` vérifie une seule fois, en 3 secondes au plus, que le serveur Ollama configuré (`OLLAMA_BASE_URL`) répond. S'il ne répond pas, par exemple hors du réseau de l'IUT ou sans wifi, tous les tests `slow` sont **sautés** avec la raison affichée (visible avec `-rs`), au lieu d'attendre ~21 s chacun que la connexion abandonne puis d'échouer, soit plusieurs minutes perdues. Ce ping est fait même si le `.env` active `MOCK_AI` : les tests `slow` visent toujours le vrai serveur. Il n'a lieu que si des tests `slow` sont sélectionnés : la suite rapide (`-m "not slow"`) n'est pas ralentie.

Pour viser un autre serveur le temps d'une exécution, sans modifier le `.env` :

```bash
OLLAMA_BASE_URL=http://10.22.28.190:11434 python -m pytest -m slow -q -rs
```

Pour lancer les tests Go :

```bash
cd test/cli
go test ./...
```

Les tests trouvent l'interpréteur Python via le `.venv` de l'application (`scripts/setup_python_env.py`), ou via `PYTHON_BIN` s'il est défini.

## Intérêt du workflow CI

Le workflow CI sert à :

- détecter les régressions rapidement
- vérifier les modifications avant fusion
- garantir une certaine qualité de code sur les branches principales
- conserver une exécution des tests lourds dans un cadre contrôlé
