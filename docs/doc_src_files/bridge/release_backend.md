# `src/bridge/release_backend.go`

Gestion du mode **release portable** (`//go:build release`). Ce fichier embarque les ressources Docker Compose via `go:embed` et fournit les utilitaires d'extraction à la volée pour permettre un exécutable autonome.

## Constantes et variables globales

- `isReleaseBuild = true` : active les comportements spécifiques au mode release dans le bridge (`env.go`, `python_client.go`).
- `embeddedDockerComposeYML`, `embeddedDockerComposeGPUYML`, `embeddedDockerfile`, `embeddedEntrypointSh` : contenus embarqués depuis `src/bridge/embedded/`.
- `embeddedExtractMu` / `embeddedExtractPath` : cache protégé par mutex du chemin d'extraction du backend Python.

## Fonctions

- `portableAppDir() string` : retourne le dossier réel de l'exécutable (après résolution des liens symboliques). Sur macOS, si le binaire se trouve dans `*.app/Contents/MacOS/`, remonte jusqu'au dossier parent du bundle `.app`.
- `ensurePortableEnv(appRoot string)` : crée `<appRoot>/.env` à partir de `embeddedEnvExample` (mode `0600`) s'il n'existe pas encore.
- `ResolveEmbeddedBackend(appRoot string) (string, bool, error)` : extrait (si nécessaire) `embeddedBackendBytes` dans `<appRoot>/.gitelligence-runtime/<sha256[:8]>/<embeddedBackendName>` (avec repli dans `os.TempDir()` si le dossier est en lecture seule), vérifie la taille existante pour éviter les réécritures inutiles, et applique les permissions d'exécution sous Unix.
- `ResolveEmbeddedDockerDir(appRoot string) (string, bool, error)` : extrait `docker-compose.yml`, `docker-compose.gpu.yml`, `Dockerfile` et `entrypoint.sh` dans `<appRoot>/.gitelligence-runtime/docker/` (avec repli dans `os.TempDir()` si nécessaire) afin de garder le dossier de l'application minimal.
