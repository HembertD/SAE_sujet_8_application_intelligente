package cli_test

import (
	"errors"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gitelligence-bridge"
	"gitelligence-cli/ui"
)

// TestPythonClientCommandContextCancellation verifies cancellation of a
// running Python process through the client's generation context.
func TestPythonClientCommandContextCancellation(t *testing.T) {
	t.Setenv("PYTHON_BIN", "")
	appRoot := t.TempDir()
	fakePython := filepath.Join(appRoot, "fake-python")
	if runtime.GOOS == "windows" {
		fakePython += ".exe"
	}
	writeFakePython(t, fakePython, "", fakePythonHang)
	if err := bridge.WritePythonBinSetting(appRoot, fakePython); err != nil {
		t.Fatal(err)
	}

	client := bridge.NewPythonClientWithAppRoot(appRoot, appRoot)
	result := make(chan error, 1)
	go func() {
		_, err := client.GenerateCommitWithProgress("", nil)
		result <- err
	}()

	deadline := time.NewTimer(cancelTimeout)
	defer deadline.Stop()
	started := make(chan struct{})
	go func() {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			if client.CancelGeneration() {
				close(started)
				return
			}
			select {
			case <-ticker.C:
			case <-deadline.C:
				return
			}
		}
	}()

	select {
	case <-started:
	case <-deadline.C:
		t.Fatal("le processus Python n'a pas démarré dans le délai imparti")
	}

	select {
	case err := <-result:
		if !errors.Is(err, bridge.ErrGenerationCanceled) {
			t.Fatalf("attendu ErrGenerationCanceled, obtenu : %v", err)
		}
	case <-time.After(cancelTimeout):
		t.Fatal("la génération n'a pas rendu la main après son annulation")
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
