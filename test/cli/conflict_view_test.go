package cli_test

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
)

// Tests de l'écran de résolution des conflits (option [3]) avec un faux client :
// on vérifie surtout qu'aucune action qui modifie le dépôt n'est appelée sans
// confirmation explicite, et que chaque action reçoit les bons arguments.

// conflictANSI retire les couleurs et déplacements de curseur du terminal
// pour comparer le texte affiché.
var conflictANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func stripANSI(s string) string { return conflictANSI.ReplaceAllString(s, "") }

// flatText retire aussi les bordures et retours à la ligne des cartes, pour
// vérifier une phrase même quand la carte l'a coupée sur plusieurs lignes.
func flatText(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(stripANSI(s), "│", " ")), " ")
}

func textConflictList(op string) *models.ConflictListResponse {
	return &models.ConflictListResponse{
		Success:      true,
		Operation:    op,
		InProgress:   true,
		MergeMessage: "Merge branch 'feature'",
		Conflicts: []models.ConflictFile{
			{Path: "calcul.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1},
		},
	}
}

func fakeProposal() *models.ConflictResolution {
	return &models.ConflictResolution{
		Success:  true,
		FilePath: "calcul.py",
		Sections: []models.ConflictSection{{
			SectionIndex: 0, StartLine: 1, EndLine: 5,
			Ours:         "    return x + 42\n",
			Theirs:       "    return x * 10\n",
			ResolvedCode: "    return (x + 42) * 10\n",
			Explanation:  "Combine les deux modifications.",
		}},
		ResolvedFullContent: "def calcul(x):\n    return (x + 42) * 10\n",
	}
}

func runConflictFlow(t *testing.T, fc *fakeViewClient, input string) string {
	t.Helper()
	ui.SetNotificationsEnabled(false)
	t.Cleanup(func() { ui.SetNotificationsEnabled(true) })
	return captureStdout(t, func() {
		views.ShowConflictFlow(bufio.NewReader(strings.NewReader(input)), fc, nil)
	})
}

// stubEditor remplace l'éditeur externe par une fonction qui réécrit le fichier.
func stubEditor(t *testing.T, edit func(path string) error) {
	t.Helper()
	orig := views.OpenEditor
	views.OpenEditor = edit
	t.Cleanup(func() { views.OpenEditor = orig })
}

func assertContains(t *testing.T, output string, expected ...string) {
	t.Helper()
	for _, e := range expected {
		if !strings.Contains(output, e) {
			t.Errorf("sortie sans %q :\n%s", e, output)
		}
	}
}

func TestConflictFlowNothingInProgress(t *testing.T) {
	fc := &fakeViewClient{conflictList: &models.ConflictListResponse{Success: true, Operation: "none"}}
	out := runConflictFlow(t, fc, "\n")
	assertContains(t, out, "rien à résoudre")
	if fc.applyCommitCalls+fc.abortCalls+fc.takeSideCalls+fc.applyConflictCalls != 0 {
		t.Errorf("aucune action ne doit modifier le dépôt sans opération en cours")
	}
}

func TestConflictFlowListError(t *testing.T) {
	fc := &fakeViewClient{conflictListErr: errors.New("pas un dépôt")}
	out := runConflictFlow(t, fc, "\n")
	assertContains(t, out, "Conflits Inaccessibles", "pas un dépôt")
}

func TestConflictFlowShowsFilesAndProposalWithoutWriting(t *testing.T) {
	fc := &fakeViewClient{
		conflictList: &models.ConflictListResponse{
			Success: true, Operation: "merge", InProgress: true,
			Conflicts: []models.ConflictFile{
				{Path: "calcul.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1},
				{Path: "logo.png", ConflictType: "both_modified", IsBinary: true, Reason: "fichier binaire"},
				{Path: "old.md", ConflictType: "deleted_by_them", Reason: "suppression"},
			},
		},
		resolution: fakeProposal(),
	}
	// Ouvre calcul.py, demande la proposition, [V] puis refus de la confirmation,
	// [R] refuse la proposition, [R] retour liste, [R] retour menu.
	out := runConflictFlow(t, fc, "1\nI\nV\n\nR\nR\nR\n")

	assertContains(t, out,
		"Opération en cours", "calcul.py", "logo.png", "old.md",
		"fichier binaire : garder une des deux versions",
		"modifié de votre côté, supprimé en entrée",
		"Ma version", "return x + 42", "Version entrante", "return x * 10",
		"Proposition de l'IA", "return (x + 42) * 10", "Combine les deux modifications.",
		"Rien n'a été écrit.", "Proposition refusée",
	)
	if fc.resolveCalls != 1 {
		t.Errorf("ResolveConflict attendu une fois, appelé %d fois", fc.resolveCalls)
	}
	if fc.applyConflictCalls != 0 {
		t.Errorf("ApplyConflict ne doit jamais être appelé sans confirmation, appelé %d fois", fc.applyConflictCalls)
	}
}

func TestConflictFlowAppliesAIProposalAfterConfirmation(t *testing.T) {
	fc := &fakeViewClient{
		conflictList:     textConflictList("merge"),
		resolution:       fakeProposal(),
		applyConflictRes: &models.ActionResult{Success: true, Message: "calcul.py résolu"},
	}
	out := runConflictFlow(t, fc, "1\nI\nV\no\n\nR\n")
	assertContains(t, out, "calcul.py résolu")
	if fc.applyConflictCalls != 1 || fc.lastAppliedPath != "calcul.py" {
		t.Fatalf("ApplyConflict attendu une fois sur calcul.py, obtenu %d (%q)", fc.applyConflictCalls, fc.lastAppliedPath)
	}
	if fc.lastAppliedContent != fakeProposal().ResolvedFullContent {
		t.Errorf("contenu appliqué inattendu : %q", fc.lastAppliedContent)
	}
}

func TestConflictFlowAppliesEditedProposal(t *testing.T) {
	edited := "def calcul(x):\n    return x + 42  # gardé à la main\n"
	stubEditor(t, func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != fakeProposal().ResolvedFullContent {
			t.Errorf("l'éditeur doit recevoir la proposition de l'IA, reçu %q", string(data))
		}
		return os.WriteFile(path, []byte(edited), 0644)
	})
	fc := &fakeViewClient{
		conflictList:     textConflictList("merge"),
		resolution:       fakeProposal(),
		applyConflictRes: &models.ActionResult{Success: true, Message: "ok"},
	}
	out := runConflictFlow(t, fc, "1\nI\nE\nV\no\n\nR\n")
	assertContains(t, out, "Version modifiée prise en compte", "Appliquer votre version modifiée")
	if fc.lastAppliedContent != edited {
		t.Errorf("le contenu modifié doit être appliqué, obtenu %q", fc.lastAppliedContent)
	}
}

func TestConflictFlowRefusesEditedContentWithMarkers(t *testing.T) {
	stubEditor(t, func(path string) error {
		return os.WriteFile(path, []byte("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> feature\n"), 0644)
	})
	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolution: fakeProposal()}
	out := runConflictFlow(t, fc, "1\nI\nE\nV\nR\nR\nR\n")
	assertContains(t, out, "marqueurs de conflit", "Marqueurs de Conflit Restants")
	if fc.applyConflictCalls != 0 {
		t.Errorf("un contenu avec marqueurs ne doit pas être envoyé, ApplyConflict appelé %d fois", fc.applyConflictCalls)
	}
}

func TestConflictFlowEditorFailureAndUnchangedContent(t *testing.T) {
	calls := 0
	stubEditor(t, func(path string) error {
		calls++
		if calls == 1 {
			return errors.New("éditeur introuvable")
		}
		return nil // ferme sans rien changer
	})
	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolution: fakeProposal()}
	// 1er [E] : échec ; 2e [E] : rien changé (Entrée pour confirmer l'enregistrement) ; [R] x3.
	out := runConflictFlow(t, fc, "1\nI\nE\nE\n\nR\nR\nR\n")
	assertContains(t, out, "Éditeur Indisponible", "éditeur introuvable", "Aucune modification : la proposition est inchangée.")
	if fc.applyConflictCalls != 0 {
		t.Errorf("rien ne doit être appliqué, ApplyConflict appelé %d fois", fc.applyConflictCalls)
	}
}

func TestConflictFlowLaunchesRealExternalEditor(t *testing.T) {
	// Vrai processus externe comme éditeur (copie du binaire de test qui se
	// ferme sans rien modifier) : vérifie le lancement via EDITOR et l'attente.
	editor := filepath.Join(t.TempDir(), "fake_editor")
	if runtime.GOOS == "windows" {
		editor += ".exe"
	}
	writeFakePython(t, editor, "", 0)
	t.Setenv("GIT_EDITOR", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", `"`+editor+`"`)

	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolution: fakeProposal()}
	out := runConflictFlow(t, fc, "1\nI\nE\n\nR\nR\nR\n")
	assertContains(t, out, "fake_editor", "Aucune modification : la proposition est inchangée.")
	if strings.Contains(out, "Éditeur Indisponible") {
		t.Errorf("l'éditeur externe aurait dû se lancer :\n%s", out)
	}

	t.Setenv("EDITOR", filepath.Join(t.TempDir(), "editeur-absent"))
	out = runConflictFlow(t, fc, "1\nI\nE\nR\nR\nR\n")
	assertContains(t, out, "Éditeur Indisponible", "EDITOR")
}

func TestConflictFlowAIErrorAndApplyError(t *testing.T) {
	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolveErr: errors.New("ollama injoignable")}
	out := runConflictFlow(t, fc, "1\nI\nR\nR\n")
	assertContains(t, out, "Proposition IA Indisponible", "ollama injoignable")

	fc2 := &fakeViewClient{
		conflictList:     textConflictList("merge"),
		resolution:       fakeProposal(),
		applyConflictErr: errors.New("plus en conflit"),
	}
	out2 := runConflictFlow(t, fc2, "1\nI\nV\no\nR\nR\nR\n")
	assertContains(t, out2, "Échec de la Résolution", "plus en conflit")
}

func TestConflictFlowTakeSideOnBinaryRequiresConfirmation(t *testing.T) {
	fc := &fakeViewClient{
		conflictList: &models.ConflictListResponse{
			Success: true, Operation: "merge", InProgress: true,
			Conflicts: []models.ConflictFile{{Path: "logo.png", ConflictType: "both_modified", IsBinary: true}},
		},
		takeSideRes: &models.ActionResult{Success: true, Result: "kept", Message: "logo.png résolu"},
	}
	// [I] n'existe pas pour un binaire ; [O] puis refus ; [T] puis accord.
	out := runConflictFlow(t, fc, "1\nI\nO\nn\nT\no\n\nR\n")
	assertContains(t, out, "Choix non reconnu.", "Rien n'a été modifié.", "logo.png résolu")
	if fc.resolveCalls != 0 {
		t.Errorf("aucune proposition IA pour un binaire, ResolveConflict appelé %d fois", fc.resolveCalls)
	}
	if fc.takeSideCalls != 1 || fc.lastSide != "theirs" || fc.lastSidePath != "logo.png" {
		t.Errorf("TakeSide attendu une fois (logo.png, theirs), obtenu %d (%q, %q)", fc.takeSideCalls, fc.lastSidePath, fc.lastSide)
	}
}

func TestConflictFlowTakeSideLabelsDeletionAndError(t *testing.T) {
	fc := &fakeViewClient{
		conflictList: &models.ConflictListResponse{
			Success: true, Operation: "merge", InProgress: true,
			Conflicts: []models.ConflictFile{{Path: "old.md", ConflictType: "deleted_by_them"}},
		},
		takeSideErr: errors.New("refus git"),
	}
	out := runConflictFlow(t, fc, "1\nO\no\nR\nR\n")
	assertContains(t, out, "Garder la version entrante (supprimer le fichier)", "Échec de la Résolution", "refus git")
	if fc.lastSide != "ours" {
		t.Errorf("[O] doit envoyer ours, reçu %q", fc.lastSide)
	}
}

func TestConflictFlowRebaseHidesTakeSideAndFinish(t *testing.T) {
	list := textConflictList("rebase")
	list.Conflicts = append(list.Conflicts, models.ConflictFile{Path: "logo.png", IsBinary: true})
	fc := &fakeViewClient{conflictList: list}
	out := runConflictFlow(t, fc, "1\nO\nR\nF\n\n2\n\nR\n")
	assertContains(t, out, "Git inverse", "Choix non reconnu.", "git rebase --continue", "ne peut pas être résolu ici pendant un rebase")
	if strings.Contains(out, "[O]") || strings.Contains(out, "[F]") {
		t.Errorf("[O] et [F] ne doivent pas être proposés pendant un rebase :\n%s", out)
	}
	if fc.takeSideCalls != 0 || fc.applyCommitCalls != 0 {
		t.Errorf("aucune action ne doit être lancée pendant un rebase, TakeSide=%d ApplyCommit=%d", fc.takeSideCalls, fc.applyCommitCalls)
	}
}

func TestConflictFlowFinishUsesGitMergeMessage(t *testing.T) {
	list := &models.ConflictListResponse{Success: true, Operation: "merge", InProgress: true, MergeMessage: "Merge branch 'feature'"}
	fc := &fakeViewClient{conflictList: list, applyRes: &models.ActionResult{Success: true, Sha: "abc1234"}}
	out := runConflictFlow(t, fc, "F\n\no\n\n")
	assertContains(t, out, "Tous les conflits sont résolus", "Le merge terminé", "abc1234")
	if fc.applyCommitCalls != 1 || fc.lastCommitMessage != "Merge branch 'feature'" {
		t.Errorf("ApplyCommit attendu avec le message de Git, obtenu %d (%q)", fc.applyCommitCalls, fc.lastCommitMessage)
	}
}

func TestConflictFlowFinishCustomMessageCancelAndFailure(t *testing.T) {
	list := &models.ConflictListResponse{Success: true, Operation: "cherry-pick", InProgress: true}
	fc := &fakeViewClient{conflictList: list, applyRes: &models.ActionResult{Success: false, Error: "commit refusé"}}
	// 1. Message perso puis refus de confirmation ; 2. échec du commit ; 3. retour.
	out := runConflictFlow(t, fc, "F\nmon message\nn\n\nF\nautre\no\n\nR\n")
	assertContains(t, out, "Aucun commit n'a été créé.", "Échec du Commit", "commit refusé", "le cherry-pick")
	if fc.applyCommitCalls != 1 || fc.lastCommitMessage != "autre" {
		t.Errorf("ApplyCommit attendu une seule fois avec « autre », obtenu %d (%q)", fc.applyCommitCalls, fc.lastCommitMessage)
	}
}

func TestConflictFlowFinishNotOfferedWhileConflictsRemain(t *testing.T) {
	fc := &fakeViewClient{conflictList: textConflictList("merge")}
	out := runConflictFlow(t, fc, "F\nR\n")
	assertContains(t, out, "Choix non reconnu.", "Votre choix (1/X/R)")
	if strings.Contains(out, "[F]") {
		t.Error("[F] ne doit pas être proposé tant qu'il reste des conflits")
	}
	if fc.applyCommitCalls != 0 {
		t.Errorf("aucun commit tant qu'il reste des conflits, ApplyCommit appelé %d fois", fc.applyCommitCalls)
	}
}

func TestConflictFlowAbortRequiresConfirmation(t *testing.T) {
	fc := &fakeViewClient{
		conflictList: textConflictList("merge"),
		abortRes:     &models.ActionResult{Success: true, Message: "merge annulé"},
	}
	out := runConflictFlow(t, fc, "X\n\n\nX\no\n\n")
	assertContains(t, out, "Rien n'a été annulé.", "merge annulé")
	if fc.abortCalls != 1 {
		t.Errorf("AbortOperation attendu une seule fois (après « o »), appelé %d fois", fc.abortCalls)
	}

	fcErr := &fakeViewClient{conflictList: textConflictList("merge"), abortErr: errors.New("abort impossible")}
	outErr := runConflictFlow(t, fcErr, "X\no\n\nR\n")
	assertContains(t, outErr, "Échec de l'Annulation", "abort impossible")
}

func TestConflictFlowInvalidChoices(t *testing.T) {
	fc := &fakeViewClient{conflictList: textConflictList("merge")}
	out := runConflictFlow(t, fc, "9\nZ\nR\n")
	if strings.Count(out, "Choix non reconnu.") != 2 {
		t.Errorf("deux saisies invalides attendues :\n%s", out)
	}
}

func TestCommitFlowRedirectsToConflictScreen(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)
	fc := &fakeViewClient{diffResp: &models.DiffResponse{}}
	status := &models.RepoStatus{IsGitRepo: true, Operation: "merge", ConflictCount: 2}
	out := captureStdout(t, func() {
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("\n")), fc, status)
	})
	assertContains(t, flatText(out), "Conflits Non Résolus", "2 fichier(s) en conflit", "option [3] Résoudre les conflits")
	if fc.stageAllCalls != 0 || fc.generateCommitCalls != 0 {
		t.Errorf("le flux commit ne doit ni indexer ni générer pendant un conflit (stage=%d, gen=%d)", fc.stageAllCalls, fc.generateCommitCalls)
	}
}

func TestCommitFlowTreatsBackendRefusalAsError(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)
	fcStage := &fakeViewClient{
		diffResp: &models.DiffResponse{},
		stageRes: &models.ActionResult{Success: false, Error: "conflits"},
	}
	fcApply := &fakeViewClient{
		diffResp:   &models.DiffResponse{Files: []models.DiffFile{{Path: "a.go", Status: "M"}}},
		commitProp: &models.CommitProposal{Success: true, Type: "feat", Subject: "ok"},
		applyRes:   &models.ActionResult{Success: false, Error: "commit refusé"},
	}
	fcPush := &fakeViewClient{
		diffResp:   &models.DiffResponse{Files: []models.DiffFile{{Path: "a.go", Status: "M"}}},
		commitProp: &models.CommitProposal{Success: true, Type: "feat", Subject: "ok"},
		applyRes:   &models.ActionResult{Success: true, Sha: "abc"},
		pushRes:    &models.ActionResult{Success: false, Error: "rejeté"},
	}
	out := captureStdout(t, func() {
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("o\n\n")), fcStage, nil)
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("V\n\n")), fcApply, nil)
		views.ShowCommitFlow(bufio.NewReader(strings.NewReader("V\no\n\n")), fcPush, nil)
	})
	assertContains(t, out, "Erreur lors de l'indexation", "conflits", "Échec du Commit", "commit refusé", "Échec du Push", "rejeté")
	if strings.Count(out, "Commit créé avec succès") != 1 {
		t.Errorf("seul le 3e flux crée un commit, annonces trouvées : %d", strings.Count(out, "Commit créé avec succès"))
	}
	if fcStage.generateCommitCalls != 0 {
		t.Errorf("aucune génération après un refus d'indexation, appelée %d fois", fcStage.generateCommitCalls)
	}
}

func TestMainMenuShowsConflictEntry(t *testing.T) {
	fc := &fakeViewClient{cfgResp: &models.ConfigResponse{}}
	status := &models.RepoStatus{IsGitRepo: true, Branch: "main", Operation: "merge", ConflictCount: 3}
	var choice string
	out := captureStdout(t, func() {
		choice = views.ShowMainMenu(bufio.NewReader(strings.NewReader("3\n")), fc, status)
	})
	if choice != "3" {
		t.Errorf("ShowMainMenu = %q, attendu 3", choice)
	}
	plain := stripANSI(out)
	assertContains(t, plain, "[3] ⚔️  Résoudre les conflits", "[4] 🔀 Intégrer une branche",
		"[5] 🚀 Créer une Pull Request", "[6] 🔍 Review de branche / PR (IA)",
		"[7] ⚙️  Configuration", "[8] 🚪 Quitter", "Votre choix (1-8)",
		"Le merge en cours : 3 fichier(s) en conflit → option [3]", "Opération en cours : merge")
}

func TestEditorCommandPriorityAndQuotes(t *testing.T) {
	t.Setenv("GIT_EDITOR", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", `"C:\Program Files\Editor\code.exe" --wait`)
	if got := views.EditorCommand(); len(got) != 2 || got[0] != `C:\Program Files\Editor\code.exe` || got[1] != "--wait" {
		t.Errorf("EDITOR avec guillemets mal découpé : %q", got)
	}
	t.Setenv("VISUAL", "vim")
	if got := views.EditorCommand(); len(got) != 1 || got[0] != "vim" {
		t.Errorf("VISUAL doit primer sur EDITOR, obtenu %q", got)
	}
	t.Setenv("GIT_EDITOR", "nano -w")
	if got := views.EditorCommand(); len(got) != 2 || got[0] != "nano" {
		t.Errorf("GIT_EDITOR doit primer, obtenu %q", got)
	}
	t.Setenv("GIT_EDITOR", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	if got := views.EditorCommand(); len(got) != 1 || got[0] == "" {
		t.Errorf("un éditeur par défaut est attendu, obtenu %q", got)
	}
	if got := views.SplitCommandLine(`  a  "b c"   ""  d`); len(got) != 4 || got[1] != "b c" || got[2] != "" {
		t.Errorf("SplitCommandLine inattendu : %q", got)
	}
}

// --- Revue #112 : refus métier du backend, progression et sélecteur ---------

func TestConflictWriteActionsTreatBackendRefusalAsError(t *testing.T) {
	refusals := map[string]*models.ActionResult{
		"refus avec erreur":  {Success: false, Error: "refusé par le backend"},
		"refus avec message": {Success: false, Message: "refusé par le backend"},
		"réponse vide":       nil,
	}
	for name, refusal := range refusals {
		want := "refusé par le backend"
		if refusal == nil {
			want = "le backend a refusé l'opération sans préciser la raison"
		}

		// [V] Appliquer la proposition : le fichier ne doit pas être annoncé résolu.
		apply := &fakeViewClient{conflictList: textConflictList("merge"), resolution: fakeProposal(), applyConflictRes: refusal}
		out := runConflictFlow(t, apply, "1\nI\nV\no\nR\nR\nR\n")
		assertContains(t, flatText(out), "Échec de la Résolution", want)
		if apply.applyConflictCalls != 1 || strings.Contains(out, "Proposition refusée") == false {
			t.Errorf("%s / apply : appels=%d, la proposition doit rester ouverte après l'échec", name, apply.applyConflictCalls)
		}

		// [O] Garder ma version.
		side := &fakeViewClient{conflictList: textConflictList("merge"), takeSideRes: refusal}
		out = runConflictFlow(t, side, "1\nO\no\nR\nR\n")
		assertContains(t, flatText(out), "Impossible de garder cette version", want)
		if side.takeSideCalls != 1 {
			t.Errorf("%s / take-side : appels=%d", name, side.takeSideCalls)
		}

		// [X] Annuler le merge : l'écran ne doit pas se fermer comme si c'était fait.
		abort := &fakeViewClient{conflictList: textConflictList("merge"), abortRes: refusal}
		out = runConflictFlow(t, abort, "X\no\n\nR\n")
		assertContains(t, flatText(out), "Échec de l'Annulation", want)
		if abort.abortCalls != 1 || strings.Count(out, "Fichiers et actions") < 2 {
			t.Errorf("%s / abort : appels=%d, l'écran doit rester ouvert après l'échec", name, abort.abortCalls)
		}
	}
}

func TestConflictProposalShowsLiveProgressAndMetrics(t *testing.T) {
	proposal := fakeProposal()
	proposal.Metrics = &models.GenerationMetrics{Model: "gemma4:26b", TotalTokens: 512, PromptTokens: 400, CompletionTokens: 112, DurationMs: 2300}
	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolution: proposal}

	out := stripANSI(runConflictFlow(t, fc, "1\nI\nR\nR\nR\n"))

	assertContains(t, out, "Métriques IA", "512", "Proposition de l'IA", "Combine les deux modifications.")
	if fc.resolveCalls != 1 {
		t.Errorf("ResolveConflictWithProgress attendu une fois, appelé %d fois", fc.resolveCalls)
	}
}

func TestConflictProposalFailureReportsMetricsBeforeFailure(t *testing.T) {
	failed := &models.ConflictResolution{Success: false, Error: "réponse invalide après retry",
		Metrics: &models.GenerationMetrics{TotalTokens: 77, DurationMs: 1500}}
	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolution: failed}

	out := stripANSI(runConflictFlow(t, fc, "1\nI\nR\nR\n"))

	assertContains(t, flatText(out), "Proposition IA Indisponible", "réponse invalide après retry", "Tokens consommés : 77", "menu [5] Configuration")
	if strings.Contains(out, "Que faire") || fc.applyConflictCalls != 0 {
		t.Error("une proposition en échec ne doit jamais être proposée à l'application")
	}
}

func TestConflictMenusUseSelectorLayout(t *testing.T) {
	fc := &fakeViewClient{conflictList: textConflictList("merge"), resolution: fakeProposal()}
	out := stripANSI(runConflictFlow(t, fc, "1\nI\nR\nR\nR\n"))
	assertContains(t, out,
		"Fichiers et actions :", "[1] 📄 calcul.py", "[X] 🛑 Annuler le merge", "[R] 🚪 Retour au menu principal",
		"Résoudre calcul.py :", "[I] 🤖 Demander une proposition", "[O] ⬅️  Garder ma version", "[T] ➡️  Garder la version entrante",
		"Proposition pour calcul.py :", "[V] ✅ Appliquer la proposition de l'IA", "[E] ✏️  Modifier le fichier complet",
		"Votre choix (1/X/R)", "Votre choix (I/O/T/R)", "Votre choix (V/E/O/T/R)")
}

func TestRenderMenuLinesHighlightsSelectionAndDetail(t *testing.T) {
	items := []ui.MenuItem{
		{Key: "1", Label: "📄 a.py", Detail: "modifié des deux côtés"},
		{Key: "R", Label: "Retour", Detail: ""},
	}
	first := stripANSI(strings.Join(ui.RenderMenuLines("Fichiers", items, 0), "\n"))
	assertContains(t, first, "╭─ Fichiers", "Naviguer : [↑/↓] ou touche", "❯ [1] 📄 a.py", "modifié des deux côtés", "╰")
	second := stripANSI(strings.Join(ui.RenderMenuLines("Fichiers", items, 1), "\n"))
	if !strings.Contains(second, "❯ [R] Retour") || strings.Contains(second, "❯ [1]") {
		t.Errorf("la sélection doit suivre l'index :\n%s", second)
	}
	// Sans détail, la barre du bas reprend le libellé de l'entrée sélectionnée.
	if !strings.Contains(second, "│  Retour") {
		t.Errorf("libellé attendu dans la barre de détail :\n%s", second)
	}
}

func TestSelectMenuItemTextModeEdgeCases(t *testing.T) {
	items := []ui.MenuItem{{Key: "1", Label: "a"}, {Key: "2", Label: "b"}, {Key: "V", Label: "valider"}}
	var got string
	var err error
	out := stripANSI(captureStdout(t, func() {
		got, err = ui.SelectMenuItem(bufio.NewReader(strings.NewReader("\nv\n")), "Menu", items, 9, "")
	}))
	if err != nil || got != "V" {
		t.Errorf("minuscule acceptée attendue : (%q, %v)", got, err)
	}
	assertContains(t, out, "Votre choix (1-2/V)")

	withNullStdout(t, func() {
		_, err = ui.SelectMenuItem(bufio.NewReader(strings.NewReader("")), "Menu", items, 0, "")
	})
	if err == nil {
		t.Error("une entrée fermée doit renvoyer une erreur")
	}
	if _, err := ui.SelectMenuItem(bufio.NewReader(strings.NewReader("")), "Menu", nil, 0, ""); err == nil {
		t.Error("un menu vide doit renvoyer une erreur")
	}
}

func TestApplyMenuKeysKeyboardNavigation(t *testing.T) {
	items := []ui.MenuItem{{Key: "1"}, {Key: "2"}, {Key: "V"}, {Key: "R"}}
	cases := []struct {
		name     string
		input    string
		start    int
		cancel   string
		selected int
		key      string
		done     bool
	}{
		{"touche puis Entrée dans la même lecture", "2\r", 0, "R", 1, "2", true},
		{"touche seule : déplace sans valider", "v", 0, "R", 2, "", false},
		{"Entrée valide la sélection courante", "\n", 2, "R", 2, "V", true},
		{"flèche bas", "\x1b[B", 0, "R", 1, "", false},
		{"flèche haut bornée en haut", "\x1b[A", 0, "R", 0, "", false},
		{"Fin puis bornes", "\x1b[F", 0, "R", 3, "", false},
		{"Début", "\x1b[H", 3, "R", 0, "", false},
		{"j et k", "jjk", 0, "R", 1, "", false},
		{"Échap annule", "\x1b", 1, "R", 1, "R", true},
		{"q annule", "q", 1, "R", 1, "R", true},
		{"Ctrl+C annule", "\x03", 1, "R", 1, "R", true},
		{"Échap sans entrée d'annulation : ignoré", "\x1b", 1, "", 1, "", false},
		{"touche inconnue ignorée", "z", 1, "R", 1, "", false},
		{"flèches puis Entrée dans la même lecture", "\x1b[F\x1b[A\r", 0, "R", 2, "V", true},
		{"séquence tronquée ignorée", "\x1b[", 1, "R", 1, "", false},
	}
	for _, c := range cases {
		selected, key, done := ui.ApplyMenuKeys([]byte(c.input), items, c.start, c.cancel)
		if selected != c.selected || key != c.key || done != c.done {
			t.Errorf("%s : obtenu (%d, %q, %v), attendu (%d, %q, %v)", c.name, selected, key, done, c.selected, c.key, c.done)
		}
	}

	// Une entrée dont la touche est Q ou J reste sélectionnable par sa touche.
	withQ := []ui.MenuItem{{Key: "J"}, {Key: "Q"}}
	if sel, key, done := ui.ApplyMenuKeys([]byte("q\r"), withQ, 0, "J"); sel != 1 || key != "Q" || !done {
		t.Errorf("touche Q propre au menu : (%d, %q, %v)", sel, key, done)
	}
	if sel, _, _ := ui.ApplyMenuKeys([]byte("j"), withQ, 1, "J"); sel != 0 {
		t.Errorf("touche J propre au menu : sélection %d", sel)
	}
}

func (f *fakeViewClient) ListPRBranches() (*models.PRBranchesResponse, error) {
	return &models.PRBranchesResponse{Success: true, CurrentBranch: "feat/demo", DefaultBase: "dev", BaseBranches: []string{"dev"}}, nil
}
func (f *fakeViewClient) GeneratePR(string, string) (*models.PRProposal, error) {
	return &models.PRProposal{Success: true, Title: "feat: demo", Body: "## Contexte\nDemo"}, nil
}
func (f *fakeViewClient) GeneratePRWithProgress(b, fb string, _ func(models.GenerationProgress)) (*models.PRProposal, error) {
	return f.GeneratePR(b, fb)
}
func (f *fakeViewClient) CreatePR(models.CreatePRRequest) (*models.CreatePRResponse, error) {
	return &models.CreatePRResponse{Success: true, URL: "https://github.com/example/repo/pull/1"}, nil
}
