//go:build release

package bridge

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

//go:embed embedded/docker-compose.yml
var embeddedDockerComposeYML []byte

//go:embed embedded/docker-compose.gpu.yml
var embeddedDockerComposeGPUYML []byte

//go:embed embedded/Dockerfile
var embeddedDockerfile []byte

//go:embed embedded/entrypoint.sh
var embeddedEntrypointSh []byte

// isReleaseBuild indique si le binaire a été compilé avec le tag -tags release.
const isReleaseBuild = true

var (
	embeddedExtractMu   sync.Mutex
	embeddedExtractPath string
)

// portableAppDir retourne le dossier de l'exécutable afin de garder le binaire
// 100 % portable (le .env et le runtime restent à côté de l'exécutable).
// Sur macOS, si l'exécutable est dans un bundle *.app/Contents/MacOS/,
// on remonte au dossier parent du .app.
func portableAppDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if realExe, errEval := filepath.EvalSymlinks(exe); errEval == nil {
		exe = realExe
	}
	dir := filepath.Dir(exe)
	if runtime.GOOS == "darwin" {
		if filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
			appBundle := filepath.Dir(filepath.Dir(dir))
			if strings.HasSuffix(appBundle, ".app") {
				return filepath.Dir(appBundle)
			}
		}
	}
	return dir
}

// ensurePortableEnv crée le fichier .env à côté du binaire s'il n'existe pas encore.
func ensurePortableEnv(appRoot string) {
	if appRoot == "" || len(embeddedEnvExample) == 0 {
		return
	}
	envPath := filepath.Join(appRoot, ".env")
	if _, err := os.Stat(envPath); err == nil {
		return
	}
	_ = os.WriteFile(envPath, embeddedEnvExample, 0o600)
}

// ResolveEmbeddedBackend extrait (si nécessaire) le backend Python embarqué
// dans <appRoot>/.gitelligence-runtime/<hash>/ et retourne son chemin.
func ResolveEmbeddedBackend(appRoot string) (string, bool, error) {
	if len(embeddedBackendBytes) == 0 {
		return "", false, fmt.Errorf("le backend Python embarqué est vide dans ce binaire release")
	}

	if appRoot == "" {
		appRoot = portableAppDir()
	}
	ensurePortableEnv(appRoot)

	embeddedExtractMu.Lock()
	defer embeddedExtractMu.Unlock()

	if embeddedExtractPath != "" {
		if info, err := os.Stat(embeddedExtractPath); err == nil && !info.IsDir() {
			return embeddedExtractPath, true, nil
		}
	}

	sum := sha256.Sum256(embeddedBackendBytes)
	hashPrefix := hex.EncodeToString(sum[:8])
	runtimeDir := filepath.Join(appRoot, ".gitelligence-runtime", hashPrefix)
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		// Repli dans le dossier temporaire système si le dossier du binaire n'est pas inscriptible.
		runtimeDir = filepath.Join(os.TempDir(), "gitelligence-runtime", hashPrefix)
		if errTmp := os.MkdirAll(runtimeDir, 0o755); errTmp != nil {
			return "", false, fmt.Errorf("impossible de créer le dossier runtime : %w", errTmp)
		}
	}

	binPath := filepath.Join(runtimeDir, embeddedBackendName)
	if info, err := os.Stat(binPath); err == nil && !info.IsDir() && info.Size() == int64(len(embeddedBackendBytes)) {
		embeddedExtractPath = binPath
		return binPath, true, nil
	}

	tmpPath := binPath + ".tmp"
	if err := os.WriteFile(tmpPath, embeddedBackendBytes, 0o755); err != nil {
		return "", false, fmt.Errorf("impossible d'extraire le backend Python embarqué : %w", err)
	}
	if err := os.Rename(tmpPath, binPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", false, fmt.Errorf("impossible de finaliser le backend Python embarqué : %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(binPath, 0o755)
	}

	embeddedExtractPath = binPath
	return binPath, true, nil
}

// ResolveEmbeddedDockerDir extrait les fichiers Docker Compose embarqués dans
// <appRoot>/.gitelligence-runtime/docker/ afin de garder le dossier de l'application
// minimal (uniquement le binaire et le .env).
func ResolveEmbeddedDockerDir(appRoot string) (string, bool, error) {
	if len(embeddedDockerComposeYML) == 0 {
		return "", false, nil
	}
	if appRoot == "" {
		appRoot = portableAppDir()
	}

	dockerDir := filepath.Join(appRoot, ".gitelligence-runtime", "docker")
	if err := os.MkdirAll(dockerDir, 0o755); err != nil {
		dockerDir = filepath.Join(os.TempDir(), "gitelligence-runtime", "docker")
		if errTmp := os.MkdirAll(dockerDir, 0o755); errTmp != nil {
			return "", false, fmt.Errorf("impossible de créer le dossier docker runtime : %w", errTmp)
		}
	}

	files := []struct {
		name string
		data []byte
		perm os.FileMode
	}{
		{"docker-compose.yml", embeddedDockerComposeYML, 0o644},
		{"docker-compose.gpu.yml", embeddedDockerComposeGPUYML, 0o644},
		{"Dockerfile", embeddedDockerfile, 0o644},
		{"entrypoint.sh", embeddedEntrypointSh, 0o755},
	}

	for _, f := range files {
		if len(f.data) == 0 {
			continue
		}
		target := filepath.Join(dockerDir, f.name)
		if err := os.WriteFile(target, f.data, f.perm); err != nil {
			return "", false, fmt.Errorf("impossible d'extraire %s : %w", f.name, err)
		}
	}

	return dockerDir, true, nil
}
