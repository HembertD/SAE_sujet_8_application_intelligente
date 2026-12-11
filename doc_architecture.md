# Architecture de documentation du projet
## Principe

La documentation est divisée en deux parties dans `mkdocs.yml` :

1. **Documentation utilisateur** (prioritaire) : `docs/index.md` et `docs/utilisateur/`. Elle contient tout ce dont un utilisateur a besoin pour installer, configurer et utiliser Gitelligence, avec des captures d’écran dans `docs/assets/images/utilisateur/`. C’est aussi l’unique contenu du livrable PDF `documentation.pdf`.
2. **Documentation technique** : documentation miroir du code, des tests, de la CI et du suivi de sprint. Elle reste consultable sur le site MkDocs mais n’est plus incluse dans le PDF.

La documentation technique est placée dans :

- docs/doc_src_files : documentation des fichiers de src
- docs/doc_test_files : documentation des fichiers de test

Les deux dossiers sont des miroirs de :

- src
- test

La règle est simple :

- un fichier Python dans src a son équivalent .md dans docs/doc_src_files ;
- un fichier Python dans test a son équivalent .md dans docs/doc_test_files ;
- les noms de fichiers sont identiques, avec l’extension .md ;
- la structure des dossiers est conservée autant que possible.

## Convention de nommage

Exemples :

- src/git_commit_release_notes_generator/config.py
- docs/doc_src_files/git_commit_release_notes_generator/config.md

- src/bridge/env.go
- docs/doc_src_files/bridge/env.md

- src/git_commit_release_notes_generator/service/git_wrapper.py
- docs/doc_src_files/git_commit_release_notes_generator/service/git_wrapper.md

- test/cli/bridge_test.go
- docs/doc_test_files/cli/bridge_test.md

## Arborescence actuelle

```text
.
├─ .env.exemple
├─ .gitignore
├─ pytest.ini
├─ requirements.txt
├─ requirements-dev.txt
├─ README.md
├─ contributing.md
├─ doc_architecture.md
├─ .githooks/
│  ├─ pre-commit
│  └─ prepare-commit-msg
├─ Dockerfile
├─ docker-compose.yml
├─ docker-compose.gpu.yml
├─ entrypoint.sh
├─ scripts/
│  ├─ generate_documentation_pdf.py
│  └─ run_metrics.py
├─ src/
│  ├─ bridge/
│  │  ├─ go.mod
│  │  ├─ go.sum
│  │  ├─ client.go
│  │  ├─ python_client.go
│  │  ├─ mock_client.go
│  │  ├─ env.go
│  │  ├─ models/
│  │  │  └─ types.go
│  │  └─ notifications/
│  │     └─ notification.go
│  ├─ cli/
│  │  ├─ go.mod
│  │  ├─ main.go
│  │  ├─ ui/
│  │  │  ├─ box.go
│  │  │  ├─ notification.go
│  │  │  ├─ selector.go
│  │  │  ├─ spinner.go
│  │  │  └─ styles.go
│  │  └─ views/
│  │     ├─ commit_view.go
│  │     ├─ config_view.go
│  │     ├─ conflict_view.go
│  │     ├─ menu_view.go
│  │     └─ release_notes_view.go
│  ├─ gui/
│  │  ├─ wails.json
│  │  ├─ go.mod
│  │  ├─ main.go
│  │  ├─ app.go
│  │  ├─ app_test.go
│  │  ├─ build/
│  │  └─ frontend/
│  │     ├─ package.json
│  │     ├─ vite.config.js
│  │     ├─ index.html
│  │     └─ src/
│  │        ├─ main.js
│  │        └─ style.css
│  └─ git_commit_release_notes_generator/
│     ├─ __init__.py
│     ├─ config.py
│     ├─ models.py
│     ├─ ollama_client/
│     │  ├─ __init__.py
│     │  ├─ base.py
│     │  ├─ embedding.py
│     │  ├─ exceptions.py
│     │  ├─ llm.py
│     │  ├─ mock_llm.py
│     │  └─ prompts/
│     │     └─ commit_message_system.txt
│     └─ service/
│        ├─ __init__.py
│        ├─ core.py
│        ├─ git_wrapper.py
│        └─ utils.py
├─ docs/
│  ├─ index.md
│  ├─ utilisateur/
│  │  ├─ demarrage-rapide.md
│  │  ├─ installation.md
│  │  ├─ configuration.md
│  │  ├─ prise-en-main.md
│  │  ├─ generer-un-commit.md
│  │  ├─ generer-des-release-notes.md
│  │  ├─ conflits-git.md
│  │  ├─ ollama-et-docker.md
│  │  └─ depannage.md
│  ├─ assets/images/utilisateur/
│  ├─ explication_go_cli.md
│  ├─ monitoring/
│  │  ├─ sprint-00.md
│  │  └─ sprint-01.md
│  ├─ doc_scripts_files/
│  │  └─ run_metrics.md
│  ├─ doc_src_files/
│  │  ├─ Dockerfile.md
│  │  ├─ docker-compose.md
│  │  ├─ entrypoint.md
│  │  ├─ bridge/
│  │  │  ├─ go_mod.md
│  │  │  ├─ backend_client.md
│  │  │  ├─ client.md
│  │  │  ├─ python_client.md
│  │  │  ├─ mock_client.md
│  │  │  ├─ env.md
│  │  │  ├─ models/
│  │  │  │  └─ types.md
│  │  │  └─ notifications/
│  │  │     └─ notification.md
│  │  ├─ cli/
│  │  │  ├─ go_mod.md
│  │  │  ├─ main.md
│  │  │  ├─ ui/
│  │  │  │  ├─ box.md
│  │  │  │  ├─ notification.md
│  │  │  │  ├─ spinner.md
│  │  │  │  └─ styles.md
│  │  │  └─ views/
│  │  │     ├─ commit_view.md
│  │  │     ├─ config_view.md
│  │  │     ├─ conflict_view.md
│  │  │     ├─ menu_view.md
│  │  │     └─ release_notes_view.md
│  │  ├─ gui/
│  │  │  ├─ main.md
│  │  │  ├─ app.md
│  │  │  └─ frontend.md
│  │  └─ git_commit_release_notes_generator/
│  │     ├─ __init__.md
│  │     ├─ config.md
│  │     ├─ models.md
│  │     ├─ ollama_client/
│  │     │  ├─ __init__.md
│  │     │  ├─ base.md
│  │     │  ├─ embedding.md
│  │     │  ├─ exceptions.md
│  │     │  ├─ llm.md
│  │     │  ├─ mock_llm.md
│  │     │  └─ prompts/
│  │     │     └─ commit_message_system.md
│  │     └─ service/
│  │        ├─ __init__.md
│  │        ├─ core.md
│  │        ├─ git_wrapper.md
│  │        └─ utils.md
│  └─ doc_test_files/
│     ├─ cli/
│     │  ├─ go_mod.md
│     │  ├─ bridge_test.md
│     │  ├─ bridge_docker_test.md
│     │  ├─ conflict_bridge_test.md
│     │  ├─ conflict_view_test.md
│     │  ├─ notification_test.md
│     │  ├─ release_notes_test.md
│     │  └─ ui_views_test.md
│     ├─ test_core.md
│     ├─ test_git_wrapper.md
│     ├─ test_ollama_llm.md
│     ├─ test_mock_ai.md
│     ├─ test_golden_diffs_slow.md
│     ├─ test_integration_git_wrapper_slow.md
│     ├─ test_ollama_llm_slow.md
│     ├─ fixtures/
│     │  └─ golden_diffs.md
│     └─ e2e/
│        ├─ helpers.md
│        ├─ repo_factory.md
│        ├─ test_e2e_backend_scenarios.md
│        └─ test_e2e_cli_pty.md
├─ test/
│  ├─ __init__.py
│  ├─ conftest.py
│  ├─ cli/
│  │  ├─ go.mod
│  │  ├─ bridge_test.go
│  │  ├─ bridge_docker_test.go
│  │  ├─ conflict_bridge_test.go
│  │  ├─ conflict_view_test.go
│  │  ├─ fake_python_test.go
│  │  ├─ notification_test.go
│  │  ├─ release_notes_test.go
│  │  └─ ui_views_test.go
│  ├─ test_core.py
│  ├─ test_git_wrapper.py
│  ├─ test_ollama_llm.py
│  ├─ test_mock_ai.py
│  ├─ test_golden_diffs_slow.py
│  ├─ test_integration_git_wrapper_slow.py
│  ├─ test_ollama_llm_slow.py
│  ├─ fixtures/
│  │  ├─ __init__.py
│  │  └─ golden_diffs.py
│  └─ e2e/
│     ├─ __init__.py
│     ├─ helpers.py
│     ├─ repo_factory.py
│     ├─ test_e2e_backend_scenarios.py
│     └─ test_e2e_cli_pty.py
└─ scripts/
   └─ run_metrics.py
```

## Rôle de chaque dossier

### src/
Le code applicatif du projet (Python pour le backend IA et git wrapper, Go pour l'interface TUI/CLI).

### Racine du projet (Docker)
Les fichiers `Dockerfile`, `docker-compose.yml`, `docker-compose.gpu.yml` et `entrypoint.sh` à la racine orchestrent le serveur Ollama local utilisé quand `USE_DOCKER_LLM=true`. `docker-compose.gpu.yml` est un override optionnel pour les hôtes équipés d'un GPU NVIDIA. Leur documentation est placée à la racine de `docs/doc_src_files/` (`Dockerfile.md`, `docker-compose.md`, `entrypoint.md`) et référencée dans la section « Docker » de `mkdocs.yml`.

### docs/utilisateur/
La documentation utilisateur prioritaire : installation, configuration, prise en main, commit, release notes, conflits Git, Ollama/Docker et dépannage. Les captures d’écran associées sont dans `docs/assets/images/utilisateur/`.

### docs/doc_src_files/
La documentation technique détaillant les fichiers de src, avec le même arbre que le code et des fichiers .md.

### docs/doc_test_files/
La documentation technique détaillant les fichiers de test, avec le même arbre que les tests et des fichiers .md.

### docs/doc_scripts_files/
La documentation technique des scripts utilitaires (mesures de métriques, benchmarks).

### docs/monitoring/
La gestion des sprints, de l’avancement et du suivi projet.

## Règles de maintenance

1. Pour une évolution visible par l’utilisateur, mettre à jour `docs/utilisateur/` en priorité et régénérer les captures si l’interface change.
2. Ajouter les fichiers .md dans docs/doc_src_files en gardant le même chemin que src.
3. Ajouter les fichiers .md dans docs/doc_test_files en gardant le même chemin que test.
4. Ne pas mélanger la documentation technique avec la gestion de sprint.
5. Mettre à jour la doc lorsqu’un module est ajouté, renommé ou refactoré.
6. Conserver la séparation claire entre :
   - documentation utilisateur : docs/utilisateur
   - architecture technique : docs/doc_src_files
   - tests et scénarios : docs/doc_test_files
   - planification / sprints : docs/monitoring

## Pourquoi cette organisation ?

Cette structure rend le projet plus lisible et extensible :

- l’utilisateur trouve en premier le guide d’utilisation, séparé de la documentation interne ;
- il est possible de retrouver rapidement le code et sa documentation correspondante ;
- les tests disposent aussi d’une documentation explicite, sans mélange avec le code applicatif ;
- les sprints restent séparés de l’architecture technique ;
- l’arborescence peut évoluer sans casser la logique documentaire.
