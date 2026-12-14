package cli_test

import (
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
		if !contains(res.Markdown, section) {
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

// Helper
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr)))
}

func init() {
	// Nécessaire pour que le mock fonctionne
}
