package cli_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
)

func TestMockClientPRWorkflow(t *testing.T) {
	client := bridge.NewMockClient(".")
	client.SimulateDelay = false

	branches, err := client.ListPRBranches()
	if err != nil {
		t.Fatalf("ListPRBranches() erreur inattendue : %v", err)
	}
	if !branches.Success || branches.DefaultBase != "dev" || len(branches.BaseBranches) == 0 {
		t.Fatalf("réponse ListPRBranches inattendue : %+v", branches)
	}

	var progressCalls int
	proposal, err := client.GeneratePRWithProgress("dev", "ajouter les tests", func(p models.GenerationProgress) {
		progressCalls++
	})
	if err != nil {
		t.Fatalf("GeneratePRWithProgress() erreur inattendue : %v", err)
	}
	if !proposal.Success || proposal.Title == "" || !strings.Contains(proposal.Body, "## Contexte") {
		t.Fatalf("proposition PR inattendue : %+v", proposal)
	}
	if progressCalls == 0 {
		t.Errorf("attendu au moins un événement de progression")
	}

	created, err := client.CreatePR(models.CreatePRRequest{
		BaseBranch: "dev",
		Title:      proposal.Title,
		Body:       proposal.Body,
		Draft:      true,
	})
	if err != nil {
		t.Fatalf("CreatePR() erreur inattendue : %v", err)
	}
	if !created.Success || !created.Draft || created.URL == "" {
		t.Fatalf("réponse CreatePR inattendue : %+v", created)
	}
}

func TestMockClientPRValidationAndCancel(t *testing.T) {
	client := bridge.NewMockClient(".")
	client.SimulateDelay = false

	if _, err := client.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "   "}); err == nil {
		t.Fatalf("attendu une erreur pour un titre vide")
	}

	client.SimulateDelay = true
	go func() {
		time.Sleep(50 * time.Millisecond)
		client.CancelGeneration()
	}()
	_, err := client.GeneratePRWithProgress("dev", "", nil)
	if !errors.Is(err, bridge.ErrGenerationCanceled) {
		t.Fatalf("attendu ErrGenerationCanceled, obtenu : %v", err)
	}
}
