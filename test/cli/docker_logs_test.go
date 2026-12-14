package cli_test

import (
	"strings"
	"testing"

	bridge "gitelligence-bridge"
)

func TestParseDockerOllamaLogsAllStates(t *testing.T) {
	// 1. Conteneur arrêté
	s := bridge.ParseDockerOllamaLogs("", false)
	if s.Phase != "stopped" {
		t.Fatalf("phase stopped attendue, reçu %q", s.Phase)
	}

	// 2. Démarrage initial (logs vides mais conteneur actif)
	s = bridge.ParseDockerOllamaLogs("", true)
	if s.Phase != "starting" {
		t.Fatalf("phase starting attendue, reçu %q", s.Phase)
	}

	// 3. Téléchargement en cours avec \r, ANSI, pourcentage et taille
	rawPull := strings.Join([]string{
		"gitelligence-ollama | Démarrage du serveur Ollama...",
		"gitelligence-ollama | Pulling model 'qwen3:0.6b'...",
		"gitelligence-ollama | \x1b[?25lpulling manifest \rpulling 7f4030143c1c:  51% ▕████████        ▏ 266 MB/522 MB  12 MB/s  20s",
	}, "\n")
	s = bridge.ParseDockerOllamaLogs(rawPull, true)
	if s.Phase != "pulling" || s.Percent != 51 {
		t.Fatalf("phase pulling 51%% attendue, reçu phase=%q pct=%d label=%q", s.Phase, s.Percent, s.ProgressLabel)
	}
	if !strings.Contains(s.ProgressLabel, "266 MB/522 MB") {
		t.Fatalf("ProgressLabel attendu avec 266 MB/522 MB, reçu %q", s.ProgressLabel)
	}

	// 4. Modèle déjà présent / prêt
	rawReady := "gitelligence-ollama | Pulling model 'qwen3:0.6b'...\ngitelligence-ollama | Model 'qwen3:0.6b' is already present.\n"
	s = bridge.ParseDockerOllamaLogs(rawReady, true)
	if s.Phase != "ready" {
		t.Fatalf("phase ready attendue, reçu phase=%q", s.Phase)
	}

	// 5. Serveur actif depuis longtemps (uniquement des lignes [GIN])
	rawGin := "gitelligence-ollama  | [GIN] 2026/12/14 - 14:20:01 | 200 |   12.3ms | 172.18.0.1 | POST \"/api/chat\"\n"
	s = bridge.ParseDockerOllamaLogs(rawGin, true)
	if s.Phase != "ready" {
		t.Fatalf("phase ready attendue sur logs [GIN], reçu %q", s.Phase)
	}

	// 6. Erreur explicite
	rawErr := "gitelligence-ollama | ERREUR : impossible de télécharger le modèle\n"
	s = bridge.ParseDockerOllamaLogs(rawErr, true)
	if s.Phase != "error" || !strings.Contains(s.ProgressLabel, "ERREUR") {
		t.Fatalf("phase error attendue, reçu phase=%q label=%q", s.Phase, s.ProgressLabel)
	}
}

func TestReadDockerOllamaLogsAndMockStopVolumes(t *testing.T) {
	// ReadDockerOllamaLogs sur un dossier sans docker-compose.yml retourne un snapshot cohérent
	snap := bridge.ReadDockerOllamaLogs(t.TempDir(), 20, false)
	if snap == nil || (snap.Phase != "stopped" && snap.Phase != "error") {
		t.Fatalf("snapshot stopped ou error attendu, reçu %+v", snap)
	}

	// StopDockerOllamaWithVolumes sur MockBackendClient (false et true)
	mock := bridge.NewBackendClient(".", true, true)
	resKeep, err := mock.StopDockerOllamaWithVolumes(false)
	if err != nil || resKeep == nil || !resKeep.Success {
		t.Fatalf("StopDockerOllamaWithVolumes(false) a échoué : res=%+v err=%v", resKeep, err)
	}
	resPurge, err := mock.StopDockerOllamaWithVolumes(true)
	if err != nil || resPurge == nil || !resPurge.Success {
		t.Fatalf("StopDockerOllamaWithVolumes(true) a échoué : res=%+v err=%v", resPurge, err)
	}
}
