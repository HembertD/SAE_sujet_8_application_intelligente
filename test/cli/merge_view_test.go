package cli_test

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
)

// --- Vue d'intégration de branches (#137) -------------------------------------------

func integrationClient() *fakeViewClient {
	return &fakeViewClient{
		branchesResp: &models.BranchListResponse{Success: true, Current: "feature",
			Local: []string{"feature", "main"}, Remote: []string{"origin/main"}},
		analysis: &models.IntegrationAnalysis{Success: true, CurrentBranch: "feature", Target: "main",
			Ahead: 1, Behind: 2, Recommended: "rebase", Reason: "Branche locale non publiée et historique linéaire."},
		integrateRes: &models.IntegrationResult{Success: true, Strategy: "rebase", Status: "done", Sha: "abc1234", Message: "Rebase terminé (abc1234)."},
	}
}

func runIntegrationFlow(t *testing.T, fc *fakeViewClient, status *models.RepoStatus, input string) string {
	t.Helper()
	ui.SetNotificationsEnabled(false)
	t.Cleanup(func() { ui.SetNotificationsEnabled(true) })
	return captureStdout(t, func() {
		views.ShowIntegrationFlow(bufio.NewReader(strings.NewReader(input)), fc, status)
	})
}

func TestIntegrationFlowRunsRecommendedStrategyAfterConfirmation(t *testing.T) {
	fc := integrationClient()
	out := flatText(runIntegrationFlow(t, fc, nil, "1\nB\no\n\n"))

	assertContains(t, out, "[1] 🌿 main", "[2] 🌿 origin/main", "Commits à intégrer : 2", "Commits propres : 1",
		"Recommandation : rebase", "Rebase (recommandé)", "Rebaser 'feature' sur 'main' ?", "Rebase terminé (abc1234).")
	if strings.Contains(out, "🌿 feature") {
		t.Errorf("la branche courante ne doit pas être proposée :\n%s", out)
	}
	if fc.integrateCalls != 1 || fc.lastIntegrateTarget != "main" || fc.lastStrategy != "rebase" {
		t.Errorf("Integrate attendu (main, rebase), obtenu %d (%q, %q)", fc.integrateCalls, fc.lastIntegrateTarget, fc.lastStrategy)
	}
}

func TestIntegrationFlowRequiresExplicitConfirmation(t *testing.T) {
	fc := integrationClient()
	out := flatText(runIntegrationFlow(t, fc, nil, "1\nM\nn\n\n"))

	assertContains(t, out, "Fusionner 'main' dans 'feature' ?", "Aucune opération n'a été lancée.")
	if fc.integrateCalls != 0 {
		t.Errorf("aucune opération Git sans confirmation, Integrate=%d", fc.integrateCalls)
	}
}

func TestIntegrationFlowWarnsBeforeRebasingPublishedBranch(t *testing.T) {
	fc := integrationClient()
	fc.analysis.CurrentPublished = true
	fc.analysis.Recommended = "merge"
	out := flatText(runIntegrationFlow(t, fc, nil, "1\nB\no\n\n"))

	assertContains(t, out, "publiée : oui", "Merge (recommandé)", "est déjà publiée : le rebase réécrit 1 commit(s)", "--force-with-lease")
	if fc.integrateCalls != 1 {
		t.Errorf("le rebase reste possible après avertissement et confirmation, Integrate=%d", fc.integrateCalls)
	}
}

func TestIntegrationFlowFastForwardDetail(t *testing.T) {
	fc := integrationClient()
	fc.analysis.Ahead, fc.analysis.CanFastForward, fc.analysis.Recommended = 0, true, "merge"
	fc.integrateRes = &models.IntegrationResult{Success: true, Status: "done", Sha: "def5678", FastForward: true, Message: "'main' intégrée par avance rapide (def5678)."}
	out := flatText(runIntegrationFlow(t, fc, nil, "1\nM\no\n\n"))

	assertContains(t, out, "Commits propres : 0", "Merge (recommandé)", "intégrée par avance rapide")
}

func TestIntegrationFlowShowsBlockersWithoutRunning(t *testing.T) {
	fc := integrationClient()
	fc.analysis.Blockers = []string{"Le répertoire de travail contient des modifications non commitées."}
	fc.analysis.Recommended = "none"
	out := flatText(runIntegrationFlow(t, fc, nil, "1\n\n"))

	assertContains(t, out, "Intégration Bloquée", "modifications non commitées")
	if fc.integrateCalls != 0 || strings.Contains(out, "Stratégie d'intégration") {
		t.Errorf("une intégration bloquée ne doit proposer ni lancer aucune stratégie :\n%s", out)
	}
}

func TestIntegrationFlowNothingToIntegrate(t *testing.T) {
	fc := integrationClient()
	fc.analysis.Behind, fc.analysis.Recommended = 0, "none"
	fc.analysis.Reason = "La branche 'feature' contient déjà tous les commits de 'main'."
	out := flatText(runIntegrationFlow(t, fc, nil, "1\n\n"))

	assertContains(t, out, "contient déjà tous les commits")
	if fc.integrateCalls != 0 {
		t.Errorf("rien à intégrer : aucune opération attendue")
	}
}

func TestIntegrationFlowConflictsOpenConflictScreen(t *testing.T) {
	fc := integrationClient()
	fc.integrateRes = &models.IntegrationResult{Success: true, Strategy: "merge", Status: "conflicts", ConflictCount: 1,
		Message: "1 fichier(s) en conflit : le merge est en pause en attendant leur résolution."}
	fc.conflictList = textConflictList("merge")
	out := flatText(runIntegrationFlow(t, fc, nil, "1\nM\no\n\nR\n"))

	assertContains(t, out, "le merge est en pause", "Ouverture de l'écran de résolution des conflits", "Résolution des conflits", "calcul.py")
	if fc.listConflictsCalls == 0 {
		t.Errorf("l'écran des conflits doit être ouvert directement après un merge en conflit")
	}
}

func TestIntegrationFlowRedirectsWhenOperationInProgress(t *testing.T) {
	fc := integrationClient()
	fc.conflictList = textConflictList("rebase")
	status := &models.RepoStatus{IsGitRepo: true, Branch: "feature", Operation: "rebase", ConflictCount: 1}
	out := flatText(runIntegrationFlow(t, fc, status, "\nR\n"))

	assertContains(t, out, "Le rebase est déjà en cours", "Résolution des conflits")
	if fc.listBranchesCalls != 0 || fc.listConflictsCalls == 0 {
		t.Errorf("une opération en cours doit mener à l'écran des conflits, ListBranches=%d ListConflicts=%d",
			fc.listBranchesCalls, fc.listConflictsCalls)
	}
}

func TestIntegrationFlowErrorsAndReturn(t *testing.T) {
	fc := integrationClient()
	fc.branchesResp, fc.branchesErr = nil, errors.New("pas un dépôt")
	assertContains(t, flatText(runIntegrationFlow(t, fc, nil, "\n")), "Branches Inaccessibles", "pas un dépôt")

	fc = integrationClient()
	fc.branchesResp.Local, fc.branchesResp.Remote = []string{"feature"}, nil
	assertContains(t, flatText(runIntegrationFlow(t, fc, nil, "\n")), "Aucune autre branche que 'feature'")

	fc = integrationClient()
	runIntegrationFlow(t, fc, nil, "R\n")
	if fc.analyzeCalls != 0 {
		t.Errorf("Retour ne doit rien analyser")
	}

	fc = integrationClient()
	fc.analysis, fc.analysisErr = nil, errors.New("branche introuvable")
	assertContains(t, flatText(runIntegrationFlow(t, fc, nil, "1\n\n")), "Analyse Impossible", "branche introuvable")

	fc = integrationClient()
	runIntegrationFlow(t, fc, nil, "1\nR\n")
	if fc.integrateCalls != 0 {
		t.Errorf("Retour au choix de stratégie ne doit rien lancer")
	}

	fc = integrationClient()
	fc.integrateRes, fc.integrateErr = nil, errors.New("Le répertoire de travail contient des modifications non commitées.")
	assertContains(t, flatText(runIntegrationFlow(t, fc, nil, "1\nB\no\n\n")), "Échec de l'Intégration", "non commitées")

	fc = integrationClient()
	fc.integrateRes = &models.IntegrationResult{Success: true, Status: "up_to_date", Message: "Rien à intégrer : la branche contient déjà 'main'."}
	assertContains(t, flatText(runIntegrationFlow(t, fc, nil, "1\nB\no\n\n")), "Rien à intégrer")
}

// --- Poursuite d'un rebase depuis l'écran des conflits ---------------------------------

func TestConflictFlowContinuesRebaseAfterConfirmation(t *testing.T) {
	list := &models.ConflictListResponse{Success: true, Operation: "rebase", InProgress: true}
	fc := &fakeViewClient{conflictList: list, continueRes: &models.IntegrationResult{Success: true, Status: "done", Sha: "aa11bb2"}}
	out := flatText(runConflictFlow(t, fc, "C\no\n\n"))

	assertContains(t, out, "[C] ▶️ Continuer le rebase", "Rebase terminé ! [SHA: aa11bb2]")
	if strings.Contains(out, "[F]") {
		t.Errorf("[F] (commit) ne doit pas être proposé pendant un rebase :\n%s", out)
	}
	if fc.continueCalls != 1 || fc.applyCommitCalls != 0 {
		t.Errorf("ContinueRebase attendu une fois sans commit, Continue=%d ApplyCommit=%d", fc.continueCalls, fc.applyCommitCalls)
	}
}

func TestConflictFlowContinueRebaseRefusalNextConflictsAndError(t *testing.T) {
	list := &models.ConflictListResponse{Success: true, Operation: "rebase", InProgress: true}

	fc := &fakeViewClient{conflictList: list}
	runConflictFlow(t, fc, "C\nn\n\nR\n")
	if fc.continueCalls != 0 {
		t.Errorf("aucune poursuite du rebase sans confirmation")
	}

	fc = &fakeViewClient{conflictList: list, continueRes: &models.IntegrationResult{Success: true, Status: "conflicts",
		Message: "1 fichier(s) en conflit : le rebase est en pause en attendant leur résolution."}}
	out := flatText(runConflictFlow(t, fc, "C\no\n\nR\n"))
	assertContains(t, out, "le rebase est en pause")
	if fc.listConflictsCalls < 2 {
		t.Errorf("l'écran doit se rafraîchir pour montrer les nouveaux conflits, ListConflicts=%d", fc.listConflictsCalls)
	}

	fc = &fakeViewClient{conflictList: list, continueErr: errors.New("Conflits non résolus : a.txt.")}
	assertContains(t, flatText(runConflictFlow(t, fc, "C\no\n\nR\n")), "Échec du Rebase", "Conflits non résolus")

	// Tant qu'il reste des conflits, [C] n'est pas proposé.
	fc = &fakeViewClient{conflictList: textConflictList("rebase")}
	if out := flatText(runConflictFlow(t, fc, "R\n")); strings.Contains(out, "[C] ▶️") {
		t.Errorf("[C] ne doit pas être proposé tant qu'il reste des conflits :\n%s", out)
	}
}

// --- Simulation (--mockInterface) ---------------------------------------------------

func TestMockClientSimulatesBranchIntegration(t *testing.T) {
	m := bridge.NewMockClient(t.TempDir())
	m.SimulateDelay = false

	branches, err := m.ListBranches()
	if err != nil || branches.Current != "interface-cli" || len(branches.Local) == 0 {
		t.Fatalf("branches simulées inattendues : %+v (%v)", branches, err)
	}
	if a, _ := m.AnalyzeIntegration("main"); a.Recommended != "none" || a.Behind != 0 {
		t.Errorf("main est déjà intégrée en simulation : %+v", a)
	}
	if a, _ := m.AnalyzeIntegration("origin/main"); !a.CanFastForward || a.Recommended != "merge" {
		t.Errorf("origin/main doit s'intégrer en avance rapide : %+v", a)
	}
	if a, _ := m.AnalyzeIntegration("inconnue"); len(a.Blockers) == 0 {
		t.Errorf("une branche inconnue doit être bloquée")
	}
	if a, _ := m.AnalyzeIntegration("interface-cli"); len(a.Blockers) == 0 {
		t.Errorf("la branche courante doit être bloquée")
	}
	if _, err := m.Integrate("dev", "squash"); err == nil {
		t.Errorf("une stratégie inconnue doit être refusée")
	}
	if res, err := m.Integrate("main", "merge"); err != nil || res.Status != "up_to_date" {
		t.Errorf("main : up_to_date attendu, obtenu %+v (%v)", res, err)
	}
	if res, err := m.Integrate("dev", "merge"); err != nil || res.Status != "done" || res.FastForward {
		t.Errorf("dev : merge terminé attendu, obtenu %+v (%v)", res, err)
	}
	if _, err := m.ContinueRebase(); err == nil {
		t.Errorf("aucun rebase en cours : ContinueRebase doit échouer")
	}

	// Rebase en conflit, résolu puis poursuivi.
	res, err := m.Integrate("feature/oauth", "rebase")
	if err != nil || res.Status != "conflicts" || res.ConflictCount != 1 {
		t.Fatalf("rebase en conflit attendu, obtenu %+v (%v)", res, err)
	}
	if st, _ := m.GetRepoStatus(); st.Operation != "rebase" || st.ConflictCount != 1 {
		t.Errorf("statut mock attendu rebase/1, obtenu %+v", st)
	}
	if _, err := m.Integrate("dev", "merge"); err == nil {
		t.Errorf("une 2e intégration doit être refusée pendant le rebase")
	}
	if _, err := m.ContinueRebase(); err == nil {
		t.Errorf("ContinueRebase doit être refusé tant qu'il reste des conflits")
	}
	if _, err := m.ApplyConflict("src/auth/login.py", "def login():\n    pass\n"); err != nil {
		t.Fatalf("ApplyConflict : %v", err)
	}
	if res, err := m.ContinueRebase(); err != nil || res.Status != "done" {
		t.Errorf("rebase terminé attendu, obtenu %+v (%v)", res, err)
	}
	if st, _ := m.GetRepoStatus(); st.HasOperationInProgress() {
		t.Errorf("plus aucune opération attendue après le rebase, statut %+v", st)
	}

	// Merge en conflit : alimente l'écran des conflits simulé.
	m2 := bridge.NewMockClient(t.TempDir())
	m2.SimulateDelay = false
	if res, _ := m2.Integrate("feature/oauth", "merge"); res.Status != "conflicts" || res.ConflictCount != 2 {
		t.Errorf("merge en conflit attendu avec 2 fichiers, obtenu %+v", res)
	}
	if list, _ := m2.ListConflicts(); list.Operation != "merge" || len(list.Conflicts) != 2 {
		t.Errorf("l'écran des conflits doit voir le merge simulé, obtenu %+v", list)
	}

	m3 := bridge.NewMockClient(t.TempDir())
	m3.CustomError = errors.New("panne")
	if _, err := m3.ListBranches(); err == nil {
		t.Errorf("CustomError doit être propagée")
	}
}

func TestBridgeClientDelegatesIntegrationToMock(t *testing.T) {
	c := bridge.NewBackendClient(t.TempDir(), true, false)
	if b, err := c.ListBranches(); err != nil || b.Current == "" {
		t.Errorf("ListBranches via BridgeClient : %+v (%v)", b, err)
	}
	if a, err := c.AnalyzeIntegration("dev"); err != nil || a.Behind == 0 {
		t.Errorf("AnalyzeIntegration via BridgeClient : %+v (%v)", a, err)
	}
	if r, err := c.Integrate("dev", "merge"); err != nil || r.Status != "done" {
		t.Errorf("Integrate via BridgeClient : %+v (%v)", r, err)
	}
	if _, err := c.ContinueRebase(); err == nil {
		t.Errorf("ContinueRebase via BridgeClient sans rebase doit échouer")
	}
}

// --- Décodage côté PythonClient ------------------------------------------------------

func TestPythonClientIntegrationActionsDecodeAndErrors(t *testing.T) {
	t.Setenv("PYTHON_BIN", os.Getenv("PYTHON_BIN"))
	newClient := func(t *testing.T, stdout string, exitCode int) *bridge.PythonClient {
		root := t.TempDir()
		py := filepath.Join(root, "fake_py")
		if runtime.GOOS == "windows" {
			py += ".exe"
		}
		writeFakePython(t, py, stdout, exitCode)
		if err := bridge.WritePythonBinSetting(root, py); err != nil {
			t.Fatal(err)
		}
		return bridge.NewPythonClientWithAppRoot(root, root)
	}

	ok := newClient(t, `{"success": true, "current": "feature", "local": ["feature", "main"], "remote": ["origin/main"],`+
		` "current_branch": "feature", "target": "main", "ahead": 1, "behind": 2, "can_fast_forward": false,`+
		` "current_published": true, "uses_merge_commits": false, "blockers": [], "recommended": "merge", "reason": "publiée",`+
		` "strategy": "merge", "status": "conflicts", "conflict_count": 3, "message": "en pause"}`, 0)
	if b, err := ok.ListBranches(); err != nil || b.Current != "feature" || len(b.Local) != 2 || b.Remote[0] != "origin/main" {
		t.Errorf("ListBranches mal décodé : %+v (%v)", b, err)
	}
	if a, err := ok.AnalyzeIntegration("main"); err != nil || a.Behind != 2 || !a.CurrentPublished || a.Recommended != "merge" {
		t.Errorf("AnalyzeIntegration mal décodé : %+v (%v)", a, err)
	}
	if r, err := ok.Integrate("main", "merge"); err != nil || r.Status != "conflicts" || r.ConflictCount != 3 {
		t.Errorf("Integrate mal décodé : %+v (%v)", r, err)
	}
	if r, err := ok.ContinueRebase(); err != nil || r.Message != "en pause" {
		t.Errorf("ContinueRebase mal décodé : %+v (%v)", r, err)
	}

	refused := newClient(t, `{"success": false, "error": "Un merge est déjà en cours."}`, 0)
	if _, err := refused.ListBranches(); err == nil || !strings.Contains(err.Error(), "déjà en cours") {
		t.Errorf("refus ListBranches attendu en erreur : %v", err)
	}
	if _, err := refused.AnalyzeIntegration("main"); err == nil {
		t.Errorf("refus AnalyzeIntegration attendu en erreur")
	}
	if res, err := refused.Integrate("main", "merge"); err == nil || res == nil || res.Success {
		t.Errorf("un refus d'Integrate ne doit jamais passer pour un succès : %+v (%v)", res, err)
	}
	if _, err := newClient(t, `{"success": false}`, 0).ContinueRebase(); err == nil || !strings.Contains(err.Error(), "sans préciser") {
		t.Errorf("refus sans message attendu : %v", err)
	}
	if _, err := newClient(t, `pas du json`, 0).Integrate("main", "merge"); err == nil {
		t.Errorf("une réponse non JSON doit être une erreur")
	}
	if _, err := newClient(t, ``, 1).ListBranches(); err == nil {
		t.Errorf("un échec du processus Python doit être une erreur")
	}
}
