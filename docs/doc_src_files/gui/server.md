# Serveur HTTP RPC & SSE pour tests E2E (`src/gui/server.go`)

Fichier source associé : `src/gui/server.go`

## Description

Expose le frontend compilé (`frontend/dist`) ainsi que l'ensemble des méthodes de `App` via un serveur HTTP local lorsque l'application est lancée avec `--serve <addr>`. Ce mode permet l'exécution des tests E2E Playwright et de la couverture Go en environnement CI sans serveur graphique.

## Endpoints exposés

- `GET /` : sert les assets statiques embarqués (`frontend/dist`).
- `GET /api/health` : renvoie `{"status": "ok", "repo": "..."}` utilisé par le frontend pour détecter le mode HTTP bridge.
- `GET /api/events` : flux **Server-Sent Events (SSE)** diffusant les événements `generation:progress` en temps réel.
- `POST /api/call/<MethodName>` : point d'entrée RPC JSON (`{"args": [...]}` → `{"result": ...}` ou `{"error": ...}`) dispatché vers toutes les méthodes publiques de `App` (dont `CancelGeneration`, `SaveLLMKeyConfig`, `SetOllamaProvider`, `StopDockerOllamaWithVolumes`, `ListPRBranches`, `GeneratePR`, `CreatePR`, `ListReviewTargets`, `GeneratePRReview`, `PublishPRReview`, `GetSprintReport` et `SaveSprintReportMarkdown`).

## Cycle de vie

- Écrit `LISTENING http://<host>:<port>` sur `stdout` dès que le socket TCP est prêt.
- Gère proprement `SIGINT` / `SIGTERM` avec arrêt gracieux du serveur HTTP afin de garantir l'écriture des fichiers de couverture Go (`GOCOVERDIR`).
- Remplace l'expéditeur de notifications système par un expéditeur inoffensif pendant le mode `--serve`. Les tests E2E peuvent activer et vérifier le réglage `ENABLE_NOTIFICATIONS` sans afficher de notifications sur le poste du développeur.
