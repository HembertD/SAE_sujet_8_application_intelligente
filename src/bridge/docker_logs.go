package bridge

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DockerLogsSnapshot décrit l'état de préparation du conteneur Ollama Docker
// ainsi que les dernières lignes du terminal du conteneur.
type DockerLogsSnapshot struct {
	Lines         []string
	Phase         string // "stopped", "starting", "pulling", "ready", "error"
	ProgressLabel string
	Percent       int // -1 si inconnu, 0..100 si un pourcentage de téléchargement est détecté
	Error         string
}

var (
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	pullPctRe    = regexp.MustCompile(`(\d{1,3})%`)
	pullSizeRe   = regexp.MustCompile(`(\d+(?:\.\d+)?\s*[KMGT]?B\s*/\s*\d+(?:\.\d+)?\s*[KMGT]?B)`)
)

func cleanDockerLogLine(raw string) string {
	// Gère les retours chariot \r utilisés par `ollama pull` pour animer la barre :
	// on conserve le dernier segment non vide de la ligne.
	if strings.Contains(raw, "\r") {
		parts := strings.Split(raw, "\r")
		for i := len(parts) - 1; i >= 0; i-- {
			seg := strings.TrimSpace(ansiEscapeRe.ReplaceAllString(parts[i], ""))
			if seg != "" {
				return seg
			}
		}
		return ""
	}
	return strings.TrimRight(ansiEscapeRe.ReplaceAllString(raw, ""), " \t")
}

// ParseDockerOllamaLogs analyse la sortie de `docker compose logs ollama` pour
// en déduire la phase courante (démarrage, téléchargement du modèle, prêt, erreur)
// et l'avancement éventuel du `ollama pull`.
func ParseDockerOllamaLogs(raw string, running bool) *DockerLogsSnapshot {
	snap := &DockerLogsSnapshot{
		Phase:   "stopped",
		Percent: -1,
	}
	if !running {
		snap.ProgressLabel = "Conteneur arrêté"
	} else {
		snap.Phase = "starting"
		snap.ProgressLabel = "Démarrage du serveur Ollama…"
	}

	rawLines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(rawLines))
	for _, rl := range rawLines {
		cleaned := cleanDockerLogLine(rl)
		if strings.TrimSpace(cleaned) != "" {
			lines = append(lines, cleaned)
		}
	}
	snap.Lines = lines

	if !running {
		return snap
	}

	var targetModel string
	var lastPct = -1
	var lastSize string
	var lastPullDetail string
	var hasError string

	for _, line := range lines {
		// Retire le préfixe compose éventuel ("gitelligence-ollama  | ...")
		msg := line
		if idx := strings.Index(msg, "| "); idx >= 0 && idx < 40 {
			msg = strings.TrimSpace(msg[idx+2:])
		}
		lower := strings.ToLower(msg)

		switch {
		case strings.Contains(msg, "ERREUR :"):
			hasError = msg
		case strings.Contains(msg, "Waiting for Ollama server"):
			snap.Phase = "starting"
			snap.ProgressLabel = "Démarrage du serveur Ollama…"
		case strings.Contains(msg, "Ollama server is ready"):
			snap.Phase = "starting"
			snap.ProgressLabel = "Serveur prêt, vérification du modèle…"
		case strings.Contains(msg, "Pulling model "):
			snap.Phase = "pulling"
			after := strings.TrimPrefix(msg[strings.Index(msg, "Pulling model "):], "Pulling model ")
			targetModel = strings.Fields(strings.TrimSuffix(after, "..."))[0]
			lastPullDetail = "Téléchargement de " + targetModel + "…"
		case strings.Contains(lower, "pulling ") || strings.Contains(lower, "verifying sha256") || strings.Contains(lower, "writing manifest"):
			snap.Phase = "pulling"
			if m := pullPctRe.FindStringSubmatch(msg); len(m) == 2 {
				if p, err := strconv.Atoi(m[1]); err == nil && p >= 0 && p <= 100 {
					lastPct = p
				}
			}
			if m := pullSizeRe.FindStringSubmatch(msg); len(m) == 2 {
				lastSize = strings.TrimSpace(m[1])
			}
			if strings.Contains(lower, "verifying sha256") {
				lastPullDetail = "Vérification de l'intégrité (sha256)…"
			} else if strings.Contains(lower, "writing manifest") {
				lastPullDetail = "Finalisation du manifeste…"
			} else if strings.Contains(lower, "pulling manifest") {
				lastPullDetail = "Récupération du manifeste…"
			}
		case strings.Contains(msg, "already present") || lower == "success":
			snap.Phase = "ready"
			hasError = ""
			lastPct = 100
		case snap.Phase == "starting" && strings.Contains(msg, "[GIN]") &&
			(strings.Contains(msg, `"/api/chat"`) || strings.Contains(msg, `"/api/generate"`) || strings.Contains(msg, `"/api/tags"`)):
			// Après plusieurs minutes de fonctionnement, les lignes de démarrage initial
			// peuvent être sorties du --tail : des requêtes API servies prouvent que le serveur est prêt.
			snap.Phase = "ready"
			lastPct = 100
		}
	}

	if hasError != "" {
		snap.Phase = "error"
		snap.ProgressLabel = hasError
		snap.Error = hasError
		return snap
	}

	switch snap.Phase {
	case "pulling":
		snap.Percent = lastPct
		prefix := "Téléchargement du modèle"
		if targetModel != "" {
			prefix = "Téléchargement de " + targetModel
		}
		if lastPct >= 0 && lastSize != "" {
			snap.ProgressLabel = fmt.Sprintf("%s : %d%% (%s)", prefix, lastPct, lastSize)
		} else if lastPct >= 0 {
			snap.ProgressLabel = fmt.Sprintf("%s : %d%%", prefix, lastPct)
		} else if lastPullDetail != "" {
			snap.ProgressLabel = lastPullDetail
		} else {
			snap.ProgressLabel = prefix + "…"
		}
	case "ready":
		snap.Percent = 100
		if targetModel != "" {
			snap.ProgressLabel = fmt.Sprintf("Prêt — %s disponible", targetModel)
		} else {
			snap.ProgressLabel = "Prêt — modèle disponible"
		}
	}
	return snap
}

// ReadDockerOllamaLogs récupère les dernières lignes du terminal du conteneur
// Ollama via `docker compose logs` et en extrait l'état de préparation.
func ReadDockerOllamaLogs(appRoot string, tail int, running bool) *DockerLogsSnapshot {
	if tail <= 0 {
		tail = 80
	}
	if appRoot == "" {
		appRoot = FindAppRoot()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "compose", "logs", "--no-color", "--tail", strconv.Itoa(tail), "ollama")
	cmd.Dir = appRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return &DockerLogsSnapshot{
			Phase:         "error",
			Percent:       -1,
			ProgressLabel: "Logs Docker indisponibles",
			Error:         strings.TrimSpace(string(out)),
		}
	}
	return ParseDockerOllamaLogs(string(out), running)
}
