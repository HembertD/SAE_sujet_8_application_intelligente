//go:build !release

package bridge

// isReleaseBuild indique si le binaire a été compilé avec le tag -tags release.
const isReleaseBuild = false

// portableAppDir retourne le dossier portable en mode release (vide en développement).
func portableAppDir() string {
	return ""
}

// ResolveEmbeddedBackend retourne le chemin vers le backend Python embarqué.
// En mode développement, aucun binaire n'est embarqué.
func ResolveEmbeddedBackend(_ string) (string, bool, error) {
	return "", false, nil
}

// ResolveEmbeddedDockerDir retourne le dossier contenant les fichiers Docker embarqués.
// En mode développement, les fichiers à la racine du dépôt sont utilisés directement.
func ResolveEmbeddedDockerDir(_ string) (string, bool, error) {
	return "", false, nil
}
