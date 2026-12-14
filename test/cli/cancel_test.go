package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gitelligence-bridge"
	"gitelligence-cli/ui"
)

func TestPythonClientCommandContextCancellation(t *testing.T) {
	// Le client doit executer le vrai module Python du projet : comme les
	// autres tests d'integration, on fixe explicitement PYTHONPATH et
	// PYTHON_BIN (la CI n'a pas de .venv au chemin de developpement).
	projectRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PYTHONPATH", filepath.Join(projectRoot, "src"))
	t.Setenv("PYTHON_BIN", os.Getenv("PYTHON_BIN"))
	t.Setenv("GITELLIGENCE_APP_ROOT", projectRoot)

	appRoot := t.TempDir()
	client := bridge.NewPythonClientWithAppRoot(appRoot, projectRoot)

	// Un contexte deja annule doit faire echouer la commande avant tout
	// appel Python : exec.CommandContext ne demarre pas le sous-processus.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client.SetCancelContext(ctx, cancel)
	defer client.ClearCancelContext()

	if _, err := client.GetRecentCommits(1); !errors.Is(err, context.Canceled) &&
		!errors.Is(err, bridge.ErrCancelled) && err == nil {
		t.Fatal("une commande avec un contexte annule doit renvoyer une erreur")
	}
}

func TestLiveProgressCancelContext(t *testing.T) {
	progress := ui.NewLiveProgress("test")
	progress.Start()
	if progress.Cancelled() {
		t.Fatal("un nouveau LiveProgress ne doit pas être annulé")
	}
	select {
	case <-progress.Context().Done():
		t.Fatal("le contexte ne doit pas être fermé avant Cancel")
	default:
	}
	progress.Cancel()
	if !progress.Cancelled() {
		t.Fatal("Cancel doit marquer la génération comme annulée")
	}
	select {
	case <-progress.Context().Done():
	default:
		t.Fatal("Cancel doit fermer le contexte")
	}
	progress.Stop()
}
