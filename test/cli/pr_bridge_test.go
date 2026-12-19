package cli_test

import (
	"errors"
	"os"
	"path/filepath"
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

	// Couvre aussi GeneratePR (sans progression).
	proposalSimple, err := client.GeneratePR("dev", "")
	if err != nil || !proposalSimple.Success || proposalSimple.Title == "" {
		t.Fatalf("GeneratePR() inattendu : res=%+v err=%v", proposalSimple, err)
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

func TestBridgeClientPRDelegatesToMock(t *testing.T) {
	bc := bridge.NewBackendClient(".", true, true)

	branches, err := bc.ListPRBranches()
	if err != nil || !branches.Success {
		t.Fatalf("BridgeClient.ListPRBranches() inattendu : res=%+v err=%v", branches, err)
	}

	prop, err := bc.GeneratePR("dev", "feedback test")
	if err != nil || !prop.Success {
		t.Fatalf("BridgeClient.GeneratePR() inattendu : res=%+v err=%v", prop, err)
	}

	var calls int
	propProg, err := bc.GeneratePRWithProgress("dev", "feedback", func(models.GenerationProgress) {
		calls++
	})
	if err != nil || !propProg.Success || calls == 0 {
		t.Fatalf("BridgeClient.GeneratePRWithProgress() inattendu : res=%+v err=%v calls=%d", propProg, err, calls)
	}

	created, err := bc.CreatePR(models.CreatePRRequest{
		BaseBranch: "dev",
		Title:      prop.Title,
		Body:       prop.Body,
		Draft:      false,
	})
	if err != nil || !created.Success || created.Draft {
		t.Fatalf("BridgeClient.CreatePR() inattendu : res=%+v err=%v", created, err)
	}
}

func writeFakePRPython(t *testing.T, script string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fake_python.sh")
	content := "#!/bin/sh\n" + script + "\n"
	if err := os.WriteFile(bin, []byte(content), 0o755); err != nil {
		t.Fatalf("impossible d'écrire le script factice : %v", err)
	}
	return bin
}

func TestPythonClientPRMethodsNominal(t *testing.T) {
	fake := writeFakePRPython(t, `
case "$*" in
  *"--action list-pr-branches"*)
    echo '{"success":true,"current_branch":"feat/pr","default_base":"dev","base_branches":["dev","main"],"is_pushed":true,"gh_available":true,"gh_authenticated":true}'
    ;;
  *"--action generate-pr"*"--stream"*)
    echo '{"event":"progress","stage":"llm","message":"génération","tokens":5}'
    echo '{"success":true,"title":"feat(pr): titre","body":"## Contexte\nOK"}'
    ;;
  *"--action generate-pr"*)
    echo '{"success":true,"title":"feat(pr): titre simple","body":"## Contexte\nSimple"}'
    ;;
  *"--action create-pr"*)
    echo '{"success":true,"url":"https://github.com/org/repo/pull/42","draft":true,"message":"PR créée"}'
    ;;
  *)
    echo '{"success":false,"error":"action inconnue"}'
    ;;
esac
`)
	t.Setenv("PYTHON_BIN", fake)
	pc := bridge.NewPythonClient(".")

	branches, err := pc.ListPRBranches()
	if err != nil || !branches.Success || branches.CurrentBranch != "feat/pr" {
		t.Fatalf("ListPRBranches() inattendu : res=%+v err=%v", branches, err)
	}

	prop, err := pc.GeneratePR("dev", "ajouter des logs")
	if err != nil || !prop.Success || prop.Title != "feat(pr): titre simple" {
		t.Fatalf("GeneratePR() inattendu : res=%+v err=%v", prop, err)
	}

	var gotProgress int
	propStream, err := pc.GeneratePRWithProgress("dev", "plus concis", func(models.GenerationProgress) {
		gotProgress++
	})
	if err != nil || !propStream.Success || gotProgress == 0 {
		t.Fatalf("GeneratePRWithProgress() inattendu : res=%+v err=%v progress=%d", propStream, err, gotProgress)
	}

	created, err := pc.CreatePR(models.CreatePRRequest{
		BaseBranch: "dev",
		Title:      prop.Title,
		Body:       prop.Body,
		Draft:      true,
		Reviewers:  []string{"HembertD"},
		Labels:     []string{"enhancement"},
	})
	if err != nil || !created.Success || !created.Draft || created.URL == "" {
		t.Fatalf("CreatePR() inattendu : res=%+v err=%v", created, err)
	}
}

func TestPythonClientPRMethodsErrors(t *testing.T) {
	// Cas success: false
	fakeFail := writeFakePRPython(t, `echo '{"success":false,"error":"erreur backend simulée"}'`)
	t.Setenv("PYTHON_BIN", fakeFail)
	pcFail := bridge.NewPythonClient(".")

	if _, err := pcFail.ListPRBranches(); err == nil {
		t.Errorf("ListPRBranches() : erreur attendue")
	}
	if _, err := pcFail.GeneratePR("dev", ""); err == nil {
		t.Errorf("GeneratePR() : erreur attendue")
	}
	if _, err := pcFail.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "t", Body: "b"}); err == nil {
		t.Errorf("CreatePR() : erreur attendue")
	}

	// Cas JSON invalide
	fakeBad := writeFakePRPython(t, `echo 'not-json'`)
	t.Setenv("PYTHON_BIN", fakeBad)
	pcBad := bridge.NewPythonClient(".")

	if _, err := pcBad.ListPRBranches(); err == nil {
		t.Errorf("ListPRBranches() JSON invalide : erreur attendue")
	}
	if _, err := pcBad.GeneratePR("dev", ""); err == nil {
		t.Errorf("GeneratePR() JSON invalide : erreur attendue")
	}
	if _, err := pcBad.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "t", Body: "b"}); err == nil {
		t.Errorf("CreatePR() JSON invalide : erreur attendue")
	}
}
