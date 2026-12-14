package cli_test

import (
	"testing"

	"gitelligence-cli/ui"
)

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
