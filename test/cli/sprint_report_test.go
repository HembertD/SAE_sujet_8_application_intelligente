package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"gitelligence-bridge"
	"gitelligence-bridge/models"
)

// TestMockSprintReport vérifie la génération d'un sprint report en mode mock
func TestMockSprintReport(t *testing.T) {
	mock := bridge.NewMockClient(t.TempDir())

	res, err := mock.GetSprintReportSync(5, "7 days ago", "now")
	if err != nil {
		t.Fatalf("GetSprintReportSync a échoué : %v", err)
	}

	if !res.Success {
		t.Fatalf("Résultat non succès : %s", res.Error)
	}

	if res.SprintNumber != 5 {
		t.Errorf("SprintNumber attendu 5, obtenu %d", res.SprintNumber)
	}

	if res.CommitCount < 0 {
		t.Errorf("CommitCount ne doit pas être négatif : %d", res.CommitCount)
	}

	if res.Markdown == "" {
		t.Error("Markdown ne doit pas être vide")
	}

	// Vérifie la structure attendue
	expectedSections := []string{
		"# Sprint #5",
		"Période",
		"Objectifs du Sprint",
		"User Stories",
		"Livrables",
		"Métriques",
	}
	for _, section := range expectedSections {
		if !strings.Contains(res.Markdown, section) {
			t.Errorf("Section manquante dans le markdown : %s", section)
		}
	}
}

// TestBridgeClientSprintReport vérifie la délégation via BridgeClient
func TestBridgeClientSprintReport(t *testing.T) {
	t.Setenv("MOCK_AI", "true")
	dir := t.TempDir()
	client := bridge.NewBackendClientWithAppRoot(dir, dir, true, true)

	res, err := client.GetSprintReportSync(3, "7 days ago", "now")
	if err != nil {
		t.Fatalf("GetSprintReportSync a échoué : %v", err)
	}

	if !res.Success {
		t.Fatalf("Résultat non succès : %s", res.Error)
	}

	if res.SprintNumber != 3 {
		t.Errorf("SprintNumber attendu 3, obtenu %d", res.SprintNumber)
	}

	// Couvre également BridgeClient.GetSprintReport (avec callback)
	res2, err := client.GetSprintReport(4, "7 days ago", "now", func(p models.GenerationProgress) {})
	if err != nil || !res2.Success || res2.SprintNumber != 4 {
		t.Fatalf("BridgeClient.GetSprintReport inattendu : resp=%+v err=%v", res2, err)
	}
}

// TestPythonClientSprintReport vérifie GetSprintReport et GetSprintReportSync via le backend Python (MOCK_AI=true).
func TestPythonClientSprintReport(t *testing.T) {
	t.Setenv("MOCK_AI", "true")
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pyClient := bridge.NewPythonClient(repoRoot)

	resSync, err := pyClient.GetSprintReportSync(1, "7 days ago", "now")
	if err != nil || resSync == nil || !resSync.Success {
		t.Fatalf("PythonClient.GetSprintReportSync échoué : resp=%+v err=%v", resSync, err)
	}

	var gotProgress bool
	resStream, err := pyClient.GetSprintReport(2, "7 days ago", "now", func(p models.GenerationProgress) {
		gotProgress = true
	})
	if err != nil || resStream == nil || !resStream.Success {
		t.Fatalf("PythonClient.GetSprintReport échoué : resp=%+v err=%v", resStream, err)
	}
	_ = gotProgress
}

// TestSprintReportWithProgress vérifie le callback de progression (optionnel)
func TestSprintReportWithProgress(t *testing.T) {
	mock := bridge.NewMockClient(t.TempDir())

	var progressEvents []models.GenerationProgress
	res, err := mock.GetSprintReport(2, "2024-01-01", "2024-01-07", func(p models.GenerationProgress) {
		progressEvents = append(progressEvents, p)
	})
	if err != nil {
		t.Fatalf("GetSprintReport a échoué : %v", err)
	}

	if !res.Success {
		t.Fatalf("Résultat non succès : %s", res.Error)
	}

	// En mode mock, on peut ne pas recevoir de progress si la simulation est instantanée
	// Mais la fonction doit s'exécuter sans erreur
	if res.SprintNumber != 2 {
		t.Errorf("SprintNumber attendu 2, obtenu %d", res.SprintNumber)
	}
}

// TestSprintReportZeroSprintNumber teste le comportement avec sprint_number=0
func TestSprintReportZeroSprintNumber(t *testing.T) {
	mock := bridge.NewMockClient(t.TempDir())

	res, err := mock.GetSprintReportSync(0, "7 days ago", "now")
	if err != nil {
		t.Fatalf("GetSprintReportSync a échoué : %v", err)
	}

	if !res.Success {
		t.Fatalf("Résultat non succès : %s", res.Error)
	}

	// Le mock doit gérer 0 sans planter
	if res.SprintNumber < 0 {
		t.Errorf("SprintNumber ne doit pas être négatif : %d", res.SprintNumber)
	}
}

// TestSprintReportEmptyPeriod teste avec une période sans commits (mock return)
func TestSprintReportEmptyPeriod(t *testing.T) {
	// Ce test serait plus pertinent avec un vrai backend qui renvoie 0 commits
	// Pour l'instant le mock renvoie toujours des données
	mock := bridge.NewMockClient(t.TempDir())

	res, err := mock.GetSprintReportSync(1, "2020-01-01", "2020-01-07")
	if err != nil {
		t.Fatalf("GetSprintReportSync a échoué : %v", err)
	}

	if !res.Success {
		t.Fatalf("Résultat non succès : %s", res.Error)
	}
}
