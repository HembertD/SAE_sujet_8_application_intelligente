package cli_test

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
)

// fakeViewClient implémente bridge.BackendClient pour tester exhaustivement les vues TUI.
type fakeViewClient struct {
	repoStatus        *models.RepoStatus
	statusErr         error
	diffResp          *models.DiffResponse
	diffErr           error
	stageRes          *models.ActionResult
	stageErr          error
	commitProp        *models.CommitProposal
	commitErr         error
	applyRes          *models.ActionResult
	applyErr          error
	pushRes           *models.ActionResult
	pushErr           error
	rnResp            *models.ReleaseNotesResponse
	rnErr             error
	commitsResp       *models.CommitsResponse
	commitsErr        error
	cfgResp           *models.ConfigResponse
	cfgErr            error
	saveCfgRes        *models.ActionResult
	saveCfgErr        error
	pingResp          *models.PingResponse
	pingErr           error
	saveMdErr         error
	isMock            bool
	isDockerLLM       bool
	dockerStatusQueue []*models.DockerStatusResponse
	dockerStatusErr   error
	startDockerRes    *models.ActionResult
	startDockerErr    error
	stopDockerRes     *models.ActionResult
	stopDockerErr     error

	// Compteurs d'appels et dernier contenu sauvegardé : permettent de vérifier
	// les effets réels des flux, pas seulement qu'aucun écran ne plante.
	stageAllCalls        int
	generateCommitCalls  int
	applyCommitCalls     int
	pushCalls            int
	getReleaseNotesCalls int
	saveConfigCalls      int
	saveMarkdownCalls    int
	startDockerCalls     int
	stopDockerCalls      int
	lastMarkdownPath     string
	lastMarkdownContent  string
	pingCalls            int
	cancelGenCalls       int
	lastSavedBaseURL     string
	lastSavedModel       string
	lastSavedTimeout     float64
	lastSavedDockerLLM   bool
	lastCommitMessage    string

	// Résolution des conflits (conflict_view_test.go)
	conflictList       *models.ConflictListResponse
	conflictListErr    error
	resolution         *models.ConflictResolution
	resolveErr         error
	applyConflictRes   *models.ActionResult
	applyConflictErr   error
	takeSideRes        *models.ActionResult
	takeSideErr        error
	abortRes           *models.ActionResult
	abortErr           error
	listConflictsCalls int
	resolveCalls       int
	applyConflictCalls int
	takeSideCalls      int
	abortCalls         int
	lastAppliedPath    string
	lastAppliedContent string
	lastSidePath       string
	lastSide           string

	// Intégration de branches (merge_view_test.go)
	branchesResp          *models.BranchListResponse
	branchesErr           error
	analysis              *models.IntegrationAnalysis
	analysisErr           error
	integrateRes          *models.IntegrationResult
	integrateErr          error
	continueRes           *models.IntegrationResult
	continueErr           error
	listBranchesCalls     int
	analyzeCalls          int
	integrateCalls        int
	continueCalls         int
	lastIntegrateTarget   string
	lastStrategy          string
	publishReviewCalls    int
	publishReviewErr      error
	publishReviewResult   *models.ActionResult
	prReviewOptions       models.PRReviewOptions
	prReviewGenerateCalls int
	prReviewTargets       *models.ReviewTargetsResponse
	prReviewTargetsErr    error
	prReviewResult        *models.PRReviewResult
	prReviewErr           error
}

func (f *fakeViewClient) GetRepoStatus() (*models.RepoStatus, error) {
	return f.repoStatus, f.statusErr
}
func (f *fakeViewClient) GetDiff() (*models.DiffResponse, error) { return f.diffResp, f.diffErr }
func (f *fakeViewClient) StageAll() (*models.ActionResult, error) {
	f.stageAllCalls++
	if f.stageRes == nil && f.stageErr == nil {
		return &models.ActionResult{Success: true, Message: "staged"}, nil
	}
	return f.stageRes, f.stageErr
}
func (f *fakeViewClient) GenerateCommit(feedback string) (*models.CommitProposal, error) {
	f.generateCommitCalls++
	return f.commitProp, f.commitErr
}
func (f *fakeViewClient) GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{Phase: "generating"})
	}
	return f.GenerateCommit(feedback)
}
func (f *fakeViewClient) ApplyCommit(message string) (*models.ActionResult, error) {
	f.applyCommitCalls++
	f.lastCommitMessage = message
	return f.applyRes, f.applyErr
}
func (f *fakeViewClient) ListConflicts() (*models.ConflictListResponse, error) {
	f.listConflictsCalls++
	return f.conflictList, f.conflictListErr
}
func (f *fakeViewClient) ResolveConflict(filePath string) (*models.ConflictResolution, error) {
	return f.ResolveConflictWithProgress(filePath, nil)
}
func (f *fakeViewClient) ResolveConflictWithProgress(filePath string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	f.resolveCalls++
	if onProgress != nil {
		onProgress(models.GenerationProgress{Phase: "generating", Detail: "Section 1/1"})
	}
	return f.resolution, f.resolveErr
}
func (f *fakeViewClient) ApplyConflict(filePath, resolvedContent string) (*models.ActionResult, error) {
	f.applyConflictCalls++
	f.lastAppliedPath = filePath
	f.lastAppliedContent = resolvedContent
	return f.applyConflictRes, f.applyConflictErr
}
func (f *fakeViewClient) TakeSide(filePath, side string) (*models.ActionResult, error) {
	f.takeSideCalls++
	f.lastSidePath = filePath
	f.lastSide = side
	return f.takeSideRes, f.takeSideErr
}
func (f *fakeViewClient) AbortOperation() (*models.ActionResult, error) {
	f.abortCalls++
	return f.abortRes, f.abortErr
}
func (f *fakeViewClient) Push() (*models.ActionResult, error) {
	f.pushCalls++
	return f.pushRes, f.pushErr
}
func (f *fakeViewClient) GetReleaseNotes(fromTag, toTag string) (*models.ReleaseNotesResponse, error) {
	f.getReleaseNotesCalls++
	return f.rnResp, f.rnErr
}
func (f *fakeViewClient) GetReleaseNotesWithProgress(fromTag, toTag string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{Phase: "generating"})
	}
	return f.GetReleaseNotes(fromTag, toTag)
}
func (f *fakeViewClient) GetRecentCommits(limit int) (*models.CommitsResponse, error) {
	return f.commitsResp, f.commitsErr
}
func (f *fakeViewClient) GetConfig() (*models.ConfigResponse, error) { return f.cfgResp, f.cfgErr }
func (f *fakeViewClient) SaveConfig(baseURL, model string, timeout float64, mockInterface bool, mockAI ...bool) (*models.ActionResult, error) {
	f.saveConfigCalls++
	return f.saveCfgRes, f.saveCfgErr
}
func (f *fakeViewClient) SaveConfigWithDockerLLM(baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAI ...bool) (*models.ActionResult, error) {
	f.saveConfigCalls++
	f.lastSavedBaseURL = baseURL
	f.lastSavedModel = model
	f.lastSavedTimeout = timeout
	f.lastSavedDockerLLM = dockerLLM
	return f.saveCfgRes, f.saveCfgErr
}
func (f *fakeViewClient) PingOllama() (*models.PingResponse, error) {
	f.pingCalls++
	return f.pingResp, f.pingErr
}
func (f *fakeViewClient) SaveMarkdownFile(relPath, content string) error {
	f.saveMarkdownCalls++
	f.lastMarkdownPath = relPath
	f.lastMarkdownContent = content
	return f.saveMdErr
}
func (f *fakeViewClient) IsMock() bool      { return f.isMock }
func (f *fakeViewClient) IsDockerLLM() bool { return f.isDockerLLM }
func (f *fakeViewClient) CancelGeneration() bool {
	f.cancelGenCalls++
	return true
}
func (f *fakeViewClient) DockerOllamaStatus() (*models.DockerStatusResponse, error) {
	if len(f.dockerStatusQueue) > 0 {
		next := f.dockerStatusQueue[0]
		if len(f.dockerStatusQueue) > 1 {
			f.dockerStatusQueue = f.dockerStatusQueue[1:]
		}
		return next, f.dockerStatusErr
	}
	return &models.DockerStatusResponse{Success: true, Running: false}, f.dockerStatusErr
}
func (f *fakeViewClient) StartDockerOllama() (*models.ActionResult, error) {
	f.startDockerCalls++
	return f.startDockerRes, f.startDockerErr
}
func (f *fakeViewClient) StopDockerOllama() (*models.ActionResult, error) {
	f.stopDockerCalls++
	return f.stopDockerRes, f.stopDockerErr
}
func (f *fakeViewClient) StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error) {
	return f.StopDockerOllama()
}

func (f *fakeViewClient) GetDockerLogs(tailLines int) (*models.DockerLogsResponse, error) {
	return &models.DockerLogsResponse{Success: true}, nil
}

func (f *fakeViewClient) ListBranches() (*models.BranchListResponse, error) {
	f.listBranchesCalls++
	return f.branchesResp, f.branchesErr
}

func (f *fakeViewClient) AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error) {
	f.analyzeCalls++
	return f.analysis, f.analysisErr
}

func (f *fakeViewClient) Integrate(target, strategy string) (*models.IntegrationResult, error) {
	f.integrateCalls++
	f.lastIntegrateTarget, f.lastStrategy = target, strategy
	return f.integrateRes, f.integrateErr
}

func (f *fakeViewClient) RestartDockerOllama() (*models.ActionResult, error) {
	return &models.ActionResult{Success: true}, nil
}

func (f *fakeViewClient) ContinueRebase() (*models.IntegrationResult, error) {
	f.continueCalls++
	return f.continueRes, f.continueErr
}

func (f *fakeViewClient) ListReviewTargets() (*models.ReviewTargetsResponse, error) {
	if f.prReviewTargetsErr != nil {
		return nil, f.prReviewTargetsErr
	}
	if f.prReviewTargets != nil {
		return f.prReviewTargets, nil
	}
	return &models.ReviewTargetsResponse{
		Success:         true,
		PRs:             []models.ReviewTargetPR{{Number: 1, Title: "Test", BaseRef: "dev", HeadRef: "feat/test"}},
		CurrentBranch:   "feat/test",
		RecommendedBase: "dev",
	}, nil
}

func (f *fakeViewClient) GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error) {
	return f.GeneratePRReviewWithProgress(opts, nil)
}

func (f *fakeViewClient) GeneratePRReviewWithProgress(opts models.PRReviewOptions, onProgress func(models.GenerationProgress)) (*models.PRReviewResult, error) {
	f.prReviewGenerateCalls++
	f.prReviewOptions = opts
	if onProgress != nil {
		onProgress(models.GenerationProgress{Event: "progress", Phase: "prompt"})
	}
	if f.prReviewErr != nil {
		return nil, f.prReviewErr
	}
	if f.prReviewResult != nil {
		return f.prReviewResult, nil
	}
	return &models.PRReviewResult{
		Success: true, BaseRef: opts.BaseRef, HeadRef: opts.HeadRef, PRNumber: opts.PRNumber,
		Verdict: "comment", Markdown: "# Review\n\nTest",
	}, nil
}

func (f *fakeViewClient) PublishPRReview(prNumber int, verdict, body string) (*models.ActionResult, error) {
	f.publishReviewCalls++
	if f.publishReviewErr != nil {
		return nil, f.publishReviewErr
	}
	if f.publishReviewResult != nil {
		return f.publishReviewResult, nil
	}
	return &models.ActionResult{Success: true, Message: "review publiée"}, nil
}

func (f *fakeViewClient) GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error) {
	return &models.SprintReportResponse{
		Success:      true,
		SprintNumber: sprintNumber,
		Since:        since,
		Until:        until,
		Markdown:     "# Sprint #1\n\nMock sprint report",
		CommitCount:  0,
	}, nil
}

func (f *fakeViewClient) GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error) {
	return f.GetSprintReportSync(sprintNumber, since, until)
}

// withNullStdout redirige stdout vers /dev/null pendant les tests de rendu TUI.
func withNullStdout(t *testing.T, fn func()) {
	t.Helper()
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		fn()
		return
	}
	defer devNull.Close()
	orig := os.Stdout
	os.Stdout = devNull
	defer func() { os.Stdout = orig }()
	fn()
}

// captureStdout exécute fn en redirigeant stdout vers un fichier temporaire et
// renvoie le texte affiché, afin de vérifier les messages destinés à l'utilisateur.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	tmp, err := os.CreateTemp(t.TempDir(), "stdout-*.txt")
	if err != nil {
		t.Fatalf("création du fichier de capture stdout : %v", err)
	}
	defer tmp.Close()
	orig := os.Stdout
	os.Stdout = tmp
	defer func() { os.Stdout = orig }()
	fn()
	os.Stdout = orig
	data, err := os.ReadFile(tmp.Name())
	if err != nil {
		t.Fatalf("lecture de la capture stdout : %v", err)
	}
	return string(data)
}

func TestUIHelpersAndFormatting(t *testing.T) {
	withNullStdout(t, func() {
		if got := ui.PadLeft("ab", 5); got != "   ab" {
			t.Errorf("PadLeft = %q", got)
		}
		if got := ui.PadLeft("abcdef", 3); got != "abcdef" {
			t.Errorf("PadLeft sans troncature = %q", got)
		}
		if got := ui.PadCenter("abcdef", 3); got != "abcdef" {
			t.Errorf("PadCenter sans troncature = %q", got)
		}
		if !strings.Contains(ui.Rgb(10, 20, 30, "hi"), "hi") {
			t.Errorf("Rgb invalide")
		}
		if !strings.Contains(ui.NeonGradient("hi", 0.5), "h") {
			t.Errorf("NeonGradient invalide")
		}

		ui.PrintBanner(nil)
		ui.PrintBanner(&models.RepoStatus{IsGitRepo: true, RepoPath: "/repo", Branch: "main", StagedCount: 0, UnstagedCount: 2})
		ui.PrintCard("", []string{"ligne"}, 10, "")
		ui.PrintDiffTable(nil, 72)
		ui.PrintDiffTable([]models.DiffFile{
			{Path: "a.go", Status: "A", Added: 1},
			{Path: "d.go", Status: "D", Removed: 2},
			{Path: "m.go", Status: "M", Added: 3, Removed: 1, HasSecretsMasked: true},
			{Path: "img.png", Status: "R", Binary: true},
		}, 72)
		ui.PrintCommitCard("", "", "", "corps\nsuite", 72)
		ui.PrintCommitCard("erreur", "core", "échec", "", 72)
		ui.PrintErrorCard("", "Un message très long pour tester le découpage multi-lignes de wrapText dans PrintErrorCard.", "Un conseil très long qui dépasse aussi la largeur maximale de la carte.")
		ui.PrintSuccess("ok")
		ui.PrintWarning("warn")
		ui.PrintInfo("info")

		sp := ui.NewSpinner("Départ")
		sp.Start()
		sp.Start() // double Start ignoré proprement
		sp.UpdateLabel("Mise à jour")
		sp.Stop("Terminé")
		sp.Stop("") // double Stop ignoré proprement

		// SelectCommit sur liste vide et repli non-TTY avec index hors bornes
		if _, cancelled, err := ui.SelectCommit(nil, "Vide", 0); !cancelled || err == nil {
			t.Errorf("SelectCommit vide devrait échouer")
		}
		items := []models.CommitItem{{Sha: "abc1234", Message: "init"}}
		if item, cancelled, err := ui.SelectCommit(items, "Départ", -5); err != nil || cancelled || item.Sha != "abc1234" {
			t.Errorf("SelectCommit index négatif : %+v, %v, %v", item, cancelled, err)
		}
		if item, cancelled, err := ui.SelectCommit(items, "Départ", 99); err != nil || cancelled || item.Sha != "abc1234" {
			t.Errorf("SelectCommit index > len : %+v, %v, %v", item, cancelled, err)
		}

		// Notifications avec titres personnalisés et valeurs par défaut d'échec
		ui.SetNotificationsEnabled(true)
		ui.SetNotifySender(func(title, message string, appIcon any) error { return nil })
		defer ui.ResetNotifySender()
		ui.NotifySuccess("ok", "Titre")
		ui.NotifyError("err", "Titre")
		ui.NotifyWarning("warn", "Titre")
		ui.NotifyInfo("info", "Titre")
		ui.NotifyCommitGenerated(false)
		ui.NotifyReleaseNotesGenerated(false)
	})
}

func TestViewsMenuCommitAndReleaseNotesFlows(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	var (
		fcFlow      *fakeViewClient
		fcApplyErr  *fakeViewClient
		fcPushErr   *fakeViewClient
		fcRNSaveErr *fakeViewClient
	)
	output := captureStdout(t, func() {
		// 1. ShowMainMenu avec MockInterface + MockAI + EOF
		fcMenu := &fakeViewClient{
			isMock:  true,
			cfgResp: &models.ConfigResponse{MockInterface: true, MockAI: true},
		}
		if got := views.ShowMainMenu(bufio.NewReader(strings.NewReader("")), fcMenu, nil); got != "q" {
			t.Errorf("ShowMainMenu EOF = %q, attendu 'q'", got)
		}

		// 2. ShowCommitFlow : erreur GetDiff
		fcDiffErr := &fakeViewClient{diffErr: errors.New("diff broken")}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("\n")), fcDiffErr, nil)

		// 3. ShowCommitFlow : aucun staged -> refus 'n', puis erreur StageAll
		fcEmpty := &fakeViewClient{diffResp: &models.DiffResponse{Files: nil}}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("n\n\n")), fcEmpty, nil)
		fcEmptyStageErr := &fakeViewClient{diffResp: &models.DiffResponse{Files: nil}, stageErr: errors.New("stage fail")}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("o\n\n")), fcEmptyStageErr, nil)

		// 4. ShowCommitFlow : erreur GenerateCommit -> V refusé -> choix invalide -> R vide -> T invalide + A -> M (champs vides) -> V (ApplyCommit err) -> V (ApplyCommit ok + Push err)
		fcFlow = &fakeViewClient{
			diffResp:  &models.DiffResponse{Files: []models.DiffFile{{Path: "a.go", Status: "M", Added: 1}}},
			commitErr: errors.New("llm down"),
		}
		// Err gen -> 'V' (refusé) -> 'X' (invalide) -> 'M' (édite avec champs vides -> reste erreur) -> 'A' (annule)
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("V\nX\nM\n\n\n\n\nA\n\n")), fcFlow, nil)

		// Err gen -> 'R' vide -> 'T' invalide puis 'A' -> 'A' annule
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("R\n\nT\ninvalid\nA\nA\n\n")), fcFlow, nil)

		// Gen ok -> V avec ApplyCommit err
		fcApplyErr = &fakeViewClient{
			diffResp:   &models.DiffResponse{Files: []models.DiffFile{{Path: "a.go", Status: "M", Added: 1}}},
			commitProp: &models.CommitProposal{Success: true, Type: "feat", Subject: "ok"},
			applyErr:   errors.New("commit failed"),
		}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("V\n\n")), fcApplyErr, nil)

		// Gen ok -> V + Push oui + Push err
		fcPushErr = &fakeViewClient{
			diffResp:   &models.DiffResponse{Files: []models.DiffFile{{Path: "a.go", Status: "M", Added: 1}}},
			commitProp: &models.CommitProposal{Success: true, Type: "feat", Subject: "ok"},
			applyRes:   &models.ActionResult{Success: true, Sha: "abc1234"},
			pushErr:    errors.New("no remote"),
		}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("V\no\n\n")), fcPushErr, nil)

		// 5. ShowReleaseNotesFlow : erreur commits -> erreur GetReleaseNotes -> S refusé -> invalide -> R
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("\n")), &fakeViewClient{commitsErr: errors.New("no git")}, nil)
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("\n")), &fakeViewClient{commitsResp: &models.CommitsResponse{Success: true}}, nil)

		fcRNErr := &fakeViewClient{
			commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "111", Message: "m"}}},
			rnErr:       errors.New("rn failed"),
		}
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("S\nZ\nR\n")), fcRNErr, nil)

		fcRNSaveErr = &fakeViewClient{
			commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "111", Message: "m"}}},
			rnResp:      &models.ReleaseNotesResponse{Success: true, Markdown: "# Notes"},
			saveMdErr:   errors.New("disk full"),
		}
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("Z\nS\n\n")), fcRNSaveErr, nil)
	})

	for _, expected := range []string{
		"Échec de récupération du diff",
		"Opération annulée. Indexez d'abord vos fichiers",
		"Erreur lors de l'indexation",
		"Opération abandonnée. Aucun commit n'a été créé.",
		"Échec du Commit",
		"Échec du Push",
		"Historique Git Inaccessible",
		"Aucun commit trouvé",
		"Erreur de Génération des Release Notes",
		"rn failed",
		"Échec d'Enregistrement",
		"disk full",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("sortie TUI sans %q :\n%s", expected, output)
		}
	}
	if fcFlow.applyCommitCalls != 0 {
		t.Errorf("ApplyCommit ne doit pas être appelé après une annulation, appelé %d fois", fcFlow.applyCommitCalls)
	}
	if fcApplyErr.applyCommitCalls != 1 {
		t.Errorf("ApplyCommit attendu une fois sur échec de commit, appelé %d fois", fcApplyErr.applyCommitCalls)
	}
	if fcPushErr.pushCalls != 1 {
		t.Errorf("Push attendu une fois après confirmation, appelé %d fois", fcPushErr.pushCalls)
	}
	if fcRNSaveErr.saveMarkdownCalls != 1 {
		t.Errorf("SaveMarkdownFile attendu une fois, appelé %d fois", fcRNSaveErr.saveMarkdownCalls)
	}
}

func TestViewsConfigFlowAndDockerToggle(t *testing.T) {
	t.Setenv("GITELLIGENCE_APP_ROOT", t.TempDir())
	t.Setenv("PYTHON_BIN", os.Getenv("PYTHON_BIN"))
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	var (
		fcCfg             *fakeViewClient
		fcCfgStart        *fakeViewClient
		fcToggleStop      *fakeViewClient
		fcToggleDisable   *fakeViewClient
		fcToggleStartFail *fakeViewClient
		fcToggleStopFail  *fakeViewClient
	)
	output := captureStdout(t, func() {
		// 1. GetConfig erreur
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("\n")), &fakeViewClient{cfgErr: errors.New("cfg err")}, nil, true)

		// 2. Docker status erreur + Ping erreur + choix inconnu + [M] candidat python invalide + Docker start/stop
		tmpBinDir := t.TempDir()
		activatePath := filepath.Join(tmpBinDir, "activate")
		if err := os.WriteFile(activatePath, []byte{}, 0644); err != nil {
			t.Fatal(err)
		}
		pythonPath := filepath.Join(tmpBinDir, "python")
		if runtime.GOOS == "windows" {
			pythonPath += ".exe"
		}
		writeFakePython(t, pythonPath, `{"executable":"/p","version":"3.12","missing_deps":["git"],"success":false}`, 0)

		fcCfg = &fakeViewClient{
			cfgResp: &models.ConfigResponse{
				OllamaBaseURL: "http://localhost:11434",
				OllamaModel:   "gemma4:26b",
				TimeoutS:      30,
				DockerLLM:     true,
				MockInterface: false,
				MockAI:        true,
				PythonBin:     "/usr/bin/python3",
			},
			dockerStatusErr: errors.New("docker down"),
			pingErr:         errors.New("ping timeout"),
			saveCfgRes:      &models.ActionResult{Success: true, Message: "saved"},
			startDockerErr:  errors.New("start failed"),
			stopDockerErr:   errors.New("stop failed"),
		}
		// T (ping err) -> X (inconnu) -> D (toggle docker down, status unknown -> save ok) -> R
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("T\n\nX\n\nD\no\n\nR\n")), fcCfg, nil, true)

		// M : modifie URL/Model/Timeout/Notif/Python(activate rejeté car git manquant)/MockInt/MockAI/DockerLLM=true -> startDocker (err) -> R
		fcCfgStart = &fakeViewClient{
			cfgResp: &models.ConfigResponse{
				OllamaBaseURL: "http://localhost:11434",
				OllamaModel:   "gemma4:26b",
				TimeoutS:      30,
				DockerLLM:     false,
			},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
			saveCfgRes:        &models.ActionResult{Success: true, Message: "saved"},
			startDockerRes:    &models.ActionResult{Success: true, Message: "started"},
		}
		inputM := strings.Join([]string{
			"M",
			"http://127.0.0.1:11434",
			"mistral:latest",
			"60",
			"false",
			activatePath, // rejeté proprement
			"true",
			"false",
			"true", // DockerLLM = true
			"o",    // démarrer conteneur maintenant
			"",
			"R",
		}, "\n") + "\n"
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader(inputM)), fcCfgStart, nil, true)

		// D : toggleDockerLLM (DockerLLM=false -> activer : start ok puis conteneur s'arrête aussitôt)
		fcToggleStop = &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: false, OllamaModel: "gemma4:26b"},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}, {Success: true, Running: false}},
			startDockerRes:    &models.ActionResult{Success: true, Message: "up"},
			saveCfgRes:        &models.ActionResult{Success: true, Message: "saved"},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), fcToggleStop, nil, false)

		// D : désactiver DockerLLM (Running=true -> stop ok -> save fail)
		fcToggleDisable = &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: true, OllamaModel: "gemma4:26b"},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
			stopDockerRes:     &models.ActionResult{Success: true, Message: "stopped"},
			saveCfgErr:        errors.New("write .env failed"),
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), fcToggleDisable, nil, false)

		// D : activer Docker alors que Docker est indisponible -> printDockerUnavailable
		fcToggleUnavail := &fakeViewClient{
			cfgResp:         &models.ConfigResponse{DockerLLM: false, OllamaModel: "gemma4:26b"},
			dockerStatusErr: errors.New("docker daemon stopped"),
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), fcToggleUnavail, nil, false)

		// D : activer Docker mais StartDockerOllama retourne Success=false -> dockerErrorDetail
		fcToggleStartFail = &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: false, OllamaModel: "gemma4:26b"},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
			startDockerRes:    &models.ActionResult{Success: false, Error: "pull failed"},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), fcToggleStartFail, nil, false)

		// D : désactiver Docker mais StopDockerOllama échoue
		fcToggleStopFail = &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: true, OllamaModel: "gemma4:26b"},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
			stopDockerRes:     &models.ActionResult{Success: false, Error: "stop refused"},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), fcToggleStopFail, nil, false)

		// ReadChoice avec prompt multi-ligne et appuis Entrée vides avant choix
		rcChoice, rcErr := views.ReadChoice(bufio.NewReader(strings.NewReader("\n\nV\n")), "Ligne 1\n  Choix : ")
		if rcErr != nil || rcChoice != "V" {
			t.Errorf("ReadChoice = (%q, %v), attendu ('V', nil)", rcChoice, rcErr)
		}
	})

	for _, expected := range []string{
		"Configuration Inaccessible",
		"cfg err",
		"Diagnostic Connexion Ollama",
		"ping timeout",
		"Choix non reconnu.",
		"Modification Python Refusée",
		"Docker Indisponible",
		"docker daemon stopped",
		"pull failed",
		"stop refused",
		"Sauvegarde Impossible",
		"write .env failed",
		"Conteneur Arrêté",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("sortie TUI sans %q :\n%s", expected, output)
		}
	}
	if fcCfg.saveConfigCalls != 1 {
		t.Errorf("SaveConfig attendu une fois pour le toggle Docker, appelé %d fois", fcCfg.saveConfigCalls)
	}
	if fcCfgStart.saveConfigCalls != 1 || fcCfgStart.startDockerCalls != 1 {
		t.Errorf("[M] Docker attendu 1 sauvegarde et 1 démarrage, obtenu %d/%d", fcCfgStart.saveConfigCalls, fcCfgStart.startDockerCalls)
	}
	if fcToggleStop.startDockerCalls != 1 {
		t.Errorf("StartDockerOllama attendu une fois, appelé %d fois", fcToggleStop.startDockerCalls)
	}
	if fcToggleDisable.stopDockerCalls != 1 {
		t.Errorf("StopDockerOllama attendu une fois, appelé %d fois", fcToggleDisable.stopDockerCalls)
	}
	if fcToggleStartFail.startDockerCalls != 1 {
		t.Errorf("StartDockerOllama en échec attendu une fois, appelé %d fois", fcToggleStartFail.startDockerCalls)
	}
	if fcToggleStopFail.stopDockerCalls != 1 {
		t.Errorf("StopDockerOllama en échec attendu une fois, appelé %d fois", fcToggleStopFail.stopDockerCalls)
	}
}

func TestViewsSecondaryScenariosFullPaths(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	var (
		fcCommitFull     *fakeViewClient
		fcFixValid       *fakeViewClient
		fcRNSuccess      *fakeViewClient
		fcConfigSaveStop *fakeViewClient
		fcSaveFail       *fakeViewClient
		fcStopDockerErrM *fakeViewClient
	)
	output := captureStdout(t, func() {
		// 1. ShowCommitFlow : aucun staged -> 'o' -> StageAll OK -> GenerateCommit OK -> T ("2" + commentaire) -> M (avec body) -> V -> Push 'n'
		fcCommitFull = &fakeViewClient{
			diffResp:   &models.DiffResponse{Files: nil}, // déclenche StageAll, puis ci-dessous on met 1 fichier via un second flux
			stageRes:   &models.ActionResult{Success: true, Message: "staged"},
			commitProp: &models.CommitProposal{Success: true, Type: "feat", Scope: "cli", Subject: "ajout", Body: "détail"},
			applyRes:   &models.ActionResult{Success: true, Sha: "deadbeef"},
		}
		// Aucun staged -> StageAll ok -> V -> Push 'n'
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("o\nV\nn\n\n")), fcCommitFull, nil)

		// GenerateCommit retourne Type="erreur" + Subject="aucune réponse" -> M (garde erreur ou corrige avec Type/Scope/Subject/Body) -> T ("2" + comment) -> EOF
		fcErrProp := &fakeViewClient{
			diffResp: &models.DiffResponse{Files: []models.DiffFile{{Path: "b.go", Status: "A", Added: 2}}},
			commitProp: &models.CommitProposal{
				Success: false,
				Type:    "erreur",
				Scope:   "",
				Subject: "erreur serveur",
				Error:   "timeout",
			},
		}
		// T (invalide puis "2" + commentaire) -> EOF au prompt principal
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("T\n2\najoute detail\n")), fcErrProp, nil)
		// T puis EOF immédiat pendant promptForcedType
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("T\n")), fcErrProp, nil)
		// M sur proposition Type="erreur" : remplit Type="fix", Scope="ui", Subject="corrige bug", Body="ligne 1\nligne 2", puis R non vide ("plus court") puis V + apply ok + n
		fcFixValid = &fakeViewClient{
			diffResp:   &models.DiffResponse{Files: []models.DiffFile{{Path: "b.go", Status: "M", Added: 3}}},
			commitProp: &models.CommitProposal{Success: false, Type: "erreur", Subject: "aucune réponse"},
			applyRes:   &models.ActionResult{Success: true, Sha: "cafe123"},
		}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("M\n\nui\ncorrige bug\ndescription corps\nV\nn\n\n")), fcFixValid, nil)

		// 2. ShowReleaseNotesFlow : commits avec Tags + SaveMarkdownFile OK + EOF sur choix
		fcRNSuccess = &fakeViewClient{
			commitsResp: &models.CommitsResponse{
				Success: true,
				Commits: []models.CommitItem{
					{Sha: "222", Message: "feat: two", Tag: "v2.0.0"},
					{Sha: "111", Message: "feat: one", Tag: "v1.0.0"},
				},
			},
			rnResp: &models.ReleaseNotesResponse{Success: true, Markdown: "## Nouveautés\n- feat: two"},
		}
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("S\n\n")), fcRNSuccess, nil)
		// EOF sur le menu [S/R]
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("")), fcRNSuccess, nil)

		// 3. ShowConfigFlow : [P] (échec puis succès .venv puis app_load_error), [T] succès avec modèles, [M] auto .venv + arrêt Docker, EOF
		appRoot := t.TempDir()
		t.Setenv("GITELLIGENCE_APP_ROOT", appRoot)
		t.Setenv("PYTHON_BIN", "")

		// [P] sans .venv -> échec VerifyPythonEnvironment, [T] succès avec modèles, puis EOF
		fcPingOK := &fakeViewClient{
			cfgResp: &models.ConfigResponse{
				OllamaBaseURL:       "http://localhost:11434",
				OllamaModel:         "gemma4:26b",
				TimeoutS:            30,
				DockerLLM:           true,
				EnableNotifications: true,
				ResolvedPythonBin:   filepath.Join(appRoot, ".venv", "bin", "python"),
			},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
			pingResp:          &models.PingResponse{Reachable: true, LatencyMs: 12, InstalledModels: []string{"gemma4:26b", "llama3"}},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("P\n\nT\n\n")), fcPingOK, nil, false)

		// [P] avec faux .venv valide, [M] python="auto" effaçant PythonBin, saveCfg OK, DockerLLM=false -> stopDocker="o" (succès) -> R
		venvBin := filepath.Join(appRoot, ".venv", "bin")
		venvPy := filepath.Join(venvBin, "python")
		if runtime.GOOS == "windows" {
			venvBin = filepath.Join(appRoot, ".venv", "Scripts")
			venvPy = filepath.Join(venvBin, "python.exe")
		}
		if err := os.MkdirAll(venvBin, 0755); err != nil {
			t.Fatal(err)
		}
		writeFakePython(t, venvPy, `{"executable":"/venv/py","version":"3.14","missing_deps":[],"app_load_error":"","success":true}`, 0)

		fcConfigSaveStop = &fakeViewClient{
			cfgResp: &models.ConfigResponse{
				OllamaBaseURL: "http://localhost:11434",
				OllamaModel:   "gemma4:26b",
				TimeoutS:      30,
				DockerLLM:     false,
				PythonBin:     "/ancien/python",
			},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
			saveCfgRes:        &models.ActionResult{Success: true, Message: "saved"},
			stopDockerRes:     &models.ActionResult{Success: true, Message: "stopped"},
		}
		inputMStop := strings.Join([]string{
			"P", "",
			"M",
			"", "", "", "", // garde URL/model/timeout/notif
			"auto", // remet PythonBin à ""
			"false",
			"o", // arrêter conteneur si actif -> succès
			"",
			"R",
		}, "\n") + "\n"
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader(inputMStop)), fcConfigSaveStop, nil, false)

		// [P] avec app_load_error, et [M] saveCfgErr + custom python valide accepté
		customPy := filepath.Join(appRoot, "custom_py")
		if runtime.GOOS == "windows" {
			customPy += ".exe"
		}
		writeFakePython(t, customPy, `{"executable":"/custom/py","version":"3.14","missing_deps":[],"app_load_error":"import fail","success":false}`, 0)
		_ = os.WriteFile(filepath.Join(appRoot, ".env"), []byte("PYTHON_BIN="+customPy+"\n"), 0644)

		validCustomPy := filepath.Join(appRoot, "valid_custom_py")
		if runtime.GOOS == "windows" {
			validCustomPy += ".exe"
		}
		writeFakePython(t, validCustomPy, `{"executable":"/valid/py","version":"3.14","missing_deps":[],"app_load_error":"","success":true}`, 0)

		fcSaveFail = &fakeViewClient{
			cfgResp:           &models.ConfigResponse{OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b", TimeoutS: 30, DockerLLM: true},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
			saveCfgErr:        errors.New("permission denied"),
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("P\n\nM\n\n\n\n\n"+validCustomPy+"\n\n\nR\n")), fcSaveFail, nil, false)

		// [M] DockerLLM=false + arrêt Docker en erreur (stopDockerErr)
		fcStopDockerErrM = &fakeViewClient{
			cfgResp:       &models.ConfigResponse{OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b", TimeoutS: 30, DockerLLM: false},
			saveCfgRes:    &models.ActionResult{Success: true, Message: "saved"},
			stopDockerErr: errors.New("docker stop err"),
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("M\n\n\n\n\n\nfalse\no\n\nR\n")), fcStopDockerErrM, nil, false)

		// ui.PrintCard largeur étroite et mot très long
		ui.PrintCard("Titre", []string{"motextremementlongquinapasdespacedutout", "texte normal avec espaces"}, 18, ui.Cyan)
		ui.PrintCard("Titre", []string{"abc"}, 8, ui.Cyan)
	})

	for _, expected := range []string{
		"Commit créé avec succès",
		"Release notes enregistrées dans",
		"Environnement Python opérationnel",
		"Sauvegarde Impossible",
		"docker stop err",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("sortie TUI sans %q :\n%s", expected, output)
		}
	}
	if fcCommitFull.applyCommitCalls != 1 || fcCommitFull.pushCalls != 0 {
		t.Errorf("parcours commit complet attendu 1 ApplyCommit et 0 Push, obtenu %d/%d", fcCommitFull.applyCommitCalls, fcCommitFull.pushCalls)
	}
	if fcFixValid.applyCommitCalls != 1 {
		t.Errorf("ApplyCommit attendu une fois après édition manuelle, appelé %d fois", fcFixValid.applyCommitCalls)
	}
	if fcRNSuccess.saveMarkdownCalls != 1 {
		t.Errorf("SaveMarkdownFile attendu une fois, appelé %d fois", fcRNSuccess.saveMarkdownCalls)
	}
	if fcConfigSaveStop.saveConfigCalls != 1 {
		t.Errorf("SaveConfig attendu une fois pour la configuration auto, appelé %d fois", fcConfigSaveStop.saveConfigCalls)
	}
	if fcSaveFail.saveConfigCalls != 1 {
		t.Errorf("SaveConfig en échec attendu une fois, appelé %d fois", fcSaveFail.saveConfigCalls)
	}
	if fcStopDockerErrM.stopDockerCalls != 1 {
		t.Errorf("StopDockerOllama attendu une fois, appelé %d fois", fcStopDockerErrM.stopDockerCalls)
	}
}

func TestViewsErrorDetailsAndRemainingBranches(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	var (
		fcCommitTimeout *fakeViewClient
		fcCfg1          *fakeViewClient
		fcCfg2          *fakeViewClient
		fcStartResErr   *fakeViewClient
	)
	output := captureStdout(t, func() {
		// 1. ShowCommitFlow : GenerateCommit retourne Success=false sans Error (timeout) -> R avec consigne non vide -> M avec Type vide -> A
		fcCommitTimeout = &fakeViewClient{
			diffResp:   &models.DiffResponse{Files: []models.DiffFile{{Path: "c.go", Status: "M", Added: 1}}},
			commitProp: &models.CommitProposal{Success: false},
		}
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("R\nsois plus précis\nM\nfeat\n\n\n\nA\n\n")), fcCommitTimeout, nil)

		// 2. ShowReleaseNotesFlow : Commits Success=false+Error, puis GetReleaseNotes (nil, nil), puis Error != ""
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("\n")), &fakeViewClient{
			commitsResp: &models.CommitsResponse{Success: false, Error: "git log fail"},
		}, nil)
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("R\n")), &fakeViewClient{
			commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "a1", Message: "init"}}},
			rnResp:      &models.ReleaseNotesResponse{Success: false},
		}, nil)
		views.ShowReleaseNotesFlow(bufio.NewReader(strings.NewReader("R\n")), &fakeViewClient{
			commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "a1", Message: "init"}}},
			rnResp:      &models.ReleaseNotesResponse{Success: false, Error: "model 404"},
		}, nil)

		// 3. ShowConfigFlow : [P] missing_deps, [M] app_load_error + saveCfgRes(false/nil) + startDockerRes(false), [T] ping(nil/error), [D] dockerErrorDetail + printDockerUnavailable
		appRoot := t.TempDir()
		t.Setenv("GITELLIGENCE_APP_ROOT", appRoot)
		t.Setenv("PYTHON_BIN", "")

		pyMissing := filepath.Join(appRoot, "py_missing")
		if runtime.GOOS == "windows" {
			pyMissing += ".exe"
		}
		writeFakePython(t, pyMissing, `{"executable":"/p","version":"3.14","missing_deps":["yaml"],"app_load_error":"","success":false}`, 0)
		pyAppErr := filepath.Join(appRoot, "py_apperr")
		if runtime.GOOS == "windows" {
			pyAppErr += ".exe"
		}
		writeFakePython(t, pyAppErr, `{"executable":"/p","version":"3.14","missing_deps":[],"app_load_error":"import boom","success":false}`, 0)
		_ = os.WriteFile(filepath.Join(appRoot, ".env"), []byte("PYTHON_BIN="+pyMissing+"\n"), 0644)

		// [P] missing_deps, [T] ping nil, [M] pyAppErr refusé + saveCfgRes(false, Error="disk full") -> R
		fcCfg1 = &fakeViewClient{
			cfgResp:           &models.ConfigResponse{OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b", TimeoutS: 30},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: false, Error: "compose missing"}},
			saveCfgRes:        &models.ActionResult{Success: false, Error: "disk full"},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("P\n\nT\n\nM\n\n\n\n\n"+pyAppErr+"\n\n\nR\n")), fcCfg1, nil, false)

		// [T] ping Error != "", [M] saveCfgRes=nil (réponse vide) -> R
		fcCfg2 = &fakeViewClient{
			cfgResp:  &models.ConfigResponse{OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b", TimeoutS: 30},
			pingResp: &models.PingResponse{Reachable: false, Error: "conn refused"},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("T\n\nM\n\n\n\n\n\n\n\nR\n")), fcCfg2, nil, false)

		// [M] DockerLLM=true + StartDockerOllama res.Success=false + Error != ""
		fcStartResErr = &fakeViewClient{
			cfgResp:        &models.ConfigResponse{OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b", TimeoutS: 30, DockerLLM: true},
			saveCfgRes:     &models.ActionResult{Success: true, Message: "saved"},
			startDockerRes: &models.ActionResult{Success: false, Error: "up fail"},
		}
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("M\n\n\n\n\n\n\no\n\nR\n")), fcStartResErr, nil, false)

		// [D] toggleDockerLLM : annuler ("n"), status.Success=false+Error (printDockerUnavailable), start nil+nil (erreur inconnue), stop err2, saveCfgRes=false
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\nn\n\nR\n")), &fakeViewClient{cfgResp: &models.ConfigResponse{}}, nil, false)
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: false},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: false, Error: "compose missing"}},
		}, nil, false)
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: false},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
		}, nil, false)
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: true},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
			stopDockerErr:     errors.New("stop err2"),
		}, nil, false)
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nR\n")), &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: false, OllamaModel: "gemma4:26b"},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
			saveCfgRes:        &models.ActionResult{Success: false, Error: "save refused"},
		}, nil, false)

		// 4. Dernières micro-branches : PrintErrorCard titre vide + sauts de ligne, toggleDockerLLM Docker déjà arrêté lors de désactivation, [M] timeout invalide
		ui.PrintErrorCard("", "Première ligne\n\nDeuxième ligne suffisamment longue pour être découpée proprement sur plusieurs lignes.\n", "indice")
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("D\no\n\nM\n\n\nabc\n\n\n\n\nR\n")), &fakeViewClient{
			cfgResp:           &models.ConfigResponse{DockerLLM: true, TimeoutS: 30, OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b"},
			dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}, {Success: true, Running: false}},
			saveCfgRes:        &models.ActionResult{Success: true, Message: "saved"},
		}, nil, false)
	})

	for _, expected := range []string{
		"Erreur de Génération du Commit",
		"Opération abandonnée. Aucun commit n'a été créé.",
		"Historique Git Inaccessible",
		"git log fail",
		"model 404",
		"Environnement Python Invalide",
		"yaml",
		"Modification Python Refusée",
		"import boom",
		"Sauvegarde Impossible",
		"disk full",
		"réponse vide",
		"conn refused",
		"up fail",
		"Docker Indisponible",
		"compose missing",
		"stop err2",
		"save refused",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("sortie TUI sans %q :\n%s", expected, output)
		}
	}
	if fcCommitTimeout.applyCommitCalls != 0 {
		t.Errorf("ApplyCommit ne doit pas être appelé après une annulation, appelé %d fois", fcCommitTimeout.applyCommitCalls)
	}
	if fcCommitTimeout.generateCommitCalls != 2 {
		t.Errorf("GenerateCommit attendu deux fois (initiale + feedback), appelé %d fois", fcCommitTimeout.generateCommitCalls)
	}
	if fcCfg1.saveConfigCalls != 1 || fcCfg2.saveConfigCalls != 1 {
		t.Errorf("SaveConfig attendu une fois par flux [M], obtenu %d/%d", fcCfg1.saveConfigCalls, fcCfg2.saveConfigCalls)
	}
	if fcStartResErr.startDockerCalls != 1 {
		t.Errorf("StartDockerOllama en échec attendu une fois, appelé %d fois", fcStartResErr.startDockerCalls)
	}
}
