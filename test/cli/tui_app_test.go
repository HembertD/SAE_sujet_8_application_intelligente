package cli_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func runCmdDepth(t *testing.T, m *tui.AppModel, cmd tea.Cmd, depth int) {
	t.Helper()
	if cmd == nil || depth > 3 {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runCmdDepth(t, m, c, depth+1)
		}
		return
	}
	_, next := m.Update(msg)
	if next != nil && depth < 2 {
		if b, ok := next().(tea.BatchMsg); ok && len(b) > 0 {
			runCmdDepth(t, m, b[0], depth+1)
		}
	}
}

func runCmd(t *testing.T, m *tui.AppModel, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runCmd(t, m, c)
		}
		return
	}
	_, next := m.Update(msg)
	if next != nil {
		_ = next
	}
}

func sendKey(m *tui.AppModel, key string) tea.Cmd {
	var msg tea.KeyMsg
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyMsg{Type: tea.KeyShiftTab}
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case "ctrl+s":
		msg = tea.KeyMsg{Type: tea.KeyCtrlS}
	case "ctrl+u":
		msg = tea.KeyMsg{Type: tea.KeyCtrlU}
	case "ctrl+r":
		msg = tea.KeyMsg{Type: tea.KeyCtrlR}
	case "ctrl+k":
		msg = tea.KeyMsg{Type: tea.KeyCtrlK}
	case "ctrl+o":
		msg = tea.KeyMsg{Type: tea.KeyCtrlO}
	case "ctrl+t":
		msg = tea.KeyMsg{Type: tea.KeyCtrlT}
	case "ctrl+c":
		msg = tea.KeyMsg{Type: tea.KeyCtrlC}
	case "backspace":
		msg = tea.KeyMsg{Type: tea.KeyBackspace}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	_, cmd := m.Update(msg)
	return cmd
}

func TestBubbleTeaAppNavigationPaletteThemeAndHelpModal(t *testing.T) {
	fc := &fakeViewClient{
		repoStatus:  &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/gitelligence", Branch: "dev", StagedCount: 2, UnstagedCount: 1},
		cfgResp:     &models.ConfigResponse{OllamaBaseURL: "http://localhost:11434", OllamaModel: "gemma4:26b", TimeoutS: 300, EnableNotifications: true},
		pingResp:    &models.PingResponse{Reachable: true, LatencyMs: 12, InstalledModels: []string{"gemma4:26b"}},
		commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "abc1234", Message: "feat: tui workbench"}}},
	}
	app := tui.NewApp(fc, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())

	home := stripANSI(app.View())
	for _, want := range []string{
		"GITELLIGENCE",
		"[1]", "◆ Commit IA",
		"[2]", "◇ Release Notes",
		"[3]", "⇄ Conflits Git",
		"[6]", "⎇ Créer une PR",
		"[7]", "🔍 Review PR",
		"[8]", "⚙ Configuration",
		"Ctrl+K",
		"gemma4:26b",
		"12ms",
	} {
		if !strings.Contains(home, want) {
			t.Errorf("écran d'accueil sans %q :\n%s", want, home)
		}
	}

	// Palette unique Antigravity Cobalt
	if app.ActiveThemeID() != "antigravity" {
		t.Fatalf("thème initial = %q, attendu antigravity", app.ActiveThemeID())
	}

	// Palette de commandes Ctrl+K -> filtre -> exécution
	sendKey(app, "ctrl+k")
	if out := stripANSI(app.View()); !strings.Contains(out, "Palette de Commandes") {
		t.Errorf("palette de commandes attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Modale d'aide '?'
	sendKey(app, "?")
	if out := stripANSI(app.View()); !strings.Contains(out, "Raccourcis Clavier Gitelligence") {
		t.Errorf("modale d'aide attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Mode compact (80x24) : toutes les sections principales visibles sans rognage
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	compact := strings.Join(strings.Fields(stripANSI(app.View())), " ")
	for _, want := range []string{"Workbench", "◆ Commit IA", "◇ Release Notes", "⇄ Conflits Git", "[6] ⎇ Créer une PR", "[7] 🔍 Review PR", "[8] ⚙ Configuration", "Ctrl+K"} {
		if !strings.Contains(compact, want) {
			t.Errorf("layout compact 80x24 sans %q :\n%s", want, compact)
		}
	}

	// Bascule directe 1-4 depuis un studio (ex: ouvrir [4], puis '2' vers Release Notes)
	runCmd(t, app, sendKey(app, "8"))
	if out := stripANSI(app.View()); !strings.Contains(out, "1. Configurer l'IA") {
		t.Errorf("studio Config attendu :\n%s", out)
	}
	runCmd(t, app, sendKey(app, "2"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Release Notes Studio") {
		t.Errorf("bascule directe '2' depuis Config vers Release Notes attendue :\n%s", out)
	}
	sendKey(app, "esc")
	sendKey(app, "esc")

	// Palette Ctrl+K exécutant cfg:env dès l'accueil (doit ouvrir l'assistant IA étape Connexion)
	sendKey(app, "ctrl+k")
	for _, ch := range []string{"p", "a", "r", "a", "m"} {
		sendKey(app, ch)
	}
	runCmd(t, app, sendKey(app, "enter"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Assistant Configuration IA") {
		t.Errorf("cfg:env depuis palette Ctrl+K attendu :\n%s", out)
	}
	sendKey(app, "esc")
	sendKey(app, "esc")

	// Ouvrir la Configuration avec son nouveau raccourci [8].
	cmd := sendKey(app, "8")
	if cmd == nil {
		t.Error("la touche '8' doit lancer la Configuration")
	}
}

func TestBubbleTeaConfigStudioBentoAndInteractions(t *testing.T) {
	fc := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "main"},
		cfgResp: &models.ConfigResponse{
			OllamaBaseURL:       "http://localhost:11434",
			OllamaModel:         "gemma4:26b",
			TimeoutS:            120,
			DockerLLM:           false,
			EnableNotifications: true,
			MockAI:              true,
		},
		dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
		pingResp:          &models.PingResponse{Reachable: true, LatencyMs: 14, InstalledModels: []string{"gemma4:26b", "mistral:latest"}},
		saveCfgRes:        &models.ActionResult{Success: true, Message: "Configuration sauvegardée"},
	}

	app := tui.NewApp(fc, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())

	// Ouvrir [7] Configuration : 4 parcours clairs
	runCmd(t, app, sendKey(app, "8"))
	cfgView := stripANSI(app.View())
	for _, want := range []string{
		"1. Configurer l'IA",
		"2. Docker Ollama",
		"3. Environnement Python",
		"4. Préférences & Dépôt",
		"[T] Tester IA",
		"[L] Modèle",
	} {
		if !strings.Contains(cfgView, want) {
			t.Errorf("studio Configuration sans %q :\n%s", want, cfgView)
		}
	}

	// [T] Ping Ollama : affiche la latence, l'URL testée et le raccourci [L] Choisir modèle
	runCmd(t, app, sendKey(app, "t"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Connexion réussie (14 ms)") || !strings.Contains(out, "http://localhost:11434") || !strings.Contains(out, "[L] Choisir modèle") {
		t.Errorf("résultat ping enrichi attendu :\n%s", out)
	}
	// [L] depuis la modale Ping ouvre directement le sélecteur sans second ping
	sendKey(app, "l")
	if out := stripANSI(app.View()); !strings.Contains(out, "Choisir le Modèle IA") || !strings.Contains(out, "mistral:latest") {
		t.Errorf("ouverture directe du sélecteur de modèle depuis Ping attendue :\n%s", out)
	}
	// Filtre flou '/' + validation directe sur Entrée sans double Entrée
	sendKey(app, "/")
	for _, r := range "mis" {
		sendKey(app, string(r))
	}
	runCmd(t, app, sendKey(app, "enter"))
	if fc.lastSavedModel != "mistral:latest" {
		t.Errorf("modèle sauvegardé = %q, attendu mistral:latest", fc.lastSavedModel)
	}

	// [L] -> option intégrée "✎ Saisir manuellement un modèle…" -> saisie libre + Entrée
	runCmd(t, app, sendKey(app, "l"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Saisir manuellement un modèle") {
		t.Errorf("option de saisie manuelle attendue dans le sélecteur [L] :\n%s", out)
	}
	sendKey(app, "down") // mistral:latest
	sendKey(app, "down") // ✎ Saisir manuellement un modèle…
	sendKey(app, "enter")
	sendKey(app, "ctrl+u")
	for _, r := range "qwen2.5-coder:14b" {
		sendKey(app, string(r))
	}
	runCmd(t, app, sendKey(app, "enter"))
	if fc.lastSavedModel != "qwen2.5-coder:14b" {
		t.Errorf("modèle saisi manuellement = %q, attendu qwen2.5-coder:14b", fc.lastSavedModel)
	}

	// Chemin 1 : Entrée sur "1. Configurer l'IA" -> Étape 1 (Mode) -> Étape 2 (Connexion) -> Étape 3 (Modèle)
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Assistant Configuration IA") || !strings.Contains(out, "Serveur Ollama") {
		t.Errorf("étape 1 Assistant IA attendue :\n%s", out)
	}
	sendKey(app, "enter") // Étape 2 : Connexion (URL + Timeout)
	sendKey(app, "ctrl+u")
	for _, r := range "ftp://bad-host:11434" {
		sendKey(app, string(r))
	}
	sendKey(app, "ctrl+s")
	if out := stripANSI(app.View()); !strings.Contains(out, "Protocole non supporté") {
		t.Errorf("erreur de validation inline attendue pour URL invalide :\n%s", out)
	}
	sendKey(app, "ctrl+u")
	for _, r := range "10.22.28.190:11434/" {
		sendKey(app, string(r))
	}
	runCmd(t, app, sendKey(app, "ctrl+s"))
	if fc.lastSavedBaseURL != "http://10.22.28.190:11434" {
		t.Errorf("URL normalisée attendue http://10.22.28.190:11434, obtenu %q", fc.lastSavedBaseURL)
	}

	// Chemin 2 : Docker Ollama
	sendKey(app, "d")
	if out := stripANSI(app.View()); !strings.Contains(out, "Docker Ollama") || !strings.Contains(out, "Activer et démarrer") {
		t.Errorf("vue Docker attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Ping injoignable -> bouton [M] Modifier l'IA ouvre directement l'assistant étape Connexion
	fc.pingResp = &models.PingResponse{Reachable: false, Error: "connection refused"}
	runCmd(t, app, sendKey(app, "t"))
	if out := stripANSI(app.View()); !strings.Contains(out, "[M] Modifier l'IA") {
		t.Errorf("raccourci [M] Modifier l'IA attendu sur ping injoignable :\n%s", out)
	}
	sendKey(app, "m")
	if out := stripANSI(app.View()); !strings.Contains(out, "Assistant Configuration IA") {
		t.Errorf("accès direct à l'assistant IA depuis ping injoignable attendu :\n%s", out)
	}
	sendKey(app, "esc")
}

func TestBubbleTeaCommitReleaseNotesAndConflictViews(t *testing.T) {
	longPatch := "@@ -1,1 +1,20 @@\n-old\n" + strings.Repeat("+line\n", 20)
	fc := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "dev", StagedCount: 2},
		cfgResp:    &models.ConfigResponse{OllamaModel: "gemma4:26b"},
		diffResp: &models.DiffResponse{Files: []models.DiffFile{
			{Path: "main.go", Status: "M", Added: 20, Removed: 1, Patch: longPatch},
			{Path: "second.go", Status: "A", Added: 2, Removed: 0, Patch: "@@ -0,0 +1,2 @@\n+new\n+two\n"},
		}},
		commitProp:  &models.CommitProposal{Success: true, Type: "feat", Scope: "tui", Subject: "interface opencode", Body: "refonte complète"},
		applyRes:    &models.ActionResult{Success: true, Sha: "a1b2c3d"},
		commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "222", Tag: "v2.0", Message: "feat: v2"}, {Sha: "111", Tag: "v1.0", Message: "init"}}},
		rnResp:      &models.ReleaseNotesResponse{Success: true, Markdown: "# v2.0\n- Nouvelle interface TUI"},
		conflictList: &models.ConflictListResponse{
			Success: true, Operation: "merge", InProgress: true,
			Conflicts: []models.ConflictFile{{Path: "app.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1}},
		},
		resolution: fakeProposal(),
	}

	app := tui.NewApp(fc, false)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())

	// 1. Release Notes [2] : sélection départ -> arrivée
	runCmd(t, app, sendKey(app, "2"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Étape 1/2 — Choisissez le commit de DÉPART") {
		t.Errorf("sélecteur de commits Release Notes attendu :\n%s", out)
	}
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Étape 2/2 — Choisissez le commit d'ARRIVÉE") {
		t.Errorf("étape 2 Release Notes attendue :\n%s", out)
	}

	// 2. Conflits [3]
	sendKey(app, "esc")
	sendKey(app, "esc")
	runCmd(t, app, sendKey(app, "3"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Résolution des Conflits Git") || !strings.Contains(out, "app.py") {
		t.Errorf("liste des conflits attendue :\n%s", out)
	}
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "[I] ◆ Proposition IA") {
		t.Errorf("actions fichier conflit attendues :\n%s", out)
	}

	// 3. Commit IA [1] : inspection immédiate du diff, changement de fichier, puis génération manuelle [G]
	sendKey(app, "esc")
	sendKey(app, "esc")
	runCmd(t, app, sendKey(app, "1"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Fichiers Indexés (Staged)") || !strings.Contains(out, "main.go") || !strings.Contains(out, "Visionneuse Diff Unifié") || !strings.Contains(out, "+line") {
		t.Errorf("écran d'inspection diff initial Commit IA attendu :\n%s", out)
	}
	sendKey(app, "down")
	if out := stripANSI(app.View()); !strings.Contains(out, "second.go") || !strings.Contains(out, "+new") {
		t.Errorf("sélection du second fichier second.go avec diff attendu :\n%s", out)
	}
	runCmdDepth(t, app, sendKey(app, "g"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "Proposition Conventional Commit") {
		t.Errorf("proposition Conventional Commit attendue après [G] :\n%s", out)
	}
}

func TestBubbleTeaRepoSwitcherModalAndPropagation(t *testing.T) {
	fc1 := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo-un", Branch: "main"},
		cfgResp:    &models.ConfigResponse{OllamaModel: "gemma4:26b"},
	}
	fc2 := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo-deux", Branch: "feat/autre", StagedCount: 3},
		cfgResp:    &models.ConfigResponse{OllamaModel: "gemma4:26b"},
	}

	app := tui.NewApp(fc1, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())

	app.SetRepoSwitcher(func(raw string) (bridge.BackendClient, error) {
		if strings.TrimSpace(raw) == "/tmp/repo-deux" {
			return fc2, nil
		}
		return nil, os.ErrNotExist
	})

	// Ctrl+O ouvre la modale de changement de dépôt
	sendKey(app, "ctrl+o")
	if out := stripANSI(app.View()); !strings.Contains(out, "Changer de dossier / dépôt cible") {
		t.Fatalf("modale changement de dépôt attendue :\n%s", out)
	}

	// Remplace le chemin par un dossier inexistant -> erreur inline
	for i := 0; i < 20; i++ {
		sendKey(app, "backspace")
	}
	for _, r := range "/invalide" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "✗") {
		t.Errorf("erreur attendue pour chemin invalide :\n%s", out)
	}

	// Saisit /tmp/repo-deux -> validation met à jour la branche et le toast
	for i := 0; i < 20; i++ {
		sendKey(app, "backspace")
	}
	for _, r := range "/tmp/repo-deux" {
		sendKey(app, string(r))
	}
	runCmd(t, app, sendKey(app, "enter"))
	out := stripANSI(app.View())
	if !strings.Contains(out, "feat/autre") || !strings.Contains(out, "repo-deux") {
		t.Errorf("dépôt mis à jour (feat/autre, repo-deux) attendu :\n%s", out)
	}
}

func TestBubbleTeaConflictActionCursorNavigation(t *testing.T) {
	fc := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "main"},
		cfgResp:    &models.ConfigResponse{OllamaModel: "gemma4:26b"},
		conflictList: &models.ConflictListResponse{
			Success:    true,
			Operation:  "merge",
			InProgress: true,
			Conflicts:  []models.ConflictFile{{Path: "app.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1}},
		},
		resolution: fakeProposal(),
	}

	app := tui.NewApp(fc, false)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())

	// Ouvrir [3] Conflits puis sélectionner app.py
	runCmd(t, app, sendKey(app, "3"))
	sendKey(app, "enter")

	// [right] -> [O] Ma version -> Entrée doit ouvrir la confirmation "ours"
	sendKey(app, "right")
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Garder votre version de app.py") {
		t.Fatalf("confirmation 'Ma version' attendue après flèche droite + Entrée :\n%s", out)
	}
	sendKey(app, "n")

	// Retour sur le fichier, [right]x2 -> [T] Entrante -> Entrée doit ouvrir la confirmation "theirs"
	sendKey(app, "enter")
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Garder la version entrante de app.py") {
		t.Fatalf("confirmation 'Entrante' attendue après 2x flèche droite + Entrée :\n%s", out)
	}
	sendKey(app, "n")

	// Retour sur le fichier, navigation [right]x3 -> [left] -> [right] -> [R] Retour -> Entrée revient à la liste
	sendKey(app, "enter")
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "right")
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Entrée : résoudre ce fichier") {
		t.Fatalf("retour à la liste des conflits attendu via [R] Retour :\n%s", out)
	}

	// Ré-entrer sur app.py, lancer [I] Proposition IA (index 0) et tester right/left dans cfProposalView
	sendKey(app, "enter")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "[V] Appliquer") {
		t.Fatalf("vue proposition IA attendue :\n%s", out)
	}
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Garder votre version de app.py") {
		t.Fatalf("confirmation 'Ma version' attendue depuis cfProposalView via right/left + Entrée :\n%s", out)
	}
}

func assertViewFitsBounds(t *testing.T, label string, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > h {
		t.Errorf("[%s @ %dx%d] débordement vertical : %d lignes > %d", label, w, h, len(lines), h)
	}
	maxW := 0
	worstLine := ""
	worstIdx := -1
	for i, l := range lines {
		lw := ansi.StringWidth(l)
		if lw > maxW {
			maxW = lw
			worstLine = ansi.Strip(l)
			worstIdx = i
		}
	}
	if maxW > w {
		t.Errorf("[%s @ %dx%d] débordement horizontal ligne %d : largeur %d > %d (%q)", label, w, h, worstIdx, maxW, w, worstLine)
	}
}

func TestBubbleTeaResponsiveLayoutAllSizes(t *testing.T) {
	sizes := [][2]int{
		{72, 22},
		{80, 24},
		{95, 28},
		{100, 30},
		{120, 36},
		{160, 45},
	}

	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			fc := &fakeViewClient{
				repoStatus: &models.RepoStatus{
					IsGitRepo: true, RepoPath: "/tmp/mon-super-depot-git-application-intelligente",
					Branch: "refactor/cli-complete-117", StagedCount: 5, UnstagedCount: 2, ConflictCount: 1,
				},
				cfgResp: &models.ConfigResponse{
					OllamaBaseURL: "http://127.0.0.1:11434", OllamaModel: "gemma4:26b",
					TimeoutS: 120, DockerLLM: false, EnableNotifications: true, MockAI: true,
				},
				dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
				pingResp:          &models.PingResponse{Reachable: true, LatencyMs: 12, InstalledModels: []string{"gemma4:26b", "mistral:latest"}},
				diffResp: &models.DiffResponse{Files: []models.DiffFile{
					{Path: "src/cli/tui/conflict_model.go", Status: "M", Added: 25, Removed: 10, Patch: "@@ -1,3 +1,5 @@\n-old line\n+new very long line that should never overflow the terminal width even on small 72x22 screens\n"},
				}},
				commitProp:  &models.CommitProposal{Success: true, Type: "feat", Scope: "tui", Subject: "refonte complète de l'interface CLI", Body: "Détails de la refonte"},
				commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "2222222", Tag: "v2.0", Message: "feat: v2 release", Author: "Maxence"}, {Sha: "1111111", Tag: "v1.0", Message: "init repo", Author: "Maxence"}}},
				rnResp:      &models.ReleaseNotesResponse{Success: true, Markdown: "# v2.0\n- Nouvelle interface TUI\n- Support multi-tailles"},
				conflictList: &models.ConflictListResponse{
					Success: true, Operation: "merge", InProgress: true,
					Conflicts: []models.ConflictFile{{Path: "calcul.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1}},
				},
				resolution: fakeProposal(),
			}

			app := tui.NewApp(fc, true)
			app.Update(tea.WindowSizeMsg{Width: w, Height: h})
			runCmd(t, app, app.Init())

			// 1. Accueil
			assertViewFitsBounds(t, "home", app.View(), w, h)

			// 2. Palette Ctrl+K
			sendKey(app, "ctrl+k")
			assertViewFitsBounds(t, "palette", app.View(), w, h)
			sendKey(app, "esc")

			// 3. Aide ?
			sendKey(app, "?")
			assertViewFitsBounds(t, "help", app.View(), w, h)
			sendKey(app, "esc")

			// 4. Modale dépôt Ctrl+O
			sendKey(app, "ctrl+o")
			assertViewFitsBounds(t, "repo-modal", app.View(), w, h)
			sendKey(app, "esc")

			// 5. Studio [4] Config + sous-vues
			runCmd(t, app, sendKey(app, "8"))
			assertViewFitsBounds(t, "config-dashboard", app.View(), w, h)
			sendKey(app, "m")
			assertViewFitsBounds(t, "config-edit", app.View(), w, h)
			sendKey(app, "esc")
			sendKey(app, "esc")

			// 6. Studio [2] Release Notes
			runCmd(t, app, sendKey(app, "2"))
			assertViewFitsBounds(t, "rn-pick-start", app.View(), w, h)
			sendKey(app, "enter")
			assertViewFitsBounds(t, "rn-pick-end", app.View(), w, h)
			runCmdDepth(t, app, sendKey(app, "enter"), 0)
			assertViewFitsBounds(t, "rn-viewer", app.View(), w, h)
			sendKey(app, "esc")

			// 7. Studio [3] Conflits
			runCmd(t, app, sendKey(app, "3"))
			assertViewFitsBounds(t, "conflict-list", app.View(), w, h)
			sendKey(app, "enter")
			assertViewFitsBounds(t, "conflict-actions", app.View(), w, h)
			runCmdDepth(t, app, sendKey(app, "enter"), 0)
			assertViewFitsBounds(t, "conflict-proposal", app.View(), w, h)
			sendKey(app, "esc")
			sendKey(app, "esc")
			sendKey(app, "esc")

			// 8. Studio [1] Commit IA (sans conflit bloquant)
			fc.repoStatus.ConflictCount = 0
			runCmd(t, app, sendKey(app, "1"))
			assertViewFitsBounds(t, "commit-diff", app.View(), w, h)
			runCmdDepth(t, app, sendKey(app, "g"), 0)
			assertViewFitsBounds(t, "commit-review", app.View(), w, h)
		})
	}
}

func TestBubbleTeaConfigEditServerURLSmallTerminal(t *testing.T) {
	fc := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "main"},
		cfgResp: &models.ConfigResponse{
			OllamaBaseURL:       "http://127.0.0.1:11434",
			OllamaModel:         "gemma4:26b",
			TimeoutS:            120,
			DockerLLM:           false,
			EnableNotifications: true,
			MockAI:              true,
		},
		dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
		saveCfgRes:        &models.ActionResult{Success: true, Message: "Configuration sauvegardée"},
	}

	app := tui.NewApp(fc, true)
	app.Update(tea.WindowSizeMsg{Width: 72, Height: 22})
	runCmd(t, app, app.Init())

	// Vérifier que sur 90x24 le hub 4 parcours reste propre et lisible
	app.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
	runCmd(t, app, sendKey(app, "8"))
	dash90 := stripANSI(app.View())
	if !strings.Contains(dash90, "1. Configurer l'IA") || !strings.Contains(dash90, "[T] Tester IA") {
		t.Fatalf("hub 4 parcours attendu sur 90x24 :\n%s", dash90)
	}
	assertViewFitsBounds(t, "config-dash-90x24", app.View(), 90, 24)

	// Ouvrir l'assistant IA étape Connexion ([M]) sur 72x22
	app.Update(tea.WindowSizeMsg{Width: 72, Height: 22})
	sendKey(app, "m")
	view := app.View()
	assertViewFitsBounds(t, "config-edit-72x22", view, 72, 22)

	// Vérifie que la ligne URL Serveur est visible et contient la valeur complète
	plain := stripANSI(view)
	if !strings.Contains(plain, "URL Serveur") || !strings.Contains(plain, "http://127.0.0.1:11434") {
		t.Fatalf("champ URL Serveur visible attendu sur petit terminal :\n%s", plain)
	}

	// Effacer l'URL existante avec Ctrl+U et saisir une nouvelle adresse
	sendKey(app, "ctrl+u")
	for _, r := range "http://192.168.1.50:11434" {
		sendKey(app, string(r))
	}
	if out := stripANSI(app.View()); !strings.Contains(out, "http://192.168.1.50:11434") {
		t.Fatalf("nouvelle adresse serveur attendue dans le champ :\n%s", out)
	}

	// Sauvegarde avec Ctrl+S : persiste la nouvelle URL et revient au hub
	runCmd(t, app, sendKey(app, "ctrl+s"))
	if fc.lastSavedBaseURL != "http://192.168.1.50:11434" {
		t.Fatalf("URL sauvegardée = %q, attendu http://192.168.1.50:11434", fc.lastSavedBaseURL)
	}
	if out := stripANSI(app.View()); !strings.Contains(out, "Configuration IA enregistrée") {
		t.Fatalf("retour hub avec confirmation de sauvegarde attendu :\n%s", out)
	}
}

func TestBubbleTeaConfigEditValidationNavigationAndMouse(t *testing.T) {
	fc := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "main"},
		cfgResp: &models.ConfigResponse{
			OllamaBaseURL:       "http://10.22.28.190:11434",
			OllamaModel:         "gemma4:26b",
			TimeoutS:            300,
			DockerLLM:           false,
			EnableNotifications: true,
		},
		dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: true}},
		pingResp:          &models.PingResponse{Reachable: true, LatencyMs: 10, InstalledModels: []string{"gemma4:26b", "llama3:8b"}},
		saveCfgRes:        &models.ActionResult{Success: true, Message: "Configuration sauvegardée"},
	}

	app := tui.NewApp(fc, false)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())
	runCmd(t, app, sendKey(app, "8"))

	// Navigation des 4 parcours (down/up) + aperçu Docker avec alerte d'incohérence
	sendKey(app, "down")
	if out := stripANSI(app.View()); !strings.Contains(out, "Conteneur actif alors que le mode Docker est désactivé") {
		t.Errorf("alerte d'incohérence Docker attendue dans l'aperçu :\n%s", out)
	}
	// Parcours 3 : Python -> chemin invalide refusé inline
	sendKey(app, "down")
	sendKey(app, "enter")
	sendKey(app, "shift+tab") // focus 0 : PYTHON_BIN
	sendKey(app, "ctrl+u")
	for _, r := range "/chemin/inexistant/python-test" {
		sendKey(app, string(r))
	}
	runCmd(t, app, sendKey(app, "ctrl+s"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Python invalide") {
		t.Errorf("erreur Python invalide inline attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Parcours 4 : Préférences & Dépôt
	sendKey(app, "down")
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "Préférences & Dépôt") || !strings.Contains(out, "Alertes IA") {
		t.Errorf("vue Préférences & Dépôt attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Parcours 1 : Étape 2 -> Suivant -> Étape 3 (liste sélectionnable si serveur joignable)
	sendKey(app, "m")     // Étape 2 : URL Serveur
	sendKey(app, "enter") // focus 1 : Timeout
	sendKey(app, "enter") // focus 2 : Suivant
	runCmd(t, app, sendKey(app, "enter"))
	if out := stripANSI(app.View()); !strings.Contains(out, "gemma4:26b") || !strings.Contains(out, "llama3:8b") || !strings.Contains(out, "Saisir manuellement un modèle") {
		t.Errorf("liste de sélection des modèles attendue à l'étape 3 :\n%s", out)
	}
	sendKey(app, "down") // llama3:8b
	runCmd(t, app, sendKey(app, "enter"))
	if fc.lastSavedModel != "llama3:8b" {
		t.Errorf("modèle sélectionné à l'étape 3 = %q, attendu llama3:8b", fc.lastSavedModel)
	}

	// Étape 2 -> Suivant quand le serveur est injoignable -> repli automatique sur saisie manuelle
	fc.pingResp = &models.PingResponse{Reachable: false, Error: "connection refused"}
	sendKey(app, "m")
	sendKey(app, "enter")
	sendKey(app, "enter")
	runCmd(t, app, sendKey(app, "enter"))
	if out := stripANSI(app.View()); !strings.Contains(out, "Serveur injoignable — saisie manuelle") || !strings.Contains(out, "Modèle IA") {
		t.Errorf("repli automatique sur saisie manuelle attendu si serveur injoignable :\n%s", out)
	}
	sendKey(app, "esc")

	// Parcours 1 : Mode Cloud (détection auto Anthropic sur clé sk-ant-...)
	sendKey(app, "f")
	sendKey(app, "down")  // Fournisseur Cloud
	sendKey(app, "enter") // Étape 2 : Clé API
	for _, r := range "sk-ant-demo-key-123456" {
		sendKey(app, string(r))
	}
	if out := stripANSI(app.View()); !strings.Contains(out, "Fournisseur détecté : Anthropic") || strings.Contains(out, "sk-ant-demo-key-123456") {
		t.Errorf("détection Anthropic + masquage clé API attendus :\n%s", out)
	}
	sendKey(app, "esc")
}

func TestBubbleTeaGenerationCancelCallsBackendCancelGeneration(t *testing.T) {
	fc := &fakeViewClient{
		repoStatus: &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "dev", StagedCount: 1},
		cfgResp:    &models.ConfigResponse{OllamaModel: "gemma4:26b"},
		diffResp: &models.DiffResponse{Files: []models.DiffFile{
			{Path: "main.go", Status: "M", Added: 2, Removed: 1, Patch: "@@ -1 +1 @@\n-a\n+b\n"},
		}},
		commitsResp: &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "222", Message: "feat: 2"}, {Sha: "111", Message: "feat: 1"}}},
		conflictList: &models.ConflictListResponse{
			Success: true, Operation: "merge", InProgress: true,
			Conflicts: []models.ConflictFile{{Path: "app.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1}},
		},
	}

	app := tui.NewApp(fc, false)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())

	// 1. Commit IA : lancer génération [G] puis annuler avec Esc -> CancelGeneration() appelé
	runCmd(t, app, sendKey(app, "1"))
	_ = sendKey(app, "g")
	sendKey(app, "esc")
	if fc.cancelGenCalls != 1 {
		t.Fatalf("CancelGeneration() attendu 1 fois après Esc sur Commit IA, obtenu %d", fc.cancelGenCalls)
	}
	sendKey(app, "esc")

	// 2. Release Notes : lancer génération puis annuler avec Esc -> CancelGeneration() appelé
	runCmd(t, app, sendKey(app, "2"))
	sendKey(app, "enter")
	_ = sendKey(app, "enter")
	sendKey(app, "esc")
	if fc.cancelGenCalls != 2 {
		t.Fatalf("CancelGeneration() attendu 2 fois après Esc sur Release Notes, obtenu %d", fc.cancelGenCalls)
	}
	sendKey(app, "esc")
	sendKey(app, "esc")

	// 3. Conflits : lancer proposition IA [I] puis annuler avec Esc -> CancelGeneration() appelé
	runCmd(t, app, sendKey(app, "3"))
	sendKey(app, "enter")
	_ = sendKey(app, "i")
	sendKey(app, "esc")
	if fc.cancelGenCalls != 3 {
		t.Fatalf("CancelGeneration() attendu 3 fois après Esc sur Conflits, obtenu %d", fc.cancelGenCalls)
	}
}

func TestDockerLogsParserAndTUITerminalModal(t *testing.T) {
	// 1. Parseur : arrêt, démarrage, téléchargement avec \r + ANSI, prêt, erreur
	if s := bridge.ParseDockerOllamaLogs("", false); s.Phase != "stopped" {
		t.Errorf("phase stopped attendue, obtenu %q", s.Phase)
	}
	if s := bridge.ParseDockerOllamaLogs("gitelligence-ollama | Waiting for Ollama server... (2/30)\n", true); s.Phase != "starting" {
		t.Errorf("phase starting attendue, obtenu %q", s.Phase)
	}
	pullRaw := "gitelligence-ollama | Ollama server is ready.\n" +
		"gitelligence-ollama | Pulling model qwen3:0.6b (this may take a while)...\n" +
		"gitelligence-ollama | \x1b[?25lpulling 7df6b6: 12%\rpulling 7df6b6: 64% 334 MB/522 MB\x1b[?25h\n"
	sPull := bridge.ParseDockerOllamaLogs(pullRaw, true)
	if sPull.Phase != "pulling" || sPull.Percent != 64 || !strings.Contains(sPull.ProgressLabel, "qwen3:0.6b") || !strings.Contains(sPull.ProgressLabel, "64%") {
		t.Errorf("parseur pulling inattendu : %+v", sPull)
	}
	sReady := bridge.ParseDockerOllamaLogs(pullRaw+"gitelligence-ollama | success\n", true)
	if sReady.Phase != "ready" || sReady.Percent != 100 {
		t.Errorf("parseur ready inattendu : %+v", sReady)
	}
	// Conteneur actif depuis plusieurs minutes : le --tail ne contient plus que des requêtes [GIN]
	sServing := bridge.ParseDockerOllamaLogs("gitelligence-ollama | [GIN] 2026/12/14 - 15:20:01 | 200 | 12ms | 172.18.0.1 | POST \"/api/chat\"\n", true)
	if sServing.Phase != "ready" {
		t.Errorf("phase ready attendue quand le serveur sert déjà /api/chat, obtenu %+v", sServing)
	}
	sErr := bridge.ParseDockerOllamaLogs("gitelligence-ollama | ERREUR : impossible de télécharger le modèle 'foo'.\n", true)
	if sErr.Phase != "error" || !strings.Contains(sErr.ProgressLabel, "ERREUR") {
		t.Errorf("parseur error inattendu : %+v", sErr)
	}

	// 2. TUI : [4] -> [D] -> [T] Terminal Docker sur 120x36 et 72x22
	fc := &fakeViewClient{
		isMock:            true,
		repoStatus:        &models.RepoStatus{IsGitRepo: true, RepoPath: "/tmp/repo", Branch: "dev"},
		cfgResp:           &models.ConfigResponse{OllamaBaseURL: "http://10.22.28.190:11434", OllamaModel: "qwen3:0.6b", TimeoutS: 120},
		dockerStatusQueue: []*models.DockerStatusResponse{{Success: true, Running: false}},
	}
	app := tui.NewApp(fc, false)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmd(t, app, app.Init())
	runCmd(t, app, sendKey(app, "8"))
	sendKey(app, "d")
	if out := stripANSI(app.View()); !strings.Contains(out, "[T] Terminal Docker") {
		t.Fatalf("bouton [T] Terminal Docker attendu dans la vue Docker :\n%s", out)
	}
	sendKey(app, "t")
	if out := stripANSI(app.View()); !strings.Contains(out, "Terminal Docker (gitelligence-ollama)") {
		t.Fatalf("modale Terminal Docker attendue :\n%s", out)
	}
	assertViewFitsBounds(t, "docker-terminal-120x36", app.View(), 120, 36)
	app.Update(tea.WindowSizeMsg{Width: 72, Height: 22})
	assertViewFitsBounds(t, "docker-terminal-72x22", app.View(), 72, 22)
	sendKey(app, "esc")
}
