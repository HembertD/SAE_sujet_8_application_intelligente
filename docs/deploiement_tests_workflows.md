# Tests automatisés via GitHub Actions

Cette page décrit comment les tests du projet sont lancés automatiquement par les workflows GitHub Actions.

## Objectif

Le projet utilise l’intégration continue pour vérifier automatiquement la qualité du code à chaque pull request et pour exécuter les tests unitaires et de bout en bout (E2E) dans un environnement standardisé, sans appel réseau vers l'IUT grâce au simulateur HTTP Ollama (`MOCK_AI=true`).

## Workflows disponibles

Un seul workflow est présent dans le dossier `.github/workflows/` :

- `ci.yml` : tests Go, tests unitaires Python, suite E2E (backend + binaire CLI PTY) et build/déploiement de la documentation (`go-tests`, `python-tests`, `e2e-scenarios`, `documentation-build`, `deploy-docs`).

## Workflow CI

Le fichier `.github/workflows/ci.yml` est déclenché sur les `push` (toutes branches), les `pull_request` ciblant `main` et `dev`, et manuellement via `workflow_dispatch`.

### Jobs

#### `go-tests`

Ce job vérifie l'ensemble du code Go du CLI :

1. configuration de Go à partir de `src/cli/go.mod` et de Python (`GitPython`, `PyYAML`) pour les tests d'intégration du bridge ;
2. exécution de `go test -v ./...` dans `src/cli` et de `PYTHON_BIN="$(which python)" MOCK_AI=true go test -v ./...` dans `test/cli` ;
3. compilation du binaire CLI (`go build -o /tmp/git-generator .`).

#### `python-tests`

Ce job exécute les tests unitaires rapides du backend Python :

1. installation des dépendances depuis `requirements.txt` ;
2. exécution de :

```bash
python -m pytest -m "not slow and not e2e" -v
```

`pytest.ini` exclut également par défaut les tests marqués `slow` (ceux qui appellent le vrai serveur Ollama de l'IUT).

#### `e2e-scenarios`

Ce job exécute la suite de tests de bout en bout (`test/e2e/`) :

1. installation de Go et des dépendances Python (`requirements.txt`, incluant `pexpect`, `python-docx`, `pypdf`) ;
2. exécution de :

```bash
python -m pytest -m e2e -v
```

Cette suite génère automatiquement des dépôts Git temporaires (`repo_factory.py`) et teste avec `MOCK_AI=true` + `MOCK_AI_TRACE_FILE` :
- les commits (texte simple, secrets masqués, gros textes tronqués, `.pdf`, `.docx`, images `.png` via vision, `.zip`, commit mixte) ;
- la résolution de conflits de merge (`both_modified`, `diff3`, rejet binaire) côté backend (`core.py`) ;
- les release notes (scénario chaîné complet et historique massif > 100 commits) ;
- les pannes et retries (`MOCK_AI_SCENARIO`) ;
- le pilotage clavier complet du vrai binaire `git-generator` en pseudo-terminal (`pexpect` PTY).

*(Le job `e2e-gui-playwright` viendra compléter ce pipeline dès le raccordement de la branche `feature/gui`, en réutilisant la même fabrique de dépôts et `MOCK_AI_TRACE_FILE`.)*

#### `documentation-build` et `deploy-docs`

Le site MkDocs n'est construit (et déployé sur GitHub Pages pour `main`) qu'après réussite des jobs `go-tests`, `python-tests` et `e2e-scenarios`.

## Vérification locale

Pour lancer les tests unitaires Python rapides :

```bash
pytest -m "not slow and not e2e" -v
```

Pour lancer la suite E2E complète (backend + CLI PTY) :

```bash
pytest -m e2e -v
```

Pour lancer les tests lents contre le vrai serveur Ollama :

```bash
pytest -m slow -q
```

Pour lancer les tests Go :

```bash
cd test/cli && PYTHON_BIN=~/monenv/bin/python MOCK_AI=true go test -v ./...
```
