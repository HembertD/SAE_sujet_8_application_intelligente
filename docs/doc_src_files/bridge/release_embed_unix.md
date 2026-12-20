# `src/bridge/release_embed_unix.go`

Intégration par `go:embed` du backend Python et du fichier `.env.exemple` pour les builds release **Unix** (Linux et macOS, `//go:build release && !windows`).

## Déclarations

- `embeddedBackendName = "gitelligence-backend"` : nom du binaire extrait dans `.gitelligence-runtime/<hash>/`.
- `embeddedBackendBytes` : contenu de `embedded/gitelligence-backend` généré par `scripts/build_backend.py`.
- `embeddedEnvExample` : contenu de `embedded/.env.exemple` utilisé pour initialiser le `.env` portable au premier lancement.
