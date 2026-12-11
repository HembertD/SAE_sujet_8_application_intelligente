# Gitelligence - Application intelligente

## Présentation

```
L'objectif de cette SAÉ est de développer Gitelligence, un outil en ligne de commande (CLI) ou une interface graphique locale capable d'automatiser la rédaction des messages de commit et la génération de notes de version (release notes).
Les développeurs négligent souvent la qualité des messages de commit, ce qui rend l'historique du projet difficile à lire et la génération de changelogs fastidieuse. Gitelligence analyse les différences de code (git diff) pour déléguer cette tâche sémantique à un LLM.
```

## Fonctionnalités principales :
```
Analyse de code : exécution et parsing de la commande git diff pour extraire les modifications locales avant le commit.
Génération structurée : utilisation de gemma4:26b avec un prompt strict pour générer un message respectant la norme Conventional Commits (ex. feat: ajout du bouton de connexion).
Synthèse de version : extraction de l'historique entre deux tags Git et génération d'un changelog organisé par catégories (Corrections, Nouveautés, Régressions) au format Markdown.
Sécurité : filtrage pour exclure les fichiers binaires ou les données sensibles (clés d'API) avant l'envoi au modèle.
```
## Auteurs du sujet

- Rémi Cozot
- Rémi Synave

## Membres du projet

- Dorian HEMBERT
- Enzo CIUFFA
- Maxence LAURENCE

## Documentation utilisateur & prise en main

La documentation utilisateur est la documentation prioritaire du projet :

- **[Démarrage rapide](docs/utilisateur/demarrage-rapide.md)** : installer et lancer Gitelligence en quelques minutes ;
- **[Tutoriel complet](docs/index.md)** : accueil de la documentation utilisateur ;
- **[PDF utilisateur](documentation.pdf)** : guide complet au format PDF, sans documentation technique.

La documentation technique reste disponible séparément dans la seconde partie du site MkDocs.


### Démarrage rapide :

1. **Configuration d'environnement :**
   Copiez le fichier modèle à la racine du projet :
   ```bash
   cp .env.exemple .env
   ```
   Ajustez au besoin l'URL du serveur Ollama (`OLLAMA_BASE_URL`), le modèle (`OLLAMA_MODEL`) ou le timeout (`OLLAMA_TIMEOUT_S`).

2. **Initialisation de l'environnement Python :**
   Le backend Python a besoin d'un interpréteur dédié avec ses dépendances d'exécution (`requirements.txt`). Créez l'environnement virtuel autonome du projet :
   ```bash
   # Windows
   python scripts/setup_python_env.py
   # Linux / macOS (la commande "python" n'existe souvent pas, seulement "python3")
   python3 scripts/setup_python_env.py
   ```
   Cela crée `.venv/` à la racine du projet et y installe les dépendances d'exécution. C'est l'étape standard attendue par le CLI Go : sans elle (et sans `PYTHON_BIN` renseigné dans le `.env`), le CLI refuse de démarrer et affiche un message guidé pour corriger la situation.

   > [!NOTE]
   > Pour utiliser un interpréteur déjà existant (CI, conteneur, venv personnel) plutôt que ce `.venv` dédié, renseignez `PYTHON_BIN` dans le `.env` à la place de cette étape (ex : `PYTHON_BIN=C:\chemin\vers\python.exe` sous Windows, `PYTHON_BIN=/chemin/vers/python3` sous Linux).

   > [!NOTE]
   > **Contributeurs** : ajoutez `--dev` (`python scripts/setup_python_env.py --dev`) pour installer aussi `requirements-dev.txt` (tests, couverture et documentation).

3. **Compilation du CLI :**
   ```bash
   cd src/cli && go build -o git-generator .
   ```

4. **Exécution :**
   ```bash
   # Lancement standard (utilise les paramètres du .env à la racine) :
   ./git-generator

   # Afficher l'aide intégrée ou la version :
   ./git-generator --help
   ./git-generator --version

   # Lancement en mode développeur (débloque la modification des mocks dans la configuration) :
   ./git-generator --dev

   # Lancement en forçant la simulation de l'interface (mode démo, requiert --dev) :
   ./git-generator --dev --mockInterface

   # Lancement en forçant la simulation de l'IA (hors-ligne sans Ollama, requiert --dev) :
   ./git-generator --dev --mockIA

   # Lancement en ciblant un autre dépôt Git :
   ./git-generator --repo /chemin/vers/un/autre/projet
   ```

### Interface Graphique (GUI Wails) :

Gitelligence propose également une interface graphique de bureau native et moderne développée avec **Wails v2** (orchestrateur Go, WebKitGTK 4.1 et frontend Web Cyber Glassmorphism).

1. **Compilation de l'application GUI :**
   ```bash
   cd src/gui
   ~/go/bin/wails build -tags webkit2_41
   ```
   Le binaire autonome `git-gui` est généré dans `src/gui/build/bin/git-gui` (et disponible à la racine).

2. **Lancement de l'interface graphique :**
   ```bash
   # Lancement standard :
   ./git-gui

   # Lancement en mode développeur (débloque les options de mock) :
   ./git-gui --dev

   # Lancement en simulation complète (mode démo sans Git ni Python) :
   ./git-gui --dev --mockInterface

   # Lancement en ciblant un autre dépôt Git :
   ./git-gui --repo /chemin/vers/un/autre/projet
   ```

3. **Exécution des tests de l'application GUI :**
   ```bash
   cd src/gui && go test -v ./...
   ```

   **Options disponibles :**
   - `-h`, `--help` : affiche l’aide intégrée et quitte avec le code `0`, sans lancer Python ni l’interface.
   - `-v`, `--version` : affiche la version de Gitelligence et quitte avec le code `0`.
   - `--repo <chemin>` : dépôt Git cible à analyser (par défaut `.`).
   - `--dev` : active le mode développement (autorise les flags de simulation en CLI et la modification des options de mock dans l'interface de configuration).
   - `--mockInterface` : force la simulation complète de l'interface en mode démo (requiert obligatoirement `--dev`).
   - `--mockIA` : force la simulation de l'IA hors-ligne sans serveur Ollama (requiert obligatoirement `--dev`).
   - `--docker-llm` : force l'utilisation du conteneur Ollama local piloté par Docker Compose.
   - `--python-bin <chemin>` : chemin explicite vers l'interpréteur Python à utiliser (surcharge le `.env` et `.venv`).
   - `--model <nom>` : modèle Ollama pour la session, sans modifier le `.env` (vérifié au démarrage).
   - `--app-dir <chemin>` : racine de l'application Gitelligence (contenant le code et le `.env`). Détectée automatiquement dans 99% des cas pour garantir l'isolation complète du `.env`.

   > [!CAUTION]
   > L'utilisation de `--mockInterface` ou `--mockIA` sans le flag `--dev` lève une erreur bloquante et interrompt immédiatement l'exécution.

5. **Exécution des tests :**
   Tous les tests sont centralisés dans le dossier `test/`. Installez d'abord les dépendances de développement (`requirements-dev.txt`) dans l'environnement utilisé :
   ```bash
   .venv/bin/python -m pip install -r requirements-dev.txt
   # Windows : .venv\Scripts\python -m pip install -r requirements-dev.txt
   ```
   - **Tests Python rapides (backend & wrapper Git)** :
     ```bash
     pytest
     ```
     `pytest.ini` exclut par défaut les tests `slow` (réseau) et `e2e` (compilation Go + PTY, plus lents). Utilisez `pytest -m e2e` ou `make test-e2e` pour la suite E2E complète.
   - **Tests Go (CLI, bridge & mock)** :
     ```bash
     cd test/cli && go test -v ./...
     ```

   > [!NOTE]
   > Le `Makefile` est écrit pour un shell Unix (`rm -rf`, tests `[ -x ]`). Sous Windows, exécutez `make` depuis Git Bash ou WSL, ou utilisez directement les commandes Python/Go équivalentes. Les données de couverture Go sont stockées dans `.tmp/gitelligence-gocov/` à la racine du projet.

6. **Serveur Ollama local via Docker (optionnel) :**
   Pour utiliser un serveur Ollama local déployé avec Docker Compose plutôt que le serveur distant de l'IUT, tout peut se faire depuis le TUI :
   1. lancez l'application ;
   2. ouvrez **Configuration** : l'écran affiche deux informations distinctes :
      - `LLM via Docker` : le mode utilisé par l'application (`USE_DOCKER_LLM`) ;
      - `Conteneur Docker` : l'état réel du conteneur Ollama (`En cours`, `Arrêté` ou `Indisponible`) ;
   3. appuyez sur **`[D]`** : le mode Docker est activé et le conteneur est construit/démarré automatiquement (`docker compose up -d --build`). Un second appui sur `[D]` désactive le mode et arrête le conteneur.

   Le backend Python communique alors avec `http://localhost:11434`. L'option `[M]` reste disponible pour modifier les autres paramètres. Le démarrage manuel reste possible :
   ```bash
   # Construire et lancer le conteneur Ollama (modèle défini par OLLAMA_MODEL, gemma4:26b par défaut)
   docker compose up -d --build
   ```

   Le modèle téléchargé est celui de `OLLAMA_MODEL` dans le `.env` (par défaut `gemma4:26b`, le modèle de référence du serveur IUT). Pour un mode Docker local sur une machine limitée en RAM, utiliser par exemple `gemma4:12b` (~8 Go) dans le `.env`. Le premier lancement peut être long ; suivez la progression avec `docker compose logs -f ollama`.

   Si le conteneur s'arrête juste après le démarrage, l'écran Configuration affiche `LLM Docker activé mais conteneur arrêté` avec le modèle configuré et la commande de logs. Vérifiez que `OLLAMA_MODEL` correspond à un modèle existant : par exemple `smollm:135` n'existe pas (utiliser `smollm:135m`), tandis que `gemma4:12b` et `gemma4:26b` sont valides.

   Pour activer le GPU NVIDIA (si `nvidia-container-toolkit` est installé) :
   ```bash
   docker compose -f docker-compose.yml -f docker-compose.gpu.yml up -d --build
   ```

   Pour revenir au serveur distant de l'IUT, appuyez sur `[D]` dans l'écran Configuration ou exécutez manuellement :
   ```bash
   docker compose down
   ```
   
   Documentation détaillée :
   - [docs/doc_src_files/docker-compose.md](docs/doc_src_files/docker-compose.md) : orchestration du serveur Ollama
   - [docs/doc_src_files/Dockerfile.md](docs/doc_src_files/Dockerfile.md) : image Docker du serveur Ollama
   - [docs/doc_src_files/entrypoint.md](docs/doc_src_files/entrypoint.md) : script d'initialisation du conteneur


## Technologies

- Go pour le frontend / CLI
- Python pour le backend et la logique métier
- Git pour la gestion des changements
- MkDocs pour la documentation web
- Pandoc pour la génération du PDF de documentation
- GitHub Actions pour la CI/CD

## Documentation du dépôt

- [Documentation utilisateur (PDF)](documentation.pdf)

### Génération du PDF avant commit

Le PDF est régénéré lors d'un commit qui modifie la documentation MkDocs, puis ajouté au même commit. Pour activer le hook dans votre clone :

```bash
# Windows : python -m pip install -r requirements.txt
python3 -m pip install -r requirements.txt
./scripts/install_git_hooks.sh
```

Le hook utilise le `.venv` du projet s'il existe, sinon `python` sous Windows et `python3` ailleurs.

Pandoc et XeLaTeX doivent également être installés. Sur Ubuntu/Debian :

```bash
sudo apt-get install pandoc texlive-xetex texlive-latex-recommended texlive-fonts-recommended lmodern
```

Le projet contient plusieurs niveaux de documentation, répartis selon leur objectif.

### 1. Documentation générale et architecture

- [doc_architecture.md](doc_architecture.md) : architecture documentaire du projet et règle de correspondance entre le code et la documentation
- [docs/index.md](docs/index.md) : accueil de la documentation utilisateur

### 2. Documentation utilisateur (prioritaire)

La documentation utilisateur est réunie dans [docs/utilisateur](docs/utilisateur) :

- [Démarrage rapide](docs/utilisateur/demarrage-rapide.md)
- [Installation](docs/utilisateur/installation.md)
- [Configuration](docs/utilisateur/configuration.md)
- [Prise en main](docs/utilisateur/prise-en-main.md)
- [Générer un message de commit](docs/utilisateur/generer-un-commit.md)
- [Générer des release notes](docs/utilisateur/generer-des-release-notes.md)
- [Conflits Git](docs/utilisateur/conflits-git.md)
- [Ollama et Docker](docs/utilisateur/ollama-et-docker.md)
- [Dépannage](docs/utilisateur/depannage.md)

Les captures d’écran sont stockées dans `docs/assets/images/utilisateur/`.

### 3. Documentation technique du code source

La documentation technique du code est dans le dossier :

- [docs/doc_src_files](docs/doc_src_files)

Elle suit la même arborescence que le dossier source :

- [src](src)
- [docs/doc_src_files](docs/doc_src_files)

Exemples :

- [src/git_commit_release_notes_generator/config.py](src/git_commit_release_notes_generator/config.py)
- [docs/doc_src_files/git_commit_release_notes_generator/config.md](docs/doc_src_files/git_commit_release_notes_generator/config.md)

### 4. Documentation des tests

La documentation des tests et cas de validation est dans :

- [docs/doc_test_files](docs/doc_test_files)

Elle correspond aux fichiers du dossier tests :

- [test](test)
- [docs/doc_test_files](docs/doc_test_files)

### 5. Suivi de projet et sprints

La documentation de suivi est dans :

- [docs/monitoring](docs/monitoring)

Elle contient les comptes-rendus de sprint et le suivi d’avancement du projet.

### 6. CI, déploiement et documentation opérationnelle

- [docs/deploiement_documentation.md](docs/deploiement_documentation.md) : documentation du déploiement de la doc
- [docs/deploiement_tests_workflows.md](docs/deploiement_tests_workflows.md) : documentation de la CI / tests GitHub Actions
- [docs/explication_go_cli.md](docs/explication_go_cli.md) : explication du CLI Go
- [docs/doc_src_files/docker-compose.md](docs/doc_src_files/docker-compose.md) : serveur Ollama local via Docker
- [docs/doc_src_files/Dockerfile.md](docs/doc_src_files/Dockerfile.md) : image Docker du serveur Ollama

### 7. Documentation générée en PDF

Le PDF est produit automatiquement via GitHub Actions à partir de la section « Documentation utilisateur » de `mkdocs.yml`. Il est généré sur les branches principales lors des push et des pull requests.

La sortie attendue est un document unique contenant **uniquement la documentation utilisateur**, avec couverture, date, version et table des matières. La documentation miroir technique n’y est plus incluse.

## Arborescence principale

```text
.
├── README.md
├── contributing.md
├── doc_architecture.md
├── mkdocs.yml
├── pytest.ini
├── requirements.txt
├── requirements-dev.txt
├── .github/
│   └── workflows/
│       └── ci.yml
├── src/
│   └── cli/
│   └── git_commit_release_notes_generator/
├── test/
├── docs/
│   ├── index.md
│   ├── utilisateur/
│   ├── assets/images/utilisateur/
│   ├── deploiement_documentation.md
│   ├── deploiement_tests_workflows.md
│   ├── explication_go_cli.md
│   ├── monitoring/
│   ├── doc_src_files/
│   └── doc_test_files/
├── scripts/
│   └── run_metrics.py
└── .gitignore
```

voir plus dans le fichier [doc_architecture.md](doc_architecture.md)

## Règle de documentation

La documentation suit cette convention :

- la documentation utilisateur est dans [docs/utilisateur](docs/utilisateur) et constitue la documentation prioritaire
- le code applicatif est dans [src](src)
- la documentation technique correspondante est dans [docs/doc_src_files](docs/doc_src_files)
- les tests sont dans [test](test)
- leur documentation correspondante est dans [docs/doc_test_files](docs/doc_test_files)
- le suivi projet est dans [docs/monitoring](docs/monitoring)
- la documentation de déploiement et CI est dans [docs](docs)

## Liens utiles

- [Documentation MkDocs](docs/index.md)
- [Architecture de documentation](doc_architecture.md)
- [Déploiement de la documentation](docs/deploiement_documentation.md)
- [Tests automatisés](docs/deploiement_tests_workflows.md)
- [Serveur Ollama local via Docker](docs/doc_src_files/docker-compose.md)
- [Projet GitHub](https://github.com/hembertd/SAE_sujet_8_application_intelligente)

## Trello

- https://trello.com/invite/b/6a9e6bc6e505a585bbe40bf8/ATTIa7cd65089f34fb9e4d5b7e8d388a9f602737B962/saesujet8applicationintelligente

## Note

La documentation est mise à jour au fil du projet. Si vous ajoutez un module ou un test, pensez à :

- ajouter la documentation correspondante dans le dossier adéquat
- mettre à jour la navigation MkDocs si nécessaire
- vérifier que le PDF de documentation se régénère correctement via GitHub Actions