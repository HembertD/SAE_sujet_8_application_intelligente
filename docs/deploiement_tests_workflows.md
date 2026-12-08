# Tests automatisés via GitHub Actions

Cette page décrit comment les tests du projet sont lancés automatiquement par les workflows GitHub Actions.

## Objectif

Le projet utilise l’intégration continue pour vérifier automatiquement la qualité du code à chaque pull request et pour exécuter les tests unitaires et de bout en bout (E2E) dans un environnement standardisé, sans appel réseau vers l'IUT grâce au simulateur HTTP Ollama (`MOCK_AI=true`).

## Workflows disponibles

Un seul workflow est présent dans le dossier `.github/workflows/` :

- `ci.yml` : tests Go, tests unitaires Python, suite E2E (backend + binaire CLI PTY) avec mise en cache des environnements virtuels Python (`actions/cache@v4` sur `.venv`) et des modules Go (`cache-dependency-path`), résumés de couverture natifs (`$GITHUB_STEP_SUMMARY`), seuils bloquants équilibrés (`>= 80 %` Go unitaire, `>= 85 %` Python unitaire, `>= 90 %` Python combiné et `>= 88 %` Go combiné) et build/déploiement de la documentation (`go-tests`, `python-tests`, `e2e-scenarios`, `documentation-build`, `deploy-docs`).

## Workflow CI

Le fichier `.github/workflows/ci.yml` est déclenché sur les `push` (toutes branches), les `pull_request` ciblant `main` et `dev`, et manuellement via `workflow_dispatch`.

### Jobs

#### `go-tests`

Ce job vérifie le CLI Go et exécute ses tests :

1. configuration de Go à partir de `src/cli/go.mod`, avec cache des dépendances de `src/cli` et `test/cli` ;
2. dans `src/cli` : `go build ./...` puis `go vet ./...`. Ce dossier ne contient aucun fichier de test : un `go test` lancé ici répond « no test files » et passait donc au vert sans rien vérifier ;
3. installation de Python 3.12 et des dépendances du backend (`GitPython`, `PyYAML`, `python-docx`, `pypdf`), car certains tests lancent le vrai backend Python sur le dépôt (`TestPythonClientRealIntegration`, `TestVerifyPythonEnvironmentReal`, `TestPythonClientStreamingCommitIntegration`) ;
4. dans `test/cli` (`module` séparé avec `replace sae-git-cli => ../../src/cli`) : exécution de `go test -v -cover -coverpkg=sae-git-cli/...` avec `PYTHON_BIN` et `MOCK_AI=true`, publication via `go tool cover -func` et vérification du seuil minimal (`>= 80 %`).
5. compilation du binaire CLI (`go build -o /tmp/git-generator .`).

#### `python-tests`

Ce job exécute les tests unitaires rapides du backend Python avec mesure de couverture native :

```bash
python -m pytest -m "not slow and not e2e" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -v
python -m coverage report --format=markdown >> "$GITHUB_STEP_SUMMARY"
python -m coverage report --fail-under=85
```

#### `e2e-scenarios`

Ce job exécute les tests Python (unitaires + E2E) et instrumente le binaire CLI Go (`go build -cover` + `GOCOVERDIR`) avec `COVERAGE_PROCESS_START` pour inclure les sous-processus `core.py` dans la couverture, puis fusionne la couverture Go unitaire + E2E :

```bash
python -m pytest -m "not slow" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -v
```

Le résumé Markdown natif (`coverage report --format=markdown`) et la couverture Go combinée (`go tool covdata percent`) sont publiés dans `$GITHUB_STEP_SUMMARY`, puis les seuils minimaux sont vérifiés (`--fail-under=90` en Python et `>= 88 %` en Go combiné).

*(Le job `e2e-gui-playwright` viendra compléter ce pipeline dès le raccordement de la branche `feature/gui`, en réutilisant la même fabrique de dépôts et `MOCK_AI_TRACE_FILE`.)*

#### `documentation-build` et `deploy-docs`

Le site MkDocs n'est construit (et déployé sur GitHub Pages pour `main`) qu'après réussite des jobs `go-tests`, `python-tests` et `e2e-scenarios`.

## Vérification locale

Un `Makefile` à la racine regroupe les commandes standard :

```bash
# Couverture Python (unitaires + E2E + sous-processus) et Go (unitaires + binaire E2E)
make coverage

# Uniquement Python (avec lignes manquantes)
COVERAGE_FILE="$PWD/.coverage" COVERAGE_PROCESS_START="$PWD/.coveragerc" ~/monenv/bin/pytest -m "not slow" --cov=src/git_commit_release_notes_generator --cov-report=term-missing

# Tests lents contre le vrai serveur Ollama
~/monenv/bin/pytest -m slow -q
```

Pour viser un autre serveur le temps d'une exécution, sans modifier le `.env` :

```bash
OLLAMA_BASE_URL=http://10.22.28.190:11434 python -m pytest -m slow -q -rs
```

Avant de lancer ces tests, `test/conftest.py` vérifie une seule fois, en 3 secondes au plus, que le serveur Ollama configuré (`OLLAMA_BASE_URL`) répond (sinon les tests `slow` sont sautés automatiquement avec la raison affichée via `-rs`).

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
