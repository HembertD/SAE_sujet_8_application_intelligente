# Tests automatisés via GitHub Actions

Cette page décrit comment les tests du projet sont lancés automatiquement par les workflows GitHub Actions.

## Objectif

Le projet utilise l’intégration continue pour vérifier automatiquement la qualité du code à chaque pull request et pour exécuter les tests unitaires et de bout en bout (E2E) dans un environnement standardisé, sans appel réseau vers l'IUT grâce au simulateur HTTP Ollama (`MOCK_AI=true`).

## Workflows disponibles

Un seul workflow est présent dans le dossier `.github/workflows/` :

- `ci.yml` : tests Go CLI, tests unitaires Python, suite E2E (backend + binaire CLI PTY), suite GUI complète (`e2e-gui-playwright` : build Vite, `go vet`/`go test -tags headless`, E2E Playwright Chromium et couverture JS V8 -> Istanbul) avec mise en cache des environnements virtuels Python, des modules Go, de npm et du navigateur Playwright, résumés de couverture natifs (`$GITHUB_STEP_SUMMARY`), seuils bloquants (`>= 80 %` Go unitaire CLI, `>= 85 %` Python unitaire, `>= 88 %` Go combiné CLI, `>= 85 %` Go GUI et `>= 85 %` JS Frontend) et build/déploiement de la documentation (`go-tests`, `python-tests`, `e2e-scenarios`, `e2e-gui-playwright`, `documentation-build`, `deploy-docs`). Les chemins des exécutables virtuels utilisent `bin` sous Linux/macOS et `Scripts` sous Windows.

## Workflow CI

Le fichier `.github/workflows/ci.yml` est déclenché sur les `push` (toutes branches), les `pull_request` ciblant `main` et `dev`, et manuellement via `workflow_dispatch`.

### Jobs

#### `go-tests`

Ce job vérifie le CLI Go et exécute ses tests :

1. configuration de Go à partir de `src/cli/go.mod`, avec cache des dépendances de `src/cli` et `test/cli` ;
2. dans `src/cli` : `go build ./...` puis `go vet ./...`. Ce dossier ne contient aucun fichier de test : un `go test` lancé ici répond « no test files » et passait donc au vert sans rien vérifier ;
3. installation de Python 3.12 et des dépendances du backend (`GitPython`, `PyYAML`, `python-docx`, `pypdf`), car certains tests lancent le vrai backend Python sur le dépôt (`TestPythonClientRealIntegration`, `TestVerifyPythonEnvironmentReal`, `TestPythonClientStreamingCommitIntegration`) ;
4. dans `test/cli` (`module` séparé avec `replace gitelligence-cli => ../../src/cli`) : exécution de `go test -v -cover -coverpkg=gitelligence-cli/...` avec `PYTHON_BIN` et `MOCK_AI=true`, publication via `go tool cover -func` et vérification du seuil minimal (`>= 80 %`).

#### `python-tests`

Ce job exécute les tests unitaires rapides du backend Python avec mesure de couverture native :

```bash
python -m pytest -m "not slow and not e2e" --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -v
python -m coverage report --format=markdown >> "$GITHUB_STEP_SUMMARY"
python -m coverage report --fail-under=85
```

#### `e2e-scenarios`

Ce job n'exécute que les tests Python marqués `e2e`, sans rejouer les tests unitaires du job `python-tests`. La couverture Python E2E inclut les sous-processus `core.py` via `COVERAGE_PROCESS_START`. Le job instrumente aussi le binaire CLI Go (`go build -cover` + `GOCOVERDIR`) et fusionne la couverture Go unitaire + E2E :

```bash
python -m pytest -m e2e --ignore=test/e2e/test_e2e_gui_playwright.py --cov=src/git_commit_release_notes_generator --cov-config=.coveragerc --cov-report=term-missing -v
```

Le résumé Markdown de la couverture Python E2E (`coverage report --format=markdown`) et la couverture Go combinée (`go tool covdata percent`) sont publiés dans `$GITHUB_STEP_SUMMARY`. Seul le seuil Go combiné (`>= 88 %`) est vérifié ici ; la couverture unitaire Python est validée séparément dans `python-tests` avec un seuil de `>= 85 %`.

#### `e2e-gui-playwright`

Ce job valide l'intégralité de l'interface graphique Wails v2 sans dépendance GTK/WebKitGTK :

1. installation et build du frontend Vite (`npm ci && npm run build` dans `src/gui/frontend` avec sourcemaps pour la couverture JS et génération de `dist/` pour `//go:embed`) ;
2. validation et tests unitaires Go de `src/gui` (`go vet -tags headless ./...` puis `go test -tags headless -cover -coverpkg=gitelligence-gui/... ./...`) ;
3. installation en cache de Playwright et Chromium headless, puis exécution des 19 tests E2E Playwright (`pytest test/e2e/test_e2e_gui_playwright.py -m e2e -v`) avec `GOCOVERDIR` et `JSCOV_DIR` ;
4. publication des rapports Go (`gitelligence-gui`) et JS (V8 -> Istanbul via `scripts/report_js_coverage.mjs`) dans `$GITHUB_STEP_SUMMARY` avec seuils bloquants (`>= 85 %` Go GUI et `>= 85 %` JS Frontend).

#### `documentation-build` et `deploy-docs`

Le site MkDocs n'est construit (et déployé sur GitHub Pages pour `main`) qu'après réussite des jobs `go-tests` et `python-tests`. Il ne dépend volontairement pas de `e2e-scenarios`, plus lent, pour garder un retour rapide sur les pull requests.

## Vérification locale

Installez d'abord les dépendances de développement dans l'environnement utilisé :

```bash
.venv/bin/python -m pip install -r requirements-dev.txt
```

La dépendance Python Playwright est incluse dans `requirements-dev.txt`. Installez aussi Chromium une fois par environnement de développement (le navigateur n'est pas installé par pip) :

```bash
.venv/bin/python -m playwright install chromium
```

Un `Makefile` à la racine regroupe les commandes standard :

```bash
# Couverture complète Python, Go et JS (unitaires + E2E)
make coverage

# Couverture locale rapide Python + Go, sans tests E2E ni rapport JS
make coverage-quick

# Étapes indépendantes, également appelées dans l'ordre par make coverage
make coverage-py      # tests unitaires Python, sans e2e ni slow
make coverage-go      # tests unitaires Go CLI et GUI
make coverage-e2e     # E2E hors Playwright GUI
make coverage-js
make coverage-report  # synthèse des données collectées par les étapes précédentes

# Uniquement Python (avec lignes manquantes)
COVERAGE_FILE="$PWD/.coverage" COVERAGE_PROCESS_START="$PWD/.coveragerc" .venv/bin/pytest -m "not slow and not e2e" --cov=src/git_commit_release_notes_generator --cov-report=term-missing

# Tests lents contre le vrai serveur Ollama
.venv/bin/pytest -m slow -q
```

`make coverage` compile le frontend une seule fois puis exécute en parallèle les étapes Python unitaire, Go unitaire (`test/cli`, `src/gui`, `src/bridge`), E2E hors GUI et Playwright GUI/JS (avec `pytest-xdist`, configurable via `PYTEST_WORKERS=4`, `E2E_WORKERS=4` et `PLAYWRIGHT_WORKERS=4`), avant de fusionner les fichiers de couverture Python (`coverage combine`) et d'afficher les totaux Python, Go et JS. `make coverage-quick` exécute en parallèle les tests unitaires Python et Go sans les E2E : il est adapté aux itérations locales rapides mais ne représente pas la couverture complète. La cible dédiée `make coverage-js` exécute les tests Playwright et exige Playwright, Chromium et des traces V8.

Toutes les cibles `coverage-*` neutralisent les notifications système, y compris dans les binaires lancés par les scénarios E2E. Les tests qui injectent un expéditeur factice continuent de tester le comportement des notifications.

`pytest` sans option exclut désormais les tests `slow` et `e2e` (`pytest.ini`) : c'est la commande rapide à lancer avant de pousser. `make test-e2e` exécute la suite E2E complète.

> [!NOTE]
> Le `Makefile` est écrit pour un shell Unix (`rm -rf`, tests `[ -x ]`). Sous Windows, exécutez `make` depuis Git Bash ou WSL, ou utilisez directement les commandes Python/Go équivalentes. Les données temporaires de couverture Go sont créées dans `.tmp/gitelligence-gocov/` à la racine du projet.

Pour viser un autre serveur le temps d'une exécution, sans modifier le `.env` :

```bash
OLLAMA_BASE_URL=http://10.22.28.190:11434 python -m pytest -m slow -q -rs
```

Avant de lancer ces tests, `test/conftest.py` vérifie une seule fois, en 3 secondes au plus, que le serveur Ollama configuré (`OLLAMA_BASE_URL`) répond (sinon les tests `slow` sont sautés automatiquement avec la raison affichée via `-rs`).

Pour lancer les tests Go :

```bash
(cd src/bridge && go test ./...)
(cd src/cli && go test ./...)
(cd test/cli && go test ./...)
```

Les tests trouvent l'interpréteur Python via le `.venv` de l'application (`scripts/setup_python_env.py`), ou via `PYTHON_BIN` s'il est défini.

## Intérêt du workflow CI

Le workflow CI sert à :

- détecter les régressions rapidement
- vérifier les modifications avant fusion
- garantir une certaine qualité de code sur les branches principales
- conserver une exécution des tests lourds dans un cadre contrôlé
