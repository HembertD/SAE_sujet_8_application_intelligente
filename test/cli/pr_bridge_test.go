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

	// Base vide -> repli sur "dev"
	propDefaultBase, err := client.GeneratePRWithProgress("", "", nil)
	if err != nil || propDefaultBase.BaseBranch != "dev" {
		t.Fatalf("GeneratePRWithProgress(base vide) inattendu : res=%+v err=%v", propDefaultBase, err)
	}

	// Custom overrides sur MockClient
	client.CustomPRBranches = &models.PRBranchesResponse{Success: true, CurrentBranch: "feat/custom", DefaultBase: "main"}
	customBr, err := client.ListPRBranches()
	if err != nil || customBr.CurrentBranch != "feat/custom" {
		t.Fatalf("CustomPRBranches non pris en compte : %+v err=%v", customBr, err)
	}
	client.CustomPRBranches = nil

	client.CustomPRProposal = &models.PRProposal{Success: true, Title: "feat: custom", Body: "body"}
	customProp, err := client.GeneratePR("dev", "")
	if err != nil || customProp.Title != "feat: custom" {
		t.Fatalf("CustomPRProposal non pris en compte : %+v err=%v", customProp, err)
	}
	client.CustomPRProposal = nil

	client.CustomCreatePR = &models.CreatePRResponse{Success: true, URL: "https://example.com/pr/1"}
	customCreated, err := client.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "ok"})
	if err != nil || customCreated.URL != "https://example.com/pr/1" {
		t.Fatalf("CustomCreatePR non pris en compte : %+v err=%v", customCreated, err)
	}
	client.CustomCreatePR = nil

	// CustomError sur les 3 méthodes PR du MockClient
	expectedErr := errors.New("erreur mock forcée")
	client.CustomError = expectedErr
	if _, err := client.ListPRBranches(); !errors.Is(err, expectedErr) {
		t.Fatalf("ListPRBranches CustomError attendu, obtenu : %v", err)
	}
	if _, err := client.GeneratePR("dev", ""); !errors.Is(err, expectedErr) {
		t.Fatalf("GeneratePR CustomError attendu, obtenu : %v", err)
	}
	if _, err := client.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "ok"}); !errors.Is(err, expectedErr) {
		t.Fatalf("CreatePR CustomError attendu, obtenu : %v", err)
	}
	client.CustomError = nil

	client.SimulateDelay = true
	go func() {
		time.Sleep(50 * time.Millisecond)
		client.CancelGeneration()
	}()
	_, err = client.GeneratePRWithProgress("dev", "", nil)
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
    printf '%s\n' '{"success":true,"current_branch":"feat/pr","default_base":"dev","base_branches":["dev","main"],"is_pushed":true,"gh_available":true,"gh_authenticated":true}'
    ;;
  *"--action generate-pr"*"--stream"*)
    printf '%s\n' '{"event":"progress","phase":"generating","detail":"génération","output_tokens":5}'
    printf '%s\n' '{"event":"result","data":{"success":true,"title":"feat(pr): titre","body":"## Contexte\nOK"}}'
    ;;
  *"--action generate-pr"*)
    printf '%s\n' '{"success":true,"title":"feat(pr): titre simple","body":"## Contexte\nSimple"}'
    ;;
  *"--action create-pr"*)
    printf '%s\n' '{"success":true,"url":"https://github.com/org/repo/pull/42","draft":true,"message":"PR créée"}'
    ;;
  *)
    printf '%s\n' '{"success":false,"error":"action inconnue"}'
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
	fakeFail := writeFakePRPython(t, `printf '%s\n' '{"success":false,"error":"erreur backend simulée"}'`)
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
	fakeBad := writeFakePRPython(t, `printf '%s\n' 'not-json'`)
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

	// Cas code de sortie non nul (erreur de sous-processus Python)
	fakeExit := writeFakePRPython(t, `echo "crash python" >&2; exit 2`)
	t.Setenv("PYTHON_BIN", fakeExit)
	pcExit := bridge.NewPythonClient(".")

	if _, err := pcExit.ListPRBranches(); err == nil {
		t.Errorf("ListPRBranches() exit!=0 : erreur attendue")
	}
	if _, err := pcExit.GeneratePR("", ""); err == nil {
		t.Errorf("GeneratePR() exit!=0 : erreur attendue")
	}
	if _, err := pcExit.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "t", Body: "b"}); err == nil {
		t.Errorf("CreatePR() exit!=0 : erreur attendue")
	}
}

func TestBridgeAndDockerLogsHelpersCoverage(t *testing.T) {
	// MockClient + BridgeClient : RestartDockerOllama et GetDockerLogs (arrêté puis démarré)
	mc := bridge.NewMockClient(".")
	logsStopped, err := mc.GetDockerLogs(25)
	if err != nil || !logsStopped.Success || logsStopped.Running {
		t.Fatalf("MockClient.GetDockerLogs(stopped) = (%+v, %v)", logsStopped, err)
	}
	restarted, err := mc.RestartDockerOllama()
	if err != nil || !restarted.Success {
		t.Fatalf("MockClient.RestartDockerOllama() = (%+v, %v)", restarted, err)
	}
	logsRunning, err := mc.GetDockerLogs(25)
	if err != nil || !logsRunning.Success || !logsRunning.Running {
		t.Fatalf("MockClient.GetDockerLogs(running) = (%+v, %v)", logsRunning, err)
	}

	bc := bridge.NewBackendClient(".", true, true)
	if res, err := bc.RestartDockerOllama(); err != nil || !res.Success {
		t.Fatalf("BridgeClient.RestartDockerOllama() = (%+v, %v)", res, err)
	}
	if res, err := bc.GetDockerLogs(10); err != nil || !res.Success {
		t.Fatalf("BridgeClient.GetDockerLogs() = (%+v, %v)", res, err)
	}

	// PythonClient : docker-compose.yml absent, puis faux binaire docker (succès et échec)
	appNoCompose := t.TempDir()
	pcNoCompose := bridge.NewPythonClientWithAppRoot(appNoCompose, appNoCompose)
	noCompLogs, err := pcNoCompose.GetDockerLogs(0)
	if err != nil || noCompLogs.Success {
		t.Fatalf("GetDockerLogs sans docker-compose.yml = (%+v, %v)", noCompLogs, err)
	}

	appDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(appDir, "docker-compose.yml"), []byte("services:\n  ollama:\n    image: ollama/ollama\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	fakeDocker := filepath.Join(binDir, "docker")
	dockerScript := "#!/bin/sh\n" +
		"if [ \"$DOCKER_FAIL\" = \"1\" ]; then\n" +
		"  printf '%s\\n' 'docker error simulated' >&2\n" +
		"  exit 1\n" +
		"fi\n" +
		"printf '%s\\n' '2026-12-19T00:00:00Z Ollama server is ready'\n"
	if err := os.WriteFile(fakeDocker, []byte(dockerScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DOCKER_FAIL", "0")

	pc := bridge.NewPythonClientWithAppRoot(appDir, appDir)
	if res, err := pc.RestartDockerOllama(); err != nil || !res.Success {
		t.Fatalf("PythonClient.RestartDockerOllama() = (%+v, %v)", res, err)
	}
	if res, err := pc.StopDockerOllamaWithVolumes(true); err != nil || !res.Success {
		t.Fatalf("PythonClient.StopDockerOllamaWithVolumes(true) = (%+v, %v)", res, err)
	}
	if logs, err := pc.GetDockerLogs(0); err != nil || !logs.Success || logs.TailLines != 100 {
		t.Fatalf("PythonClient.GetDockerLogs(0) = (%+v, %v)", logs, err)
	}

	t.Setenv("DOCKER_FAIL", "1")
	if logs, err := pc.GetDockerLogs(15); err != nil || logs.Success {
		t.Fatalf("PythonClient.GetDockerLogs(fail) = (%+v, %v)", logs, err)
	}
}
