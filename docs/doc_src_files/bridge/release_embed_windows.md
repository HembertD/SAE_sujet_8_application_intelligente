# `src/bridge/release_embed_windows.go`

Intégration par `go:embed` du backend Python et du fichier `.env.exemple` pour les builds release **Windows** (`//go:build release && windows`).

## Déclarations

- `embeddedBackendName = "gitelligence-backend.exe"` : nom du binaire extrait dans `.gitelligence-runtime/<hash>/`.
- `embeddedBackendBytes` : contenu de `embedded/gitelligence-backend.exe` généré par `scripts/build_backend.py`.
- `embeddedEnvExample` : contenu de `embedded/.env.exemple` utilisé pour initialiser le `.env` portable au premier lancement.
