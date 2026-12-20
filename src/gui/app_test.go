package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
)

func TestNewAppAndGetters(t *testing.T) {
	// Création d'une application en mode mock
	app := NewApp("/tmp/fake-repo", "/tmp/fake-app", true, true, true, false)

	if app.GetTargetRepo() != "/tmp/fake-repo" {
		t.Errorf("attendu repoRoot '/tmp/fake-repo', obtenu '%s'", app.GetTargetRepo())
	}
	if app.GetAppRoot() != "/tmp/fake-app" {
		t.Errorf("attendu appRoot '/tmp/fake-app', obtenu '%s'", app.GetAppRoot())
	}
	if !app.IsDevMode() {
		t.Errorf("attendu devMode == true")
	}

	specs := app.GetSystemSpecs()
	if specs["os"] == "" || specs["arch"] == "" {
		t.Errorf("specs système incomplètes : %+v", specs)
	}
}

func TestAppGetRepoStatusMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	status, err := app.GetRepoStatus()
	if err != nil {
		t.Fatalf("GetRepoStatus a renvoyé une erreur inattendue : %v", err)
	}
	if status == nil {
		t.Fatal("status renvoyé est nil")
	}
	if !status.IsGitRepo {
		t.Errorf("attendu is_git_repo == true en mode mock")
	}
}

func TestAppGetDiffMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	diff, err := app.GetDiff()
	if err != nil {
		t.Fatalf("GetDiff a renvoyé une erreur : %v", err)
	}
	if diff == nil || !diff.Success {
		t.Fatal("diff invalide ou échec")
	}
}

func TestAppStageAllMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	res, err := app.StageAll()
	if err != nil {
		t.Fatalf("StageAll a échoué : %v", err)
	}
	if res == nil || !res.Success {
		t.Fatal("résultat stage all invalide")
	}
}

func TestAppGenerateCommitMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	proposal, err := app.GenerateCommit("")
	if err != nil {
		t.Fatalf("GenerateCommit a échoué : %v", err)
	}
	if proposal == nil || !proposal.Success {
		t.Fatal("proposition de commit invalide")
	}
	if proposal.Type == "" || proposal.Subject == "" {
		t.Errorf("type ou sujet vide dans la proposition : %+v", proposal)
	}

	// Avec feedback
	proposalWithFeedback, err := app.GenerateCommit("ajoute plus de détails")
	if err != nil {
		t.Fatalf("GenerateCommit avec feedback a échoué : %v", err)
	}
	if proposalWithFeedback == nil || !proposalWithFeedback.Success {
		t.Fatal("proposition avec feedback invalide")
	}
}

func TestAppApplyCommitAndPushMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	resCommit, err := app.ApplyCommit("feat(core): commit de test unitaire")
	if err != nil {
		t.Fatalf("ApplyCommit a échoué : %v", err)
	}
	if resCommit == nil || !resCommit.Success {
		t.Fatal("échec de ApplyCommit")
	}

	resPush, err := app.Push()
	if err != nil {
		t.Fatalf("Push a échoué : %v", err)
	}
	if resPush == nil || !resPush.Success {
		t.Fatal("échec de Push")
	}
}

func TestAppReleaseNotesAndRecentCommitsMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	rn, err := app.GetReleaseNotes("v1.0.0", "HEAD")
	if err != nil {
		t.Fatalf("GetReleaseNotes a échoué : %v", err)
	}
	if rn == nil || !rn.Success {
		t.Fatal("échec GetReleaseNotes")
	}
	if rn.Markdown == "" {
		t.Errorf("markdown des release notes vide")
	}

	commits, err := app.GetRecentCommits(5)
	if err != nil {
		t.Fatalf("GetRecentCommits a échoué : %v", err)
	}
	if commits == nil || !commits.Success {
		t.Fatal("échec GetRecentCommits")
	}
}

func TestAppConfigAndPingMock(t *testing.T) {
	tempDir := t.TempDir()
	app := NewApp(tempDir, tempDir, true, true, true, false)

	cfg, err := app.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig a échoué : %v", err)
	}
	if cfg == nil {
		t.Fatal("cfg est nil")
	}

	ping, err := app.PingOllama()
	if err != nil {
		t.Fatalf("PingOllama a échoué : %v", err)
	}
	if ping == nil {
		t.Fatal("ping est nil")
	}

	// Test sauvegarde de la configuration (6 arguments stricts)
	resSave, errSaveCfg := app.SaveConfig("http://localhost:11434", "gemma4:12b", 45.0, true, false, true)
	if errSaveCfg != nil {
		t.Fatalf("SaveConfig a échoué : %v", errSaveCfg)
	}
	if resSave == nil || !resSave.Success {
		t.Fatalf("SaveConfig retour invalide : %v", resSave)
	}

	// Test sauvegarde des notifications
	resNotif, errNotif := app.SaveNotifications(true)
	if errNotif != nil {
		t.Fatalf("SaveNotifications a échoué : %v", errNotif)
	}
	if resNotif == nil || !resNotif.Success {
		t.Fatalf("SaveNotifications retour invalide : %v", resNotif)
	}

	// Test sauvegarde fichier markdown
	errSave := app.SaveReleaseNotesMarkdown("TEST_RN.md", "# Test Notes")
	if errSave != nil {
		t.Fatalf("SaveReleaseNotesMarkdown a échoué : %v", errSave)
	}
}

func TestAppSetTargetRepo(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	// Échec sur chemin vide
	_, err := app.SetTargetRepo("")
	if err == nil {
		t.Errorf("attendu erreur sur SetTargetRepo avec chaîne vide")
	}

	// Succès sur nouveau chemin
	status, err := app.SetTargetRepo(t.TempDir())
	if err != nil {
		t.Fatalf("SetTargetRepo a échoué : %v", err)
	}
	if status == nil {
		t.Fatal("status renvoyé par SetTargetRepo est nil")
	}
}

func TestAppDockerOperationsMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	status, err := app.DockerOllamaStatus()
	if err != nil {
		t.Fatalf("DockerOllamaStatus a échoué : %v", err)
	}
	if status == nil {
		t.Fatal("status docker est nil")
	}

	// En mode mock, Start et Stop renvoient un succès sans manipuler de conteneur réel
	startRes, err := app.StartDockerOllama()
	if err != nil || startRes == nil || !startRes.Success {
		t.Errorf("StartDockerOllama invalide en mode mock : %v", err)
	}

	// Test redémarrage simulé
	restartRes, err := app.RestartDockerOllama()
	if err != nil || restartRes == nil || !restartRes.Success {
		t.Errorf("RestartDockerOllama invalide en mode mock : %v", err)
	}

	// Test récupération des logs simulés
	logsRes, err := app.GetDockerLogs(50)
	if err != nil || logsRes == nil || !logsRes.Success {
		t.Errorf("GetDockerLogs invalide en mode mock : %v", err)
	}
	if logsRes != nil && logsRes.Logs == "" {
		t.Errorf("GetDockerLogs ne devrait pas être vide")
	}

	stopRes, err := app.StopDockerOllama()
	if err != nil || stopRes == nil || !stopRes.Success {
		t.Errorf("StopDockerOllama invalide en mode mock : %v", err)
	}
}

func TestAppConflictsAndProgressMock(t *testing.T) {
	app := NewApp(".", "", true, true, true, false)

	// Liste des conflits simulés
	list, err := app.ListConflicts()
	if err != nil || list == nil || !list.Success || !list.InProgress {
		t.Fatalf("ListConflicts mock invalide : %+v (%v)", list, err)
	}
	if len(list.Conflicts) < 3 {
		t.Fatalf("attendu au moins 3 fichiers en conflit simulés, obtenu %d", len(list.Conflicts))
	}

	// Aperçu VS Code du fichier en conflit (texte + binaire)
	preview, err := app.GetConflictFilePreview("src/auth/login.py")
	if err != nil || preview == nil || !preview.Success || preview.IsBinary || preview.Content == "" {
		t.Fatalf("GetConflictFilePreview mock texte invalide : %+v (%v)", preview, err)
	}
	binPreview, err := app.GetConflictFilePreview("assets/logo.png")
	if err != nil || binPreview == nil || !binPreview.Success || !binPreview.IsBinary {
		t.Fatalf("GetConflictFilePreview mock binaire invalide : %+v (%v)", binPreview, err)
	}

	// Résolution IA + vérification de la progression temps réel
	res, err := app.ResolveConflict("src/auth/login.py")
	if err != nil || res == nil || !res.Success {
		t.Fatalf("ResolveConflict mock échoué : %+v (%v)", res, err)
	}
	prog := app.GetGenerationProgress()
	if prog == nil || prog.Kind != "conflict" {
		t.Errorf("progression conflict attendue, obtenu : %+v", prog)
	}

	// Application de la résolution
	applyRes, err := app.ApplyConflictResolution("src/auth/login.py", res.ResolvedFullContent)
	if err != nil || applyRes == nil || !applyRes.Success {
		t.Fatalf("ApplyConflictResolution mock échoué : %+v (%v)", applyRes, err)
	}

	// Conservation d'une version entière (ours / theirs)
	oursRes, err := app.TakeSide("assets/logo.png", "ours")
	if err != nil || oursRes == nil || !oursRes.Success {
		t.Fatalf("TakeSide(ours) mock échoué : %+v (%v)", oursRes, err)
	}
	theirsRes, err := app.TakeSide("docs/old_api.md", "theirs")
	if err != nil || theirsRes == nil || !theirsRes.Success || theirsRes.Result != "deleted" {
		t.Fatalf("TakeSide(theirs) mock invalide : %+v (%v)", theirsRes, err)
	}

	// Annulation de l'opération de fusion simulée
	abortRes, err := app.AbortOperation()
	if err != nil || abortRes == nil || !abortRes.Success {
		t.Fatalf("AbortOperation mock échoué : %+v (%v)", abortRes, err)
	}

	// Vérifie la progression pour GenerateCommit et GetReleaseNotes
	if _, err := app.GenerateCommit(""); err != nil {
		t.Fatalf("GenerateCommit mock échoué : %v", err)
	}
	if p := app.GetGenerationProgress(); p == nil || p.Kind != "commit" {
		t.Errorf("progression commit attendue, obtenu : %+v", p)
	}

	if _, err := app.GetReleaseNotes("v1.0.0", "HEAD"); err != nil {
		t.Fatalf("GetReleaseNotes mock échoué : %v", err)
	}
	if p := app.GetGenerationProgress(); p == nil || p.Kind != "release-notes" {
		t.Errorf("progression release-notes attendue, obtenu : %+v", p)
	}
}

func TestAppRealPythonEnvironment(t *testing.T) {
	app := NewApp(".", "", true, false, true, false)
	status, err := app.GetRepoStatus()
	t.Logf("GetRepoStatus: status=%+v, err=%v", status, err)
	if err != nil {
		t.Fatalf("Erreur GetRepoStatus réel : %v", err)
	}
	diff, err := app.GetDiff()
	t.Logf("GetDiff: diff=%+v, err=%v", diff, err)
	if err != nil {
		t.Fatalf("Erreur GetDiff réel : %v", err)
	}

	// Test du diagnostic Python [P] du CLI
	report, errReport := app.VerifyPythonEnvironment()
	if errReport != nil {
		t.Fatalf("VerifyPythonEnvironment a échoué : %v", errReport)
	}
	if report == nil || !report.Success {
		t.Fatalf("Rapport Python non valide : %+v", report)
	}
	t.Logf("Python validé : %s (%s)", report.Executable, report.Version)

	// Test de vérification de candidat
	candReport, errCand := app.VerifyPythonCandidate(report.Executable, false)
	if errCand != nil || candReport == nil || !candReport.Success {
		t.Fatalf("VerifyPythonCandidate a échoué sur exécutable valide : %v", errCand)
	}

	// Test d'imposer un type Conventional Commit [T]
	proposal, errProp := app.ImposeCommitType("fix", "correction du bug d'indexation")
	if status != nil && status.StagedCount == 0 {
		// Sans fichier indexé (ex. CI après checkout ou dépôt avec seulement des fichiers non stagés), GenerateCommit refuse.
		if errProp == nil {
			t.Fatalf("ImposeCommitType sans fichier indexé aurait dû retourner une erreur")
		}
	} else {
		if errProp != nil {
			t.Fatalf("ImposeCommitType a échoué : %v", errProp)
		}
		if proposal == nil {
			t.Fatal("proposal nil")
		}
	}
}

func TestAppConflictPreviewRealAndSecurity(t *testing.T) {
	tmpRepo := t.TempDir()
	app := NewApp(tmpRepo, tmpRepo, true, false, true, false)

	// Fichier texte normal
	txtPath := filepath.Join(tmpRepo, "demo.py")
	if err := os.WriteFile(txtPath, []byte("<<<<<<< HEAD\nx=1\n=======\nx=2\n>>>>>>> b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev, err := app.GetConflictFilePreview("demo.py")
	if err != nil || prev == nil || !prev.Success || prev.IsBinary || !strings.Contains(prev.Content, "<<<<<<< HEAD") {
		t.Fatalf("aperçu texte invalide : %+v (%v)", prev, err)
	}

	// Fichier binaire (octet nul)
	binPath := filepath.Join(tmpRepo, "img.bin")
	if err := os.WriteFile(binPath, []byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x01}, 0o644); err != nil {
		t.Fatal(err)
	}
	binPrev, err := app.GetConflictFilePreview("img.bin")
	if err != nil || binPrev == nil || !binPrev.Success || !binPrev.IsBinary {
		t.Fatalf("aperçu binaire invalide : %+v (%v)", binPrev, err)
	}

	// Fichier volumineux tronqué (> 512 Ko)
	bigPath := filepath.Join(tmpRepo, "big.txt")
	if err := os.WriteFile(bigPath, []byte(strings.Repeat("a", 520*1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	bigPrev, err := app.GetConflictFilePreview("big.txt")
	if err != nil || bigPrev == nil || !bigPrev.Success || !bigPrev.Truncated {
		t.Fatalf("aperçu tronqué attendu : %+v (%v)", bigPrev, err)
	}

	// Fichier inexistant
	missPrev, err := app.GetConflictFilePreview("absent.py")
	if err != nil || missPrev == nil || missPrev.Success {
		t.Fatalf("attendu Success=false sur fichier absent : %+v (%v)", missPrev, err)
	}

	// Chemin vide et path traversal refusés, mais nom légitime commençant par '..' accepté
	if _, err := app.GetConflictFilePreview(""); err == nil {
		t.Error("chemin vide aurait dû échouer")
	}
	if _, err := app.GetConflictFilePreview("../../../etc/passwd"); err == nil {
		t.Error("path traversal aurait dû être refusé")
	}
	dotdotPath := filepath.Join(tmpRepo, "..env.example")
	if err := os.WriteFile(dotdotPath, []byte("KEY=VAL\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ddPrev, err := app.GetConflictFilePreview("..env.example"); err != nil || ddPrev == nil || !ddPrev.Success {
		t.Fatalf("fichier légitime '..env.example' aurait dû être accepté : %+v (%v)", ddPrev, err)
	}

	// SaveReleaseNotesMarkdown refuse toute écriture hors du dépôt
	if err := app.SaveReleaseNotesMarkdown("../ECRIT_HORS_DEPOT.md", "contenu"); err == nil {
		t.Error("SaveReleaseNotesMarkdown avec '..' hors du dépôt aurait dû être refusé")
	}
}

func TestAppLifecycleProgressDesktopEntryAndNilClient(t *testing.T) {
	// Test startup + subscribeProgress + emitProgress + GetGenerationProgress(nil)
	app := NewApp(t.TempDir(), t.TempDir(), true, true, true, false)
	if app.GetGenerationProgress() != nil {
		t.Error("GetGenerationProgress devrait être nil au démarrage")
	}
	app.startup(context.Background())

	ch, unsub := app.subscribeProgress()
	app.emitProgress("commit", models.GenerationProgress{Phase: "generating", TotalTokens: 42})
	select {
	case ev := <-ch:
		if ev.Kind != "commit" || ev.TotalTokens != 42 {
			t.Errorf("événement SSE inattendu : %+v", ev)
		}
	default:
		t.Error("aucun événement reçu sur le canal subscribeProgress")
	}
	unsub()

	// ChooseDirectory sans contexte Wails -> erreur contrôlée
	if _, err := app.ChooseDirectory(); err == nil {
		t.Error("ChooseDirectory hors fenêtre Wails doit retourner une erreur")
	}

	// SavePythonBin avec exécutable invalide -> erreur propre
	if _, err := app.SavePythonBin("/chemin/inexistant/python-introuvable", false); err == nil {
		t.Error("SavePythonBin sur binaire inexistant doit échouer")
	}

	// Garde-fous client == nil
	emptyApp := &App{}
	if _, err := emptyApp.GetRepoStatus(); err == nil {
		t.Error("GetRepoStatus avec client nil doit échouer")
	}
	if _, err := emptyApp.GetDiff(); err == nil {
		t.Error("GetDiff avec client nil doit échouer")
	}
	if _, err := emptyApp.StageAll(); err == nil {
		t.Error("StageAll avec client nil doit échouer")
	}
	if _, err := emptyApp.GenerateCommit(""); err == nil {
		t.Error("GenerateCommit avec client nil doit échouer")
	}
	if _, err := emptyApp.ApplyCommit("msg"); err == nil {
		t.Error("ApplyCommit avec client nil doit échouer")
	}
	if _, err := emptyApp.Push(); err == nil {
		t.Error("Push avec client nil doit échouer")
	}
	if _, err := emptyApp.GetReleaseNotes("a", "b"); err == nil {
		t.Error("GetReleaseNotes avec client nil doit échouer")
	}
	if _, err := emptyApp.GetRecentCommits(5); err == nil {
		t.Error("GetRecentCommits avec client nil doit échouer")
	}
	if _, err := emptyApp.ListConflicts(); err == nil {
		t.Error("ListConflicts avec client nil doit échouer")
	}
	if _, err := emptyApp.ResolveConflict("a.py"); err == nil {
		t.Error("ResolveConflict avec client nil doit échouer")
	}
	if _, err := emptyApp.ApplyConflictResolution("a.py", "x"); err == nil {
		t.Error("ApplyConflictResolution avec client nil doit échouer")
	}
	if _, err := emptyApp.TakeSide("a.py", "ours"); err == nil {
		t.Error("TakeSide avec client nil doit échouer")
	}
	if _, err := emptyApp.AbortOperation(); err == nil {
		t.Error("AbortOperation avec client nil doit échouer")
	}
	if _, err := emptyApp.GetConfig(); err == nil {
		t.Error("GetConfig avec client nil doit échouer")
	}
	if _, err := emptyApp.SaveConfig("u", "m", 10, true, false, true); err == nil {
		t.Error("SaveConfig avec client nil doit échouer")
	}
	if _, err := emptyApp.PingOllama(); err == nil {
		t.Error("PingOllama avec client nil doit échouer")
	}
	if err := emptyApp.SaveReleaseNotesMarkdown("a.md", "#"); err == nil {
		t.Error("SaveReleaseNotesMarkdown avec client nil doit échouer")
	}
	if _, err := emptyApp.DockerOllamaStatus(); err == nil {
		t.Error("DockerOllamaStatus avec client nil doit échouer")
	}
	if _, err := emptyApp.StartDockerOllama(); err == nil {
		t.Error("StartDockerOllama avec client nil doit échouer")
	}
	if _, err := emptyApp.StopDockerOllama(); err == nil {
		t.Error("StopDockerOllama avec client nil doit échouer")
	}
	if _, err := emptyApp.RestartDockerOllama(); err == nil {
		t.Error("RestartDockerOllama avec client nil doit échouer")
	}
	if _, err := emptyApp.GetDockerLogs(10); err == nil {
		t.Error("GetDockerLogs avec client nil doit échouer")
	}
}

// stubBackendClient embarque bridge.MockClient pour injecter des erreurs et callbacks déterministes.
type stubBackendClient struct {
	*bridge.MockClient
	mockFlag      bool
	repoStatus    *models.RepoStatus
	repoStatusErr error
	commitRes     *models.CommitProposal
	commitErr     error
	rnRes         *models.ReleaseNotesResponse
	rnErr         error
	resolveErr    error
	takeSideErr   error
	abortErr      error
	getConfigErr  error
	stagedCalled  bool
}

func (s *stubBackendClient) IsMock() bool { return s.mockFlag }

func (s *stubBackendClient) GetRepoStatus() (*models.RepoStatus, error) {
	if s.repoStatusErr != nil {
		return nil, s.repoStatusErr
	}
	if s.repoStatus != nil {
		return s.repoStatus, nil
	}
	return s.MockClient.GetRepoStatus()
}

func (s *stubBackendClient) StageAll() (*models.ActionResult, error) {
	s.stagedCalled = true
	return s.MockClient.StageAll()
}

func (s *stubBackendClient) GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{Phase: "generating", TotalTokens: 12})
	}
	if s.commitErr != nil {
		return nil, s.commitErr
	}
	if s.commitRes != nil {
		return s.commitRes, nil
	}
	return s.MockClient.GenerateCommitWithProgress(feedback, onProgress)
}

func (s *stubBackendClient) GetReleaseNotesWithProgress(fromTag, toTag string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{Phase: "generating", TotalTokens: 25})
	}
	if s.rnErr != nil {
		return nil, s.rnErr
	}
	if s.rnRes != nil {
		return s.rnRes, nil
	}
	return s.MockClient.GetReleaseNotesWithProgress(fromTag, toTag, onProgress)
}

func (s *stubBackendClient) ResolveConflictWithProgress(filePath string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{Phase: "resolving", TotalTokens: 9})
	}
	if s.resolveErr != nil {
		return nil, s.resolveErr
	}
	return s.MockClient.ResolveConflictWithProgress(filePath, onProgress)
}

func (s *stubBackendClient) TakeSide(filePath, side string) (*models.ActionResult, error) {
	if s.takeSideErr != nil {
		return nil, s.takeSideErr
	}
	return s.MockClient.TakeSide(filePath, side)
}

func (s *stubBackendClient) AbortOperation() (*models.ActionResult, error) {
	if s.abortErr != nil {
		return nil, s.abortErr
	}
	return s.MockClient.AbortOperation()
}

func (s *stubBackendClient) GetConfig() (*models.ConfigResponse, error) {
	if s.getConfigErr != nil {
		return nil, s.getConfigErr
	}
	return s.MockClient.GetConfig()
}

func TestAppErrorBranchesAndProgressCallbacks(t *testing.T) {
	appDir := t.TempDir()
	stub := &stubBackendClient{
		MockClient: bridge.NewMockClient(appDir),
		mockFlag:   false,
	}
	app := &App{
		repoRoot:     "",
		appRoot:      appDir,
		devMode:      false,
		client:       stub,
		progressSubs: make(map[chan GenerationProgressEvent]struct{}),
	}

	// 1. GetConflictFilePreview sans repoRoot configuré (et client non-mock)
	if _, err := app.GetConflictFilePreview("a.py"); err == nil {
		t.Error("GetConflictFilePreview sans repoRoot doit échouer")
	}

	// 2. GenerateCommit : aucune modification (staged=0, unstaged=0)
	stub.repoStatus = &models.RepoStatus{StagedCount: 0, UnstagedCount: 0}
	if _, err := app.GenerateCommit(""); err == nil {
		t.Error("GenerateCommit sur dépôt propre doit échouer")
	}

	// 3. GenerateCommit : aucune modification indexée (staged=0, unstaged=2) -> refus sans auto-staging silencieux
	stub.repoStatus = &models.RepoStatus{StagedCount: 0, UnstagedCount: 2}
	if _, err := app.GenerateCommit("feedback"); err == nil || stub.stagedCalled {
		t.Fatalf("GenerateCommit sans fichier indexé doit refuser sans appeler StageAll (err=%v, stagedCalled=%v)", err, stub.stagedCalled)
	}

	// 3b. GenerateCommit : fichiers indexés (staged=1) + callback progression + Success=false
	stub.repoStatus = &models.RepoStatus{StagedCount: 1, UnstagedCount: 0}
	stub.commitRes = &models.CommitProposal{Success: false, Error: "échec IA"}
	resFail, err := app.GenerateCommit("feedback")
	if err != nil || resFail == nil || resFail.Success {
		t.Fatalf("proposal.Success=false inattendu : res=%+v err=%v", resFail, err)
	}

	// 4. GenerateCommit : erreur backend
	stub.commitRes = nil
	stub.commitErr = errors.New("erreur ollama")
	if _, err := app.GenerateCommit(""); err == nil {
		t.Error("GenerateCommit avec erreur client doit échouer")
	}

	// 5. GetReleaseNotes : callback progression + Success=false + erreur backend
	stub.rnRes = &models.ReleaseNotesResponse{Success: false, Error: "plage vide"}
	if rn, err := app.GetReleaseNotes("v1", "v2"); err != nil || rn == nil || rn.Success {
		t.Fatalf("GetReleaseNotes Success=false inattendu : %+v (%v)", rn, err)
	}
	stub.rnRes = nil
	stub.rnErr = errors.New("erreur release notes")
	if _, err := app.GetReleaseNotes("v1", "v2"); err == nil {
		t.Error("GetReleaseNotes avec erreur client doit échouer")
	}

	// 6. ResolveConflict / TakeSide / AbortOperation en erreur
	stub.resolveErr = errors.New("échec résolution")
	if _, err := app.ResolveConflict("a.py"); err == nil {
		t.Error("ResolveConflict en erreur doit retourner err")
	}
	stub.takeSideErr = errors.New("échec take-side")
	if _, err := app.TakeSide("a.py", "ours"); err == nil {
		t.Error("TakeSide en erreur doit retourner err")
	}
	stub.abortErr = errors.New("échec abort")
	if _, err := app.AbortOperation(); err == nil {
		t.Error("AbortOperation en erreur doit retourner err")
	}

	// 7. SaveConfig hors devMode : conservation des paramètres mock (succès GetConfig puis erreur GetConfig)
	if res, err := app.SaveConfig("http://localhost:11434", "qwen2.5", 30, true, false, true); err != nil || res == nil || !res.Success {
		t.Fatalf("SaveConfig hors devMode a échoué : %+v (%v)", res, err)
	}
	app.client = stub
	stub.getConfigErr = errors.New("config illisible")
	if res, err := app.SaveConfig("http://localhost:11434", "qwen2.5", 30, true, false, true); err != nil || res == nil || !res.Success {
		t.Fatalf("SaveConfig avec GetConfig en erreur aurait dû replier sur false : %+v (%v)", res, err)
	}

	// 8. subscribeProgress : saturation du buffer de 32 événements (branche non-bloquante)
	ch, unsub := app.subscribeProgress()
	for i := 0; i < 40; i++ {
		app.emitProgress("commit", models.GenerationProgress{Phase: "generating", TotalTokens: i})
	}
	unsub()
	if _, open := <-ch; open {
		// Vide le buffer jusqu'à fermeture
		for range ch {
		}
	}

	// 9. SaveNotifications quand appRoot est un fichier (impossible d'écrire appRoot/.env) -> erreur d'écriture
	notADir := filepath.Join(appDir, "not-a-dir")
	if err := os.WriteFile(notADir, []byte("x"), 0o644); err != nil {
		t.Fatalf("création fichier factice: %v", err)
	}
	badApp := &App{appRoot: notADir}
	if res, err := badApp.SaveNotifications(true); err == nil || res == nil || res.Success {
		t.Errorf("SaveNotifications avec appRoot fichier aurait dû échouer : %+v (%v)", res, err)
	}

	// 10. SavePythonBin en mode auto=true avec une vraie racine applicative
	realAppRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err == nil {
		if _, statErr := os.Stat(filepath.Join(realAppRoot, ".venv")); statErr == nil {
			// On teste SavePythonBin dans un appRoot isolé pointant sur le .venv réel via lien symbolique
			isoRoot := t.TempDir()
			_ = os.Symlink(filepath.Join(realAppRoot, ".venv"), filepath.Join(isoRoot, ".venv"))
			_ = os.Symlink(filepath.Join(realAppRoot, "src"), filepath.Join(isoRoot, "src"))
			pyApp := NewApp(isoRoot, isoRoot, true, true, true, false)
			if res, errSave := pyApp.SavePythonBin("", true); errSave != nil || res == nil || !res.Success {
				t.Errorf("SavePythonBin(auto=true) aurait dû réussir : %+v (%v)", res, errSave)
			}
		}
	}
}

func TestAppMergeRebaseMockAndDispatch(t *testing.T) {
	app := NewApp("/tmp/mock-repo", "/tmp/mock-app", true, true, true, false)

	branches, err := app.ListBranches()
	if err != nil {
		t.Fatalf("ListBranches a échoué : %v", err)
	}
	if branches == nil || !branches.Success {
		t.Fatalf("ListBranches devrait réussir en mode mock, reçu : %+v", branches)
	}

	target := ""
	if len(branches.Local) > 0 {
		for _, b := range branches.Local {
			if b != branches.Current {
				target = b
				break
			}
		}
	}
	if target == "" {
		target = "dev"
	}

	analysis, err := app.AnalyzeIntegration(target)
	if err != nil {
		t.Fatalf("AnalyzeIntegration a échoué : %v", err)
	}
	if analysis == nil || !analysis.Success {
		t.Fatalf("AnalyzeIntegration devrait réussir en mode mock, reçu : %+v", analysis)
	}

	res, err := app.Integrate(target, "merge")
	if err != nil {
		t.Fatalf("Integrate a échoué : %v", err)
	}
	if res == nil || !res.Success {
		t.Fatalf("Integrate devrait réussir en mode mock, reçu : %+v", res)
	}

	// Vérification du routage HTTP dispatchAppCall
	if _, err := dispatchAppCall(app, "ListBranches", nil); err != nil {
		t.Fatalf("dispatch ListBranches a échoué : %v", err)
	}
	if _, err := dispatchAppCall(app, "AnalyzeIntegration", []json.RawMessage{json.RawMessage(`"` + target + `"`)}); err != nil {
		t.Fatalf("dispatch AnalyzeIntegration a échoué : %v", err)
	}
	if _, err := dispatchAppCall(app, "Integrate", []json.RawMessage{json.RawMessage(`"` + target + `"`), json.RawMessage(`"merge"`)}); err != nil {
		t.Fatalf("dispatch Integrate a échoué : %v", err)
	}
	if _, err := dispatchAppCall(app, "RunMergeQuickFix", []json.RawMessage{json.RawMessage(`"stash"`), json.RawMessage(`"` + target + `"`)}); err != nil {
		t.Fatalf("dispatch RunMergeQuickFix a échoué : %v", err)
	}
	if _, err := app.RunMergeQuickFix("unknown", target); err == nil {
		t.Fatalf("RunMergeQuickFix devrait rejeter une action inconnue")
	}
}

func TestAppPRCreationWorkflowAndGuards(t *testing.T) {
	// Garde-fous client == nil
	nilApp := &App{}
	if _, err := nilApp.ListPRBranches(); err == nil {
		t.Error("ListPRBranches sans client doit échouer")
	}
	if _, err := nilApp.GeneratePR("dev", ""); err == nil {
		t.Error("GeneratePR sans client doit échouer")
	}
	if _, err := nilApp.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "feat: test"}); err == nil {
		t.Error("CreatePR sans client doit échouer")
	}

	// Flux nominal en mode mock
	app := NewApp(t.TempDir(), t.TempDir(), true, true, true, false)

	branches, err := app.ListPRBranches()
	if err != nil || branches == nil || !branches.Success {
		t.Fatalf("ListPRBranches a échoué : %+v (%v)", branches, err)
	}

	proposal, err := app.GeneratePR("dev", "accent sur la GUI")
	if err != nil || proposal == nil || !proposal.Success {
		t.Fatalf("GeneratePR a échoué : %+v (%v)", proposal, err)
	}

	// Validations de saisie côté App.CreatePR
	if _, err := app.CreatePR(models.CreatePRRequest{BaseBranch: "", Title: "feat: test"}); err == nil {
		t.Error("CreatePR sans base_branch doit échouer")
	}
	if _, err := app.CreatePR(models.CreatePRRequest{BaseBranch: "dev", Title: "   "}); err == nil {
		t.Error("CreatePR sans titre doit échouer")
	}

	res, err := app.CreatePR(models.CreatePRRequest{
		BaseBranch: "dev",
		Title:      "feat(gui): créer une PR",
		Body:       "Description Markdown",
		Draft:      true,
		Reviewers:  []string{"HembertD"},
		Labels:     []string{"enhancement"},
	})
	if err != nil || res == nil || !res.Success {
		t.Fatalf("CreatePR a échoué : %+v (%v)", res, err)
	}
}

func TestAppSprintReport(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp(tmp, tmp, true, true, true, false)

	// Génération avec numéro de sprint valide
	resp, err := app.GetSprintReport(2, "2026-01-01", "2026-01-08 23:59:59")
	if err != nil {
		t.Fatalf("GetSprintReport a échoué : %v", err)
	}
	if resp == nil || !resp.Success {
		t.Fatalf("GetSprintReport devrait réussir en mode mock : %+v", resp)
	}

	// Sauvegarde du Markdown dans sprint/sprint-02.md
	if err := app.SaveSprintReportMarkdown(2, "# Sprint 2\n\nContenu test."); err != nil {
		t.Fatalf("SaveSprintReportMarkdown a échoué : %v", err)
	}
	savedPath := filepath.Join(tmp, "sprint", "sprint-02.md")
	if data, err := os.ReadFile(savedPath); err != nil || string(data) != "# Sprint 2\n\nContenu test." {
		t.Errorf("Fichier %s invalide : %q (%v)", savedPath, string(data), err)
	}

	// Client nil -> erreur explicite
	nilApp := &App{}
	if _, err := nilApp.GetSprintReport(1, "", ""); err == nil {
		t.Error("GetSprintReport avec client nil aurait dû retourner une erreur")
	}
	if err := nilApp.SaveSprintReportMarkdown(1, "test"); err == nil {
		t.Error("SaveSprintReportMarkdown avec client nil aurait dû retourner une erreur")
	}
}

func TestAppPRReviewWorkflowAndGuards(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp(tmp, tmp, true, true, true, false)

	// Liste des cibles en mode mock
	targets, err := app.ListReviewTargets()
	if err != nil {
		t.Fatalf("ListReviewTargets a échoué : %v", err)
	}
	if targets == nil || !targets.Success {
		t.Fatalf("ListReviewTargets devrait réussir en mode mock : %+v", targets)
	}

	// Génération d'une review en mode mock
	review, err := app.GeneratePRReview(models.PRReviewOptions{
		BaseRef:     "dev",
		HeadRef:     "feat/pr-review-gui-154",
		PRNumber:    154,
		UseWorktree: true,
	})
	if err != nil {
		t.Fatalf("GeneratePRReview a échoué : %v", err)
	}
	if review == nil || !review.Success {
		t.Fatalf("GeneratePRReview devrait réussir en mode mock : %+v", review)
	}

	// Garde-fous de publication
	if _, err := app.PublishPRReview(0, "comment", "ok"); err == nil {
		t.Error("PublishPRReview avec prNumber <= 0 aurait dû retourner une erreur")
	}
	if _, err := app.PublishPRReview(154, "   ", "ok"); err == nil {
		t.Error("PublishPRReview avec verdict vide aurait dû retourner une erreur")
	}
	if _, err := app.PublishPRReview(154, "comment", "   "); err == nil {
		t.Error("PublishPRReview avec body vide aurait dû retourner une erreur")
	}

	// Publication nominale en mode mock
	pubRes, err := app.PublishPRReview(154, "comment", "## Résumé\n\nRAS.")
	if err != nil {
		t.Fatalf("PublishPRReview a échoué : %v", err)
	}
	if pubRes == nil || !pubRes.Success {
		t.Fatalf("PublishPRReview devrait réussir en mode mock : %+v", pubRes)
	}

	// Client nil -> erreur explicite
	nilApp := &App{}
	if _, err := nilApp.ListReviewTargets(); err == nil {
		t.Error("ListReviewTargets avec client nil aurait dû retourner une erreur")
	}
	if _, err := nilApp.GeneratePRReview(models.PRReviewOptions{}); err == nil {
		t.Error("GeneratePRReview avec client nil aurait dû retourner une erreur")
	}
	if _, err := nilApp.PublishPRReview(154, "comment", "ok"); err == nil {
		t.Error("PublishPRReview avec client nil aurait dû retourner une erreur")
	}
}

func TestAppLLMKeyConfigAndOllamaProvider(t *testing.T) {
	tmpRoot := t.TempDir()
	app := NewApp(tmpRoot, tmpRoot, true, false, false, true)

	// 1. Clé API vide sans clé existante -> erreur métier explicite
	res, err := app.SaveLLMKeyConfig("   ", "", "")
	if err != nil {
		t.Fatalf("SaveLLMKeyConfig(vide) ne devrait pas retourner d'erreur Go : %v", err)
	}
	if res == nil || res.Success {
		t.Fatalf("SaveLLMKeyConfig(vide) devrait échouer : %+v", res)
	}

	// 2. Clé OpenAI avec modèle et URL vides -> modèle par défaut et baseURL effacée
	res, err = app.SaveLLMKeyConfig("sk-proj-test-key-1234567890", "", "")
	if err != nil {
		t.Fatalf("SaveLLMKeyConfig(openai) a échoué : %v", err)
	}
	if res == nil || !res.Success {
		t.Fatalf("SaveLLMKeyConfig(openai) devrait réussir : %+v", res)
	}

	// 3. Clé Anthropic avec modèle explicite et URL personnalisée
	res, err = app.SaveLLMKeyConfig("sk-ant-test-key-1234567890", "claude-sonnet-4-20250514", "https://proxy.example.com")
	if err != nil {
		t.Fatalf("SaveLLMKeyConfig(anthropic) a échoué : %v", err)
	}
	if res == nil || !res.Success {
		t.Fatalf("SaveLLMKeyConfig(anthropic) devrait réussir : %+v", res)
	}

	// 4. Vérifier que le .env a bien été écrit
	envBytes, err := os.ReadFile(filepath.Join(tmpRoot, ".env"))
	if err != nil {
		t.Fatalf("Impossible de lire le .env généré : %v", err)
	}
	envContent := string(envBytes)
	if !strings.Contains(envContent, "LLM_PROVIDER=anthropic") {
		t.Errorf("LLM_PROVIDER=anthropic attendu dans .env, contenu :\n%s", envContent)
	}
	if !strings.Contains(envContent, "LLM_BASE_URL=https://proxy.example.com") {
		t.Errorf("LLM_BASE_URL attendu dans .env, contenu :\n%s", envContent)
	}

	// 5. Bascule vers Ollama
	res, err = app.SetOllamaProvider()
	if err != nil {
		t.Fatalf("SetOllamaProvider a échoué : %v", err)
	}
	if res == nil || !res.Success {
		t.Fatalf("SetOllamaProvider devrait réussir : %+v", res)
	}
	envBytes, err = os.ReadFile(filepath.Join(tmpRoot, ".env"))
	if err != nil {
		t.Fatalf("Impossible de relire .env après SetOllamaProvider : %v", err)
	}
	if !strings.Contains(string(envBytes), "LLM_PROVIDER=ollama") {
		t.Errorf("LLM_PROVIDER=ollama attendu dans .env après SetOllamaProvider, contenu :\n%s", string(envBytes))
	}
}
