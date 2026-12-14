package cli_test

import (
	"errors"
	"testing"
	"time"

	"gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// TestMockClientCancelGeneration verifies that MockClient.CancelGeneration()
// properly interrupts a running generation and returns ErrGenerationCanceled.
func TestMockClientCancelGeneration(t *testing.T) {
	mock := bridge.NewMockClient(t.TempDir())
	mock.SimulateDelay = true

	started := make(chan struct{}, 1)
	onProgress := func(models.GenerationProgress) {
		select {
		case started <- struct{}{}:
		default:
		}
	}

	result := make(chan error, 1)
	go func() {
		_, err := mock.GenerateCommitWithProgress("", onProgress)
		result <- err
	}()

	select {
	case <-started:
	case err := <-result:
		t.Fatalf("la génération s'est terminée avant l'annulation : %v", err)
	case <-time.After(cancelTimeout):
		t.Fatal("aucun événement de progression reçu")
	}

	if !mock.CancelGeneration() {
		t.Fatal("CancelGeneration doit renvoyer true pendant une génération")
	}

	select {
	case err := <-result:
		if !errors.Is(err, bridge.ErrGenerationCanceled) {
			t.Fatalf("attendu ErrGenerationCanceled, obtenu : %v", err)
		}
	case <-time.After(cancelTimeout):
		t.Fatal("la génération n'a pas rendu la main après CancelGeneration")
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
