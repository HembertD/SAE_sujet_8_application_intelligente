# `src/bridge/release_backend_dev.go`

Stubs no-op pour le mode **développement** (`//go:build !release`). Permet de compiler et tester le bridge sans embarquer le backend PyInstaller ni les fichiers Docker.

## Constantes et fonctions

- `isReleaseBuild = false` : indique que le binaire n'est pas une release autonome.
- `portableAppDir() string` : retourne `""`.
- `ResolveEmbeddedBackend(_ string) (string, bool, error)` : retourne `("", false, nil)`.
- `ResolveEmbeddedDockerDir(_ string) (string, bool, error)` : retourne `("", false, nil)`.
