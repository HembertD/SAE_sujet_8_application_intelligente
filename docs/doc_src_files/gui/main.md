# Point d'entrée de l'interface graphique (`src/gui/main.go`)

Fichier source associé : `src/gui/main.go`

## Description

Point d'entrée exécutable de l'application graphique `git-gui`. Parse les drapeaux de ligne de commande, vérifie l'environnement Python au démarrage, instancie `App` puis lance soit la fenêtre native Wails (`runDesktopApp`), soit le serveur HTTP local (`runHTTPServer`) lorsque `--serve` est fourni.

## Drapeaux CLI supportés

- `--dev` : active le mode développement (requis pour les options de mock et ouvre l'inspecteur WebView en mode desktop).
- `--mockInterface` : active la simulation complète sans Git ni Python (requiert `--dev`).
- `--mockIA` : active le mock LLM sans serveur Ollama (requiert `--dev`).
- `--docker-llm` : force l'utilisation du conteneur Ollama piloté par Docker Compose.
- `--repo` : chemin du dépôt Git cible (défaut `.`).
- `--app-dir` : racine applicative contenant le `.env`.
- `--python-bin` : surcharge explicite de l'interpréteur Python (`PYTHON_BIN`).
- `--serve` : adresse d'écoute HTTP (ex. `127.0.0.1:0`) pour les tests E2E Playwright et le mode headless.

## Points clés

- Embarque le frontend compilé via `//go:embed all:frontend/dist`.
- Refuse le lancement avec `--mockInterface` ou `--mockIA` sans `--dev` (code retour `1`), en parité stricte avec le CLI.
- Affiche un diagnostic non bloquant si l'environnement Python n'est pas valide afin que l'utilisateur puisse le corriger dans l'onglet *Configuration*.
