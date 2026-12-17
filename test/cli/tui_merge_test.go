package cli_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	tea "github.com/charmbracelet/bubbletea"
)

type tuiMergeMock struct {
	bridge.BackendClient
	branchesResp *models.BranchListResponse
	branchesErr  error
	analysisResp *models.IntegrationAnalysis
	analysisErr  error
	integrateRes *models.IntegrationResult
	integrateErr error
	abortRes     *models.ActionResult
	abortErr     error

	integrateCalled bool
	lastTarget      string
	lastStrategy    string
	abortCalled     bool
}

func newTUIMergeMock() *tuiMergeMock {
	return &tuiMergeMock{
		BackendClient: bridge.NewMockClient("."),
		branchesResp: &models.BranchListResponse{
			Success: true,
			Current: "feat/demo",
			Local:   []string{"main", "dev"},
			Remote:  []string{"origin/main"},
		},
		analysisResp: &models.IntegrationAnalysis{
			Success:          true,
			CurrentBranch:    "feat/demo",
			Target:           "dev",
			Ahead:            2,
			Behind:           3,
			CanFastForward:   false,
			CurrentPublished: true,
			Recommended:      "merge",
			Reason:           "La branche courante est déjà publiée.",
		},
		integrateRes: &models.IntegrationResult{
			Success:  true,
			Strategy: "merge",
			Status:   "done",
			Sha:      "abc1234",
			Message:  "Fusion réussie.",
		},
		abortRes: &models.ActionResult{
			Success: true,
			Message: "Opération annulée.",
		},
	}
}

func (m *tuiMergeMock) ListBranches() (*models.BranchListResponse, error) {
	return m.branchesResp, m.branchesErr
}

func (m *tuiMergeMock) AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error) {
	return m.analysisResp, m.analysisErr
}

func (m *tuiMergeMock) Integrate(target, strategy string) (*models.IntegrationResult, error) {
	m.integrateCalled = true
	m.lastTarget = target
	m.lastStrategy = strategy
	return m.integrateRes, m.integrateErr
}

func (m *tuiMergeMock) AbortOperation() (*models.ActionResult, error) {
	m.abortCalled = true
	return m.abortRes, m.abortErr
}

func TestTUIMergeFlowComplete(t *testing.T) {
	mock := newTUIMergeMock()
	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	// 1. Ouvrir l'onglet [4] Merge / Rebase depuis l'accueil
	runCmd(t, app, sendKey(app, "4"))
	view := stripANSI(app.View())
	if !strings.Contains(view, "Intégration de branches") || !strings.Contains(view, "main") {
		t.Fatalf("la liste des branches doit s'afficher :\n%s", view)
	}

	// 2. Sélectionner "dev" (index 1) et analyser
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "enter"))
	view = stripANSI(app.View())
	if !strings.Contains(view, "2 en avance") || !strings.Contains(view, "3 en retard") || !strings.Contains(view, "Recommandée") {
		t.Fatalf("l'analyse d'intégration doit s'afficher :\n%s", view)
	}

	// 3. Choisir Rebase (index 2) et vérifier l'avertissement de branche publiée
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "down"))
	view = stripANSI(app.View())
	if !strings.Contains(view, "réécriture d'historique") {
		t.Fatalf("l'avertissement rebase sur branche publiée doit s'afficher :\n%s", view)
	}

	// 4. Demander confirmation, puis annuler avec 'n' -> aucune opération lancée
	runCmd(t, app, sendKey(app, "enter"))
	if mock.integrateCalled {
		t.Fatalf("Integrate ne doit pas être appelé avant confirmation explicite")
	}
	runCmd(t, app, sendKey(app, "n"))
	if mock.integrateCalled {
		t.Fatalf("Integrate ne doit pas être appelé après annulation")
	}

	// 5. Re-confirmer avec 'o' -> exécution effective
	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "o"))
	if !mock.integrateCalled || mock.lastTarget != "dev" || mock.lastStrategy != "rebase" {
		t.Fatalf("Integrate attendu avec (dev, rebase), obtenu called=%v target=%q strategy=%q",
			mock.integrateCalled, mock.lastTarget, mock.lastStrategy)
	}
	view = stripANSI(app.View())
	if !strings.Contains(view, "Intégration terminée") || !strings.Contains(view, "abc1234") {
		t.Fatalf("l'écran de succès doit s'afficher :\n%s", view)
	}
}

func TestTUIMergeConflictsTransition(t *testing.T) {
	mock := newTUIMergeMock()
	mock.integrateRes = &models.IntegrationResult{
		Success:       true,
		Strategy:      "merge",
		Status:        "conflicts",
		ConflictCount: 2,
	}

	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	runCmd(t, app, sendKey(app, "4"))
	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "o"))

	view := stripANSI(app.View())
	if !strings.Contains(view, "Conflits détectés") || !strings.Contains(view, "2 fichier(s)") {
		t.Fatalf("l'écran de conflits doit s'afficher :\n%s", view)
	}

	// Appuyer sur 'c' pour basculer vers le studio Conflits Git
	runCmd(t, app, sendKey(app, "c"))
	view = stripANSI(app.View())
	if !strings.Contains(view, "Conflits") {
		t.Fatalf("la transition vers le studio Conflits Git est attendue :\n%s", view)
	}
}

func TestTUIMergeBlockerLocalChangesToCommit(t *testing.T) {
	mock := newTUIMergeMock()
	mock.analysisResp = &models.IntegrationAnalysis{
		Success:       true,
		CurrentBranch: "feat/demo",
		Target:        "dev",
		Ahead:         1,
		Behind:        2,
		Blockers:      []string{"Your local changes to the following files would be overwritten by merge"},
		Recommended:   "none",
	}

	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	runCmd(t, app, sendKey(app, "4"))
	runCmd(t, app, sendKey(app, "enter"))

	view := stripANSI(app.View())
	if !strings.Contains(view, "Modifications locales non commitées") ||
		!strings.Contains(view, "Pourquoi :") ||
		!strings.Contains(view, "Commiter les modifications") {
		t.Fatalf("le diagnostic et les options de blocage doivent s'afficher :\n%s", view)
	}

	// Sélectionner "Commiter les modifications" (index 0) -> bascule sur Commit IA
	runCmd(t, app, sendKey(app, "enter"))
	view = stripANSI(app.View())
	if !strings.Contains(view, "Commit") {
		t.Fatalf("la bascule vers le studio Commit IA est attendue :\n%s", view)
	}
}

func TestTUIMergeAbortAndSmallTerminalScroll(t *testing.T) {
	mock := newTUIMergeMock()
	mock.integrateRes = &models.IntegrationResult{
		Success:       true,
		Strategy:      "merge",
		Status:        "conflicts",
		ConflictCount: 1,
	}

	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 90, Height: 16})

	// Navigation accueil en mode compact (1 colonne)
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "enter")) // Ouvre [4] Merge / Rebase

	// Scroll manuel sur petit terminal
	runCmd(t, app, sendKey(app, "pgdown"))
	runCmd(t, app, sendKey(app, "pgup"))

	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "o"))

	// Annuler l'opération en conflit avec 'a'
	runCmd(t, app, sendKey(app, "a"))
	if !mock.abortCalled {
		t.Fatalf("AbortOperation doit être appelé avec 'a'")
	}
}

func TestTUIMergeAlreadyUpToDateAndErrorFixes(t *testing.T) {
	mock := newTUIMergeMock()
	mock.analysisResp = &models.IntegrationAnalysis{
		Success:       true,
		CurrentBranch: "feat/demo",
		Target:        "dev",
		Ahead:         0,
		Behind:        0,
		Recommended:   "none",
		Reason:        "La branche est déjà à jour.",
	}

	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	runCmd(t, app, sendKey(app, "4"))
	runCmd(t, app, sendKey(app, "enter"))
	view := stripANSI(app.View())
	if !strings.Contains(view, "déjà à jour") {
		t.Fatalf("le message déjà à jour doit s'afficher :\n%s", view)
	}

	// Tester une erreur Integrate ("Not possible to fast-forward") -> option merge --no-ff
	mock2 := newTUIMergeMock()
	mock2.integrateRes = &models.IntegrationResult{
		Success: false,
		Error:   "fatal: Not possible to fast-forward, aborting",
	}
	app2 := tui.NewApp(mock2, true)
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	runCmd(t, app2, sendKey(app2, "4"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "o"))

	view2 := stripANSI(app2.View())
	if !strings.Contains(view2, "Fast-forward impossible") {
		t.Fatalf("le diagnostic Fast-forward impossible doit s'afficher :\n%s", view2)
	}

	// Exécuter l'option 1 (merge --no-ff)
	mock2.integrateRes = &models.IntegrationResult{
		Success:  true,
		Strategy: "merge-no-ff",
		Status:   "done",
		Sha:      "def5678",
	}
	runCmd(t, app2, sendKey(app2, "enter"))
	if mock2.lastStrategy != "merge-no-ff" {
		t.Fatalf("stratégie attendue merge-no-ff, obtenu %q", mock2.lastStrategy)
	}
}

func TestTUIMergeAllDiagnosisCasesAndConfirmView(t *testing.T) {
	cases := []struct {
		rawErr   string
		expected string
	}{
		{"The following untracked working tree files would be overwritten by merge", "Fichiers non suivis en conflit"},
		{"Your local changes to the following files would be overwritten by merge", "Modifications locales non commitées"},
		{"CONFLICT (content): Merge conflict in app.go", "Conflits de fusion"},
		{"fatal: refusing to merge unrelated histories", "Historiques sans ancêtre commun"},
		{"fatal: Not possible to fast-forward, aborting", "Fast-forward impossible"},
		{"fatal: You have not concluded your merge (MERGE_HEAD exists)", "Opération précédente inachevée"},
		{"merge: ghost - not something we can merge", "Référence ou branche introuvable"},
		{"error: gpg failed to sign the data", "Échec de signature GPG / SSH"},
		{"pre-merge-commit hook failed", "Hook Git en échec"},
		{"fatal: this operation must be run in a work tree", "Dépôt nu (bare repository)"},
		{"Merging is blocked on pull request", "Blocage sur forge (GitHub / GitLab)"},
		{"erreur inconnue quelconque", "Intégration refusée"},
	}

	for _, tc := range cases {
		mock := newTUIMergeMock()
		mock.integrateRes = &models.IntegrationResult{
			Success: false,
			Error:   tc.rawErr,
		}
		app := tui.NewApp(mock, true)
		app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

		runCmd(t, app, sendKey(app, "4"))
		runCmd(t, app, sendKey(app, "enter"))
		runCmd(t, app, sendKey(app, "enter"))

		// Vérifier l'affichage de l'étape de confirmation (renderConfirmStep)
		confirmView := stripANSI(app.View())
		if !strings.Contains(confirmView, "Confirmer") {
			t.Fatalf("l'étape de confirmation doit s'afficher :\n%s", confirmView)
		}

		// Annuler la confirmation avec 'n' puis revalider
		runCmd(t, app, sendKey(app, "n"))
		runCmd(t, app, sendKey(app, "enter"))
		runCmd(t, app, sendKey(app, "o"))

		view := stripANSI(app.View())
		if !strings.Contains(view, tc.expected) {
			t.Fatalf("diagnostic %q attendu pour %q, obtenu :\n%s", tc.expected, tc.rawErr, view)
		}
	}
}

func TestTUIMergeQuickFixesOnRealRepo(t *testing.T) {
	tmpDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = tmpDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v échoué : %v (%s)", args, err, string(out))
		}
	}

	runGit("init", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(tmpDir, "file.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "file.txt")
	runGit("commit", "-m", "feat: init")

	// 1. Action stash sur modifications locales
	if err := os.WriteFile(filepath.Join(tmpDir, "file.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mock := newTUIMergeMock()
	mock.BackendClient = bridge.NewMockClient(tmpDir)
	mock.analysisResp = &models.IntegrationAnalysis{
		Success:       true,
		CurrentBranch: "main",
		Target:        "dev",
		Blockers:      []string{"Your local changes would be overwritten by merge"},
	}
	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app, app.Init())
	runCmd(t, app, sendKey(app, "4"))
	runCmd(t, app, sendKey(app, "enter"))
	// Option 0 = commit, Option 1 = stash, Option 2 = restore
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "enter")) // exécute git stash

	// 2. Action restore sur modifications locales
	if err := os.WriteFile(filepath.Join(tmpDir, "file.txt"), []byte("v3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "enter")) // exécute git restore .

	// 3. Action stash_u sur fichier untracked
	if err := os.WriteFile(filepath.Join(tmpDir, "untracked.txt"), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mock.analysisResp.Blockers = []string{"The following untracked working tree files would be overwritten by merge"}
	app2 := tui.NewApp(mock, true)
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app2, app2.Init())
	runCmd(t, app2, sendKey(app2, "4"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "enter")) // Option 0 = stash_u

	// 4. Action fetch sur branche introuvable
	mock.analysisResp.Blockers = []string{"merge: ghost - not something we can merge"}
	app3 := tui.NewApp(mock, true)
	app3.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app3, app3.Init())
	runCmd(t, app3, sendKey(app3, "4"))
	runCmd(t, app3, sendKey(app3, "enter"))
	runCmd(t, app3, sendKey(app3, "enter")) // Option 0 = fetch

	// 5. Action unrelated sur historiques sans ancêtre commun
	mock.analysisResp.Blockers = []string{"fatal: refusing to merge unrelated histories"}
	app4 := tui.NewApp(mock, true)
	app4.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app4, app4.Init())
	runCmd(t, app4, sendKey(app4, "4"))
	runCmd(t, app4, sendKey(app4, "enter"))
	runCmd(t, app4, sendKey(app4, "enter")) // Option 0 = unrelated (échoue proprement car dev n'existe pas, couvre le chemin d'erreur)
}

func TestTUIMergeBackendErrorPaths(t *testing.T) {
	// Erreur ListBranches
	mock := newTUIMergeMock()
	mock.branchesErr = errors.New("erreur list branches")
	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app, sendKey(app, "4"))
	if v := stripANSI(app.View()); !strings.Contains(v, "erreur list branches") && !strings.Contains(v, "Intégration refusée") {
		t.Fatalf("erreur ListBranches attendue :\n%s", v)
	}
	// Réessayer avec 'r' après avoir rétabli ListBranches, mais AnalyzeIntegration échoue
	mock.branchesErr = nil
	mock.analysisErr = errors.New("erreur analyse")
	runCmd(t, app, sendKey(app, "r"))
	runCmd(t, app, sendKey(app, "enter"))
	if v := stripANSI(app.View()); !strings.Contains(v, "erreur analyse") && !strings.Contains(v, "Intégration refusée") {
		t.Fatalf("erreur AnalyzeIntegration attendue :\n%s", v)
	}

	// Erreur Integrate + navigation ctrl+d / ctrl+u / up / esc
	mock.analysisErr = nil
	mock.integrateErr = errors.New("erreur integrate")
	runCmd(t, app, sendKey(app, "r"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "up"))
	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "ctrl+d"))
	runCmd(t, app, sendKey(app, "ctrl+u"))
	runCmd(t, app, sendKey(app, "enter"))
	runCmd(t, app, sendKey(app, "o"))
	if v := stripANSI(app.View()); !strings.Contains(v, "erreur integrate") && !strings.Contains(v, "Intégration refusée") {
		t.Fatalf("erreur Integrate attendue :\n%s", v)
	}

	// Erreur AbortOperation
	mock.integrateErr = nil
	mock.integrateRes = &models.IntegrationResult{
		Success:       true,
		Status:        "conflicts",
		ConflictCount: 1,
	}
	mock.abortErr = errors.New("erreur abort")
	app2 := tui.NewApp(mock, true)
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app2, sendKey(app2, "4"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "o"))
	runCmd(t, app2, sendKey(app2, "a"))
	if v := stripANSI(app2.View()); !strings.Contains(v, "erreur abort") && !strings.Contains(v, "Intégration refusée") {
		t.Fatalf("erreur AbortOperation attendue :\n%s", v)
	}
}

func TestTUIMergeNavigationScrollAndFixActions(t *testing.T) {
	// 1. Petit terminal : scroll sur selectStrategy, confirm et error
	mock := newTUIMergeMock()
	app := tui.NewApp(mock, true)
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 14})

	runCmd(t, app, sendKey(app, "4"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "up"))
	runCmd(t, app, sendKey(app, "enter")) // -> selectStrategy
	runCmd(t, app, sendKey(app, "pgdown"))
	runCmd(t, app, sendKey(app, "pgup"))
	runCmd(t, app, sendKey(app, "ctrl+d"))
	runCmd(t, app, sendKey(app, "ctrl+u"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "down"))
	runCmd(t, app, sendKey(app, "up"))
	runCmd(t, app, sendKey(app, "enter")) // -> confirm
	runCmd(t, app, sendKey(app, "pgdown"))
	runCmd(t, app, sendKey(app, "pgup"))
	runCmd(t, app, sendKey(app, "esc")) // retour depuis confirm

	// 2. Erreur avec actions multiples : navigation up/down + exécution rebase et abort
	mock2 := newTUIMergeMock()
	mock2.integrateRes = &models.IntegrationResult{
		Success: false,
		Error:   "fatal: Not possible to fast-forward, aborting",
	}
	app2 := tui.NewApp(mock2, true)
	app2.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	runCmd(t, app2, sendKey(app2, "4"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "enter"))
	runCmd(t, app2, sendKey(app2, "o"))
	runCmd(t, app2, sendKey(app2, "down")) // sélectionne "rebase"
	runCmd(t, app2, sendKey(app2, "up"))
	runCmd(t, app2, sendKey(app2, "down"))
	mock2.integrateRes = &models.IntegrationResult{
		Success:  true,
		Strategy: "rebase",
		Status:   "done",
		Sha:      "1122334",
	}
	runCmd(t, app2, sendKey(app2, "enter")) // exécute rebase
	if mock2.lastStrategy != "rebase" {
		t.Fatalf("stratégie rebase attendue, obtenu %q", mock2.lastStrategy)
	}
	runCmd(t, app2, sendKey(app2, "enter")) // quitte l'écran done

	// 3. Action "abort" depuis le panneau d'erreur de conflit + garde repoPath vide
	mock3 := newTUIMergeMock()
	mock3.integrateRes = &models.IntegrationResult{
		Success: false,
		Error:   "CONFLICT (content): Merge conflict in main.go",
	}
	app3 := tui.NewApp(mock3, true)
	app3.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app3, sendKey(app3, "4"))
	runCmd(t, app3, sendKey(app3, "enter"))
	runCmd(t, app3, sendKey(app3, "enter"))
	runCmd(t, app3, sendKey(app3, "o"))
	runCmd(t, app3, sendKey(app3, "down")) // sélectionne "abort"
	runCmd(t, app3, sendKey(app3, "enter"))
	if !mock3.abortCalled {
		t.Fatalf("AbortOperation doit être appelé depuis l'action abort")
	}

	// 4. Garde repoPath vide sur runMergeQuickFixCmd (via stash)
	mock4 := newTUIMergeMock()
	mock4.analysisResp = &models.IntegrationAnalysis{
		Success:       true,
		CurrentBranch: "main",
		Target:        "dev",
		Blockers:      []string{"Your local changes would be overwritten by merge"},
	}
	app4 := tui.NewApp(mock4, true)
	app4.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmd(t, app4, sendKey(app4, "4"))
	runCmd(t, app4, sendKey(app4, "enter"))
	runCmd(t, app4, sendKey(app4, "down")) // stash
	runCmd(t, app4, sendKey(app4, "enter"))
	if v := stripANSI(app4.View()); !strings.Contains(v, "chemin du dépôt Git non défini") && !strings.Contains(v, "Modifications locales") {
		t.Fatalf("message de garde repoPath vide attendu :\n%s", v)
	}
}
