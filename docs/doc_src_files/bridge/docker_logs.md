# `src/bridge/docker_logs.go`

Lecture et analyse en temps réel des logs du conteneur Docker Ollama (`gitelligence-ollama`) pour exposer l'état de préparation du LLM dans l'interface TUI.

## Types principaux

- **`DockerLogsSnapshot`** : état agrégé de la préparation Docker :
  - `State` : `"stopped"`, `"starting"`, `"pulling"`, `"ready"`, `"error"`
  - `Model` : nom du modèle en cours de téléchargement ou prêt
  - `Progress` : pourcentage de téléchargement (`0..100`)
  - `SizeInfo` : progression en taille (`ex. 266 MB/522 MB`)
  - `Summary` : libellé lisible en français
  - `Lines` : dernières lignes de logs nettoyées (sans séquences ANSI)

## Fonctions exposées

- **`ParseDockerOllamaLogs(raw string, running bool) *DockerLogsSnapshot`** : parse la sortie brute de `docker compose logs` (gère les retours chariot `\r`, les séquences ANSI, `Pulling model`, les pourcentages, `already present`/`success`, les erreurs `ERREUR :`, ainsi que les requêtes `[GIN]` `/api/chat`, `/api/generate`, `/api/tags` après un long uptime).
- **`ReadDockerOllamaLogs(appRoot string, tail int, running bool) (*DockerLogsSnapshot, error)`** : exécute `docker compose logs --no-color --tail <N> ollama` depuis `appRoot` et retourne le snapshot analysé.
