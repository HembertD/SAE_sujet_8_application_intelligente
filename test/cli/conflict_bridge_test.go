package cli_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
)

func TestMockClientSimulatesMergeConflicts(t *testing.T) {
	m := bridge.NewMockClient(t.TempDir())
	m.SimulateDelay = false

	if st, _ := m.GetRepoStatus(); st.HasOperationInProgress() {
		t.Fatalf("le merge simulé ne doit apparaître qu'après ouverture de l'écran, statut %+v", st)
	}
	list, err := m.ListConflicts()
	if err != nil || !list.InProgress || list.Operation != "merge" || len(list.Conflicts) != 3 || list.MergeMessage == "" {
		t.Fatalf("merge simulé inattendu : %+v (%v)", list, err)
	}
	if st, _ := m.GetRepoStatus(); st.Operation != "merge" || st.ConflictCount != 3 {
		t.Errorf("statut mock attendu merge/3, obtenu %+v", st)
	}

	if _, err := m.ResolveConflict("assets/logo.png"); err == nil {
		t.Errorf("pas de proposition IA attendue pour un binaire")
	}
	if _, err := m.ResolveConflict("absent.py"); err == nil {
		t.Errorf("un fichier hors conflit doit être refusé")
	}
	prop, err := m.ResolveConflict("src/auth/login.py")
	if err != nil || len(prop.Sections) != 1 || prop.ResolvedFullContent == "" {
		t.Fatalf("proposition mock inattendue : %+v (%v)", prop, err)
	}
	if _, err := m.ApplyConflict("src/auth/login.py", "<<<<<<< HEAD\nx\n>>>>>>> b\n"); err == nil {
		t.Errorf("un contenu avec marqueurs doit être refusé")
	}
	if res, _ := m.ApplyCommit("msg"); res.Success {
		t.Errorf("le commit doit être refusé tant qu'il reste des conflits")
	}
	if _, err := m.TakeSide("docs/old_api.md", "both"); err == nil {
		t.Errorf("side invalide attendu en erreur")
	}
	if res, err := m.TakeSide("docs/old_api.md", "theirs"); err != nil || res.Result != "deleted" {
		t.Errorf("garder la version entrante d'un fichier supprimé doit le supprimer : %+v (%v)", res, err)
	}
	if res, err := m.TakeSide("assets/logo.png", "ours"); err != nil || res.Result != "kept" {
		t.Errorf("TakeSide ours attendu kept : %+v (%v)", res, err)
	}
	if _, err := m.TakeSide("assets/logo.png", "ours"); err == nil {
		t.Errorf("un fichier déjà résolu ne doit plus être en conflit")
	}
	if _, err := m.ApplyConflict("src/auth/login.py", prop.ResolvedFullContent); err != nil {
		t.Errorf("ApplyConflict mock échoué : %v", err)
	}
	if _, err := m.ApplyConflict("src/auth/login.py", prop.ResolvedFullContent); err == nil {
		t.Errorf("un second ApplyConflict sur un fichier résolu doit échouer")
	}
	if res, err := m.ApplyCommit("Merge"); err != nil || !res.Success {
		t.Fatalf("le commit doit terminer le merge simulé : %+v (%v)", res, err)
	}
	if list, _ := m.ListConflicts(); list.InProgress || list.Operation != "none" || list.MergeMessage != "" {
		t.Errorf("plus aucune opération attendue après le commit : %+v", list)
	}
	if _, err := m.AbortOperation(); err == nil {
		t.Errorf("annuler sans opération en cours doit échouer")
	}
}

func TestMockClientCustomRebaseAndAbort(t *testing.T) {
	m := bridge.NewMockClient(t.TempDir())
	m.SimulateDelay = false
	m.CustomConflicts = &models.ConflictListResponse{
		Operation:    "rebase",
		MergeMessage: "pick abc",
		Conflicts:    []models.ConflictFile{{Path: "a.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1}},
	}
	list, _ := m.ListConflicts()
	if list.Operation != "rebase" || list.MergeMessage != "pick abc" || len(list.Conflicts) != 1 {
		t.Fatalf("état personnalisé ignoré : %+v", list)
	}
	if _, err := m.TakeSide("a.py", "ours"); err == nil || !strings.Contains(err.Error(), "rebase") {
		t.Errorf("TakeSide doit être refusé pendant un rebase : %v", err)
	}
	if res, err := m.AbortOperation(); err != nil || !res.Success {
		t.Fatalf("AbortOperation mock échoué : %+v (%v)", res, err)
	}
	if list, _ := m.ListConflicts(); list.InProgress || len(list.Conflicts) != 0 {
		t.Errorf("rien ne doit rester après l'annulation : %+v", list)
	}

	mErr := bridge.NewMockClient(t.TempDir())
	mErr.CustomError = os.ErrPermission
	if _, err := mErr.ListConflicts(); err == nil {
		t.Errorf("CustomError doit être propagé par ListConflicts")
	}
	if _, err := mErr.ResolveConflict("a"); err == nil {
		t.Errorf("CustomError doit être propagé par ResolveConflict")
	}
	if _, err := mErr.ApplyConflict("a", "b"); err == nil {
		t.Errorf("CustomError doit être propagé par ApplyConflict")
	}
	if _, err := mErr.TakeSide("a", "ours"); err == nil {
		t.Errorf("CustomError doit être propagé par TakeSide")
	}
	if _, err := mErr.AbortOperation(); err == nil {
		t.Errorf("CustomError doit être propagé par AbortOperation")
	}
}

func TestBridgeClientDelegatesConflictActionsToMock(t *testing.T) {
	appRoot := t.TempDir()
	client := bridge.NewBackendClientWithAppRoot(appRoot, appRoot, true, false)
	list, err := client.ListConflicts()
	if err != nil || len(list.Conflicts) != 3 {
		t.Fatalf("ListConflicts via BridgeClient : %+v (%v)", list, err)
	}
	if _, err := client.ResolveConflict("assets/logo.png"); err == nil {
		t.Errorf("ResolveConflict via BridgeClient doit refuser un binaire")
	}
	if _, err := client.ApplyConflict("absent", "x"); err == nil {
		t.Errorf("ApplyConflict via BridgeClient doit refuser un fichier hors conflit")
	}
	if res, err := client.TakeSide("assets/logo.png", "theirs"); err != nil || !res.Success {
		t.Errorf("TakeSide via BridgeClient : %+v (%v)", res, err)
	}
	if res, err := client.AbortOperation(); err != nil || !res.Success {
		t.Errorf("AbortOperation via BridgeClient : %+v (%v)", res, err)
	}
}

func TestPythonClientConflictActionsDecodeAndErrors(t *testing.T) {
	// WritePythonBinSetting modifie aussi PYTHON_BIN du processus : on le
	// restaure en fin de test pour ne pas casser les tests suivants.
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

	ok := newClient(t, `{"success": true, "operation": "merge", "in_progress": true, "merge_message": "Merge branch 'f'",`+
		` "conflicts": [{"path": "a.py", "conflict_type": "both_modified", "resolution_supported": true, "is_binary": false, "reason": "", "section_count": 2}],`+
		` "file_path": "a.py", "sections": [{"section_index": 0, "start_line": 1, "end_line": 5, "ours": "o", "theirs": "t", "resolved_code": "r", "explanation": "e"}],`+
		` "resolved_full_content": "r\n", "message": "fait", "result": "deleted"}`, 0)
	list, err := ok.ListConflicts()
	if err != nil || list.Operation != "merge" || list.MergeMessage != "Merge branch 'f'" || len(list.Conflicts) != 1 || list.Conflicts[0].SectionCount != 2 {
		t.Errorf("ListConflicts mal décodé : %+v (%v)", list, err)
	}
	prop, err := ok.ResolveConflict("a.py")
	if err != nil || len(prop.Sections) != 1 || prop.Sections[0].ResolvedCode != "r" || prop.ResolvedFullContent != "r\n" {
		t.Errorf("ResolveConflict mal décodé : %+v (%v)", prop, err)
	}
	if res, err := ok.ApplyConflict("a.py", strings.Repeat("x", 40000)); err != nil || res.Message != "fait" {
		t.Errorf("ApplyConflict (contenu > limite d'une ligne de commande Windows) : %+v (%v)", res, err)
	}
	if res, err := ok.TakeSide("a.py", "ours"); err != nil || res.Result != "deleted" {
		t.Errorf("TakeSide mal décodé : %+v (%v)", res, err)
	}
	if res, err := ok.AbortOperation(); err != nil || !res.Success {
		t.Errorf("AbortOperation mal décodé : %+v (%v)", res, err)
	}

	for _, tc := range []struct {
		name, stdout string
		exitCode     int
		wantMsg      string
	}{
		{"refus_metier", `{"success": false, "error": "refus du backend"}`, 0, "refus du backend"},
		{"refus_sans_message", `{"success": false}`, 0, ""},
		{"json_invalide", "not-json", 0, ""},
		{"exit_non_nul", "crash", 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t, tc.stdout, tc.exitCode)
			_, errList := c.ListConflicts()
			_, errResolve := c.ResolveConflict("a.py")
			_, errApply := c.ApplyConflict("a.py", "x")
			_, errSide := c.TakeSide("a.py", "ours")
			_, errAbort := c.AbortOperation()
			for name, e := range map[string]error{"ListConflicts": errList, "ResolveConflict": errResolve, "ApplyConflict": errApply, "TakeSide": errSide, "AbortOperation": errAbort} {
				if e == nil {
					t.Errorf("%s doit échouer (%s)", name, tc.name)
				} else if tc.wantMsg != "" && !strings.Contains(e.Error(), tc.wantMsg) {
					t.Errorf("%s : message %q attendu, obtenu %q", name, tc.wantMsg, e.Error())
				}
			}
		})
	}
}

// --- Bout en bout : vrai dépôt Git en conflit, vrai backend Python (MOCK_AI), vraie vue ---

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v échoué : %v (%s)", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// createMergeConflictRepo crée un dépôt où « git merge feature » laisse calcul.py
// en conflit (modifié des deux côtés) et renvoie le SHA de HEAD avant le merge.
func createMergeConflictRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init")
	gitCmd(t, dir, "config", "user.name", "Test")
	gitCmd(t, dir, "config", "user.email", "test@example.com")
	gitCmd(t, dir, "config", "core.autocrlf", "false")
	write := func(content string) {
		if err := os.WriteFile(filepath.Join(dir, "calcul.py"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("def calcul(x):\n    return x + 1\n")
	gitCmd(t, dir, "add", "calcul.py")
	gitCmd(t, dir, "commit", "-m", "chore: commit commun")
	base := gitCmd(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

	gitCmd(t, dir, "checkout", "-b", "feature")
	write("def calcul(x):\n    return x * 10\n")
	gitCmd(t, dir, "commit", "-am", "feat: branche entrante")

	gitCmd(t, dir, "checkout", base)
	write("def calcul(x):\n    return x + 42\n")
	gitCmd(t, dir, "commit", "-am", "fix: branche courante")
	head := gitCmd(t, dir, "rev-parse", "HEAD")

	cmd := exec.Command("git", "merge", "feature")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("le merge aurait dû produire un conflit : %s", out)
	}
	return dir, head
}

func realConflictClient(t *testing.T, repoDir string) bridge.BackendClient {
	t.Helper()
	appRoot := bridge.FindAppRoot()
	if _, err := bridge.ResolvePythonBin(appRoot); err != nil {
		t.Skipf("pas d'interpréteur Python pour le backend réel : %v", err)
	}
	t.Setenv("GITELLIGENCE_IGNORE_REPO_ENV", "1")
	t.Setenv("MOCK_AI", "true")
	t.Setenv("MOCK_AI_SCENARIO", "normal")
	t.Setenv("MOCK_INTERFACE", "false")
	t.Setenv("USE_DOCKER_LLM", "false")
	return bridge.NewBackendClientWithAppRoot(repoDir, appRoot, false, true)
}

func TestConflictFlowRealMergeResolvedByAIThenCommitted(t *testing.T) {
	repoDir, headBefore := createMergeConflictRepo(t)
	client := realConflictClient(t, repoDir)
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	status, err := client.GetRepoStatus()
	if err != nil || status.Operation != "merge" || status.ConflictCount != 1 || status.MergeMessage == "" {
		t.Fatalf("statut réel inattendu : %+v (%v)", status, err)
	}

	// [1] calcul.py → [I] proposition → [V] + « o » → liste vide → [F] message de Git + « o ».
	out := captureStdout(t, func() {
		views.ShowConflictFlow(bufio.NewReader(strings.NewReader("1\nI\nV\no\n\nF\n\no\n\n")), client, status)
	})
	assertContains(t, out, "calcul.py", "Proposition de l'IA", "Tous les conflits sont résolus", "Le merge terminé")

	parents := strings.Fields(gitCmd(t, repoDir, "rev-list", "--parents", "-n", "1", "HEAD"))
	if len(parents) != 3 || parents[1] != headBefore {
		t.Fatalf("un vrai commit de merge à 2 parents est attendu (1er = %s), obtenu %v", headBefore, parents)
	}
	if msg := gitCmd(t, repoDir, "log", "-1", "--format=%s"); !strings.HasPrefix(msg, "Merge branch 'feature'") {
		t.Errorf("le message préparé par Git doit être utilisé, obtenu %q", msg)
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
		t.Errorf("MERGE_HEAD doit être supprimé après le commit de merge")
	}
	data, _ := os.ReadFile(filepath.Join(repoDir, "calcul.py"))
	if strings.Contains(string(data), "<<<<<<<") || !strings.Contains(string(data), "def calcul") {
		t.Errorf("calcul.py doit contenir la résolution sans marqueurs, obtenu %q", data)
	}
	if st := gitCmd(t, repoDir, "status", "--porcelain"); st != "" {
		t.Errorf("le dépôt doit être propre après le merge, obtenu %q", st)
	}
}

func TestConflictFlowRealMergeTakeSideThenAbort(t *testing.T) {
	repoDir, headBefore := createMergeConflictRepo(t)
	client := realConflictClient(t, repoDir)
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	// [1] → [T] garder la version entrante + « o », puis [X] annuler le merge + « o ».
	out := captureStdout(t, func() {
		views.ShowConflictFlow(bufio.NewReader(strings.NewReader("1\nT\no\n\nX\no\n\n")), client, nil)
	})
	assertContains(t, out, "la version entrante conservée", "annulé")

	if head := gitCmd(t, repoDir, "rev-parse", "HEAD"); head != headBefore {
		t.Errorf("l'annulation doit laisser HEAD inchangé (%s), obtenu %s", headBefore, head)
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
		t.Errorf("MERGE_HEAD doit être supprimé après l'annulation")
	}
	data, _ := os.ReadFile(filepath.Join(repoDir, "calcul.py"))
	if string(data) != "def calcul(x):\n    return x + 42\n" {
		t.Errorf("le fichier doit revenir à la version d'avant le merge, obtenu %q", data)
	}
}

func TestConflictFlowRealCommitFlowBlockedDuringConflict(t *testing.T) {
	repoDir, _ := createMergeConflictRepo(t)
	client := realConflictClient(t, repoDir)
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	status, err := client.GetRepoStatus()
	if err != nil {
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("o\n\n")), client, status)
	})
	assertContains(t, out, "Conflits Non Résolus")
	data, _ := os.ReadFile(filepath.Join(repoDir, "calcul.py"))
	if !strings.Contains(string(data), "<<<<<<<") {
		t.Fatalf("le fichier doit rester en conflit")
	}
	if unmerged := gitCmd(t, repoDir, "diff", "--name-only", "--diff-filter=U"); unmerged != "calcul.py" {
		t.Errorf("calcul.py ne doit pas avoir été indexé avec ses marqueurs, fichiers en conflit : %q", unmerged)
	}
}
