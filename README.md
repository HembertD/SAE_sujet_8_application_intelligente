```text
▄▀▀▀ ▀ ▀█▀ █▀▀ █   █   ▀ ▄▀▀▀ █▀▀ █▄ █ ▄▀▀ █▀▀
█ ▀█ █  █  ██▄ █   █   █ █ ▀█ ██▄ █ ▀█ █   ██▄
▀▄▄▀ ▀  ▀  ▀▀▀ ▀▀▀ ▀▀▀ ▀ ▀▄▄▀ ▀▀▀ ▀  ▀ ▀▀▀ ▀▀▀   Workbench Git & IA locale
```

<div align="center">

# Gitelligence

**Application intelligente (CLI/TUI et interface graphique) qui automatise vos workflows Git grâce à un LLM local (Ollama) ou distant (OpenAI, Anthropic, Gemini, etc.).**

<p>
  <a href="https://hembertd.github.io/SAE_sujet_8_application_intelligente/">
    <img src="https://img.shields.io/badge/Documentation-MkDocs-526CFE?style=flat&logo=materialformkdocs&logoColor=white" alt="Documentation" />
  </a>
  <a href="https://github.com/HembertD/SAE_sujet_8_application_intelligente/releases">
    <img src="https://img.shields.io/badge/T%C3%A9l%C3%A9charger-Releases-2ea44f?style=flat&logo=github&logoColor=white" alt="Télécharger" />
  </a>
  <a href="https://github.com/MaxenceLAURENCE">
    <img src="https://img.shields.io/badge/GitHub-Maxence-181717?style=flat&logo=github&logoColor=white" alt="Maxence" />
  </a>
  <a href="https://github.com/Fr0st16">
    <img src="https://img.shields.io/badge/GitHub-Enzo-181717?style=flat&logo=github&logoColor=white" alt="Enzo" />
  </a>
  <a href="https://github.com/HembertD">
    <img src="https://img.shields.io/badge/GitHub-Dorian-181717?style=flat&logo=github&logoColor=white" alt="Dorian" />
  </a>
</p>

</div>

## Fonctionnalités principales

- **Messages de commit intelligents** : analyse du `git diff` staged et génération de messages respectant **Conventional Commits** (`feat:`, `fix:`, `docs:`, …).
- **Notes de version & Changelogs** : synthèse de l'historique entre deux tags Git au format Markdown.
- **Résolution assistée de conflits** : inspection des conflits de merge/rebase, proposition de résolution IA et application guidée.
- **Intégration de branches & Pull Requests** : analyse d'intégration, création et review de PR.
- **Sécurité** : filtrage des fichiers binaires et masquage automatique des données sensibles (clés API, tokens) avant tout envoi au modèle.
- **Double interface** : un terminal interactif (**CLI / TUI** en Go) et une interface graphique (**GUI** Wails), 100 % autonomes et portables en release.

---

## Utilisation avec les binaires autonomes (Release portable)

Les archives de release sont téléchargeables sur la page [GitHub Releases](https://github.com/HembertD/SAE_sujet_8_application_intelligente/releases) pour **Linux, Windows et macOS** et sont 100 % **portables** (aucun fichier de configuration dans `~/.config/`, `%AppData%` ou `~/Library/Application Support/`).

Chaque archive `.zip` contient le binaire et son fichier `.env` associé :

- `gitelligence-gui-<os>-<arch>.zip` → `gitelligence-gui` (`.exe` / `.app`) + `.env`
- `gitelligence-cli-<os>-<arch>.zip` → `git-generator` (`.exe`) + `.env`

### Lancer la GUI

1. Décompressez l'archive `gitelligence-gui-<os>-<arch>.zip`.
2. Double-cliquez sur `gitelligence-gui` (ou lancez `./gitelligence-gui` dans un terminal).
3. Le fichier `.env` placé à côté du binaire est créé et mis à jour automatiquement depuis l'onglet **Configuration**.

### Lancer le CLI / TUI

```bash
# Lancement interactif (analyse le dépôt courant)
./git-generator

# Cibler un autre dépôt Git
./git-generator --repo /chemin/vers/un/depot

# Afficher l'aide ou la version
./git-generator --help
./git-generator --version

# Choisir un modèle pour la session (sans modifier le .env)
./git-generator --model qwen3:0.6b

# Forcer l'utilisation du serveur Ollama Docker
./git-generator --docker-llm
```

*(Sous Windows, remplacez `./git-generator` par `.\git-generator.exe`.)*

> [!NOTE]
> Le backend Python et les fichiers Docker Compose sont embarqués dans le binaire release : vous n'avez besoin ni de Python ni d'un `.venv` sur la machine cible.

---

## Utilisation en développement (dans le dépôt)

### 1. Configuration de l'environnement

```bash
cp .env.exemple .env
```

Ajustez au besoin `OLLAMA_BASE_URL`, `OLLAMA_MODEL`, `OLLAMA_TIMEOUT_S` ou `LLM_API_KEY`.

### 2. Initialiser le `.venv` Python

```bash
# Linux / macOS
python3 scripts/setup_python_env.py --dev

# Windows
python scripts/setup_python_env.py --dev
```

### 3. Compiler et lancer le CLI / TUI

```bash
cd src/cli
go build -o git-generator .
./git-generator --repo ../..
```

Flags utiles en développement :

- `--dev` : débloque les options de simulation dans la configuration ;
- `--mockInterface` : simule l'interface complète (requiert `--dev`) ;
- `--mockIA` : simule le LLM hors-ligne sans Ollama (requiert `--dev`) ;
- `--python-bin <chemin>` : surcharge l'interpréteur Python ;
- `--app-dir <chemin>` : spécifie la racine applicative contenant le `.env`.

### 4. Compiler et lancer la GUI

```bash
# Installer les dépendances frontend (première fois)
cd src/gui/frontend && npm ci && cd ../..

# Lancer en mode développement
cd src/gui && wails dev

# Ou compiler le binaire
cd src/gui && wails build
```

### 5. Lancer les tests

```bash
# Tests unitaires Python (rapides)
.venv/bin/python -m pytest

# Tests E2E + CLI PTY + GUI Playwright
make test-e2e

# Tests Go
(cd src/bridge && go test ./...)
(cd src/gui && go test ./...)
(cd test/cli && go test ./...)

# Couverture de code (Makefile)
make coverage          # Couverture complète en parallèle (Python + Go + E2E + JS) + rapport
make coverage-quick    # Couverture rapide sans E2E ni JS (Python + Go unitaires)
make coverage-py       # Couverture Python unitaire uniquement
make coverage-go       # Couverture Go (CLI + GUI + Bridge)
make coverage-e2e      # Couverture E2E hors Playwright
make coverage-js       # Couverture JS frontend via Playwright
make coverage-report   # Affiche le rapport de synthèse à partir des mesures existantes
make clean-cov         # Supprime les fichiers et rapports de couverture
```

---

## Documentation

- **[Démarrage rapide](docs/utilisateur/demarrage-rapide.md)**
- **[Documentation utilisateur](docs/index.md)**
- **[PDF utilisateur](documentation.pdf)**

---

## Équipe

- **Maxence LAURENCE**
- **Enzo CIUFFA**
- **Dorian HEMBERT**
