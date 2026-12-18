package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	tea "github.com/charmbracelet/bubbletea"
)

type dockerActiveStubClient struct {
	bridge.BackendClient
}

func (d *dockerActiveStubClient) IsMock() bool { return false }

func (d *dockerActiveStubClient) GetConfig() (*models.ConfigResponse, error) {
	cfg, err := d.BackendClient.GetConfig()
	if err == nil && cfg != nil {
		cfg.DockerLLM = true
		cfg.OllamaBaseURL = "http://localhost:11435"
	}
	return cfg, err
}

func (d *dockerActiveStubClient) DockerOllamaStatus() (*models.DockerStatusResponse, error) {
	return &models.DockerStatusResponse{
		Success: true,
		Running: true,
	}, nil
}

func TestConfigUltraLoadingMessagesDockerActiveAndAllButtons(t *testing.T) {
	// 1. Client avec Docker actif (couvre openDockerView, formatDockerPrepText, renderDockerPrepRows, loadDockerLogsCmd)
	app := tui.NewAppWithAppRoot(&dockerActiveStubClient{BackendClient: bridge.NewBackendClient(".", true, true)}, true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "6"), 0)
	_ = app.View()

	// Rendre cfgModeLoading pour chaque label (loadingMessage)
	_ = sendKey(app, "t") // ping loading
	_ = app.View()
	runCmdDepth(t, app, sendKey(app, "esc"), 0)

	_ = sendKey(app, "l") // models loading
	_ = app.View()
	sendKey(app, "esc")

	// Ouvrir Docker modal (actif) : naviguer left/right + enter sur Terminal Docker -> Esc -> Esc
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	_ = app.View()
	sendKey(app, "right")
	runCmdDepth(t, app, sendKey(app, "enter"), 0) // ouvre Terminal Docker
	_ = app.View()
	sendKey(app, "esc")
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "enter") // ferme via bouton Retour

	// Assistant IA : mode Cloud openai_compatible (URL custom) + sauvegarde
	sendKey(app, "enter") // étape 1
	sendKey(app, "down")  // Cloud
	sendKey(app, "enter") // étape 2
	sendKey(app, "ctrl+u")
	for _, r := range "custom-generic-key-123456" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab") // URL base custom
	sendKey(app, "ctrl+u")
	for _, r := range "http://localhost:8000/v1" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0) // étape 3
	// Saisir modèle vide -> erreur inline, puis saisir modèle valide -> Ctrl+S
	sendKey(app, "ctrl+u")
	sendKey(app, "ctrl+s")
	for _, r := range "local-model" {
		sendKey(app, string(r))
	}
	_ = sendKey(app, "ctrl+s") // rend loadingMessage("save_cfg")
	_ = app.View()
	sendKey(app, "esc")

	// Python : tab vers [V] Vérifier -> enter (loadingMessage("python")), puis Annuler via bouton
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	sendKey(app, "tab")
	_ = sendKey(app, "enter")
	_ = app.View()
	sendKey(app, "esc")

	// Préférences : naviguer vers Enregistrer puis Annuler
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	for i := 0; i < 6; i++ {
		sendKey(app, "down")
	}
	sendKey(app, "enter") // Annuler ou Enregistrer
	sendKey(app, "esc")
}

func TestCommitConflictReleaseNotesAllButtonsAndKeys(t *testing.T) {
	// 1. Commit Studio : tester enter sur chaque action [0..5]
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	runCmdDepth(t, app, sendKey(app, "g"), 0)

	// Action 1 (R) -> Esc
	sendKey(app, "right")
	sendKey(app, "enter")
	sendKey(app, "esc")
	// Action 2 (T) -> Esc
	sendKey(app, "right")
	sendKey(app, "enter")
	sendKey(app, "esc")
	// Action 3 (M) -> Esc
	sendKey(app, "right")
	sendKey(app, "enter")
	sendKey(app, "esc")
	// Action 4 (D) -> Esc (revient en cmReview car proposal != nil)
	sendKey(app, "right")
	sendKey(app, "enter")
	sendKey(app, "esc")
	// Action 5 (A) -> enter (retour accueil)
	sendKey(app, "right")
	sendKey(app, "enter")

	// 2. Release Notes : génération en arrière-plan (activeGeneratingTab == 1) + popup + annulation + viewer boutons
	runCmdDepth(t, app, sendKey(app, "2"), 0)
	sendKey(app, "enter")
	sendKey(app, "down")
	_ = sendKey(app, "enter") // reste en rnGenerating
	sendKey(app, "6")
	sendKey(app, "ctrl+o") // popup avec "[2] Release Notes"
	if out := stripANSI(app.View()); !strings.Contains(out, "Release Notes") {
		t.Fatalf("popup doit mentionner Release Notes :\n%s", out)
	}
	sendKey(app, "esc")
	sendKey(app, "2")
	sendKey(app, "esc") // annule rnGenerating

	// Générer complètement et tester pgdown/pgup + esc retour accueil
	sendKey(app, "enter")
	sendKey(app, "down")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "pgdown")
	sendKey(app, "pgup")
	sendKey(app, "esc")

	// 3. Conflits : génération en arrière-plan (activeGeneratingTab == 2) + popup + annulation + cfConfirmModal left/right
	runCmdDepth(t, app, sendKey(app, "3"), 0)
	sendKey(app, "enter")
	_ = sendKey(app, "i") // reste en cfGenerating
	sendKey(app, "6")
	sendKey(app, "ctrl+o") // popup avec "[3] Conflits"
	if out := stripANSI(app.View()); !strings.Contains(out, "Conflits") {
		t.Fatalf("popup doit mentionner Conflits :\n%s", out)
	}
	sendKey(app, "esc")
	sendKey(app, "3")
	sendKey(app, "esc") // annule cfGenerating

	// cfConfirmModal : left/right + enter
	sendKey(app, "o")
	sendKey(app, "left")
	sendKey(app, "right")
	sendKey(app, "enter")
	// cfProposalView : [E] launchExternalEditor (retourne une tea.Cmd ExecProcess sans bloquer)
	runCmdDepth(t, app, sendKey(app, "i"), 0)
	_ = sendKey(app, "e")
}

func TestAppHomeNavigationQuitPaletteAndCoreHelpers(t *testing.T) {
	// Accueil Workbench : h/j/k/l, flèches, tab, q (quitting View)
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	for _, k := range []string{"right", "down", "left", "up", "l", "j", "h", "k", "tab", "q"} {
		sendKey(app, k)
	}
	if out := stripANSI(app.View()); !strings.Contains(out, "Merci") {
		t.Fatalf("écran de sortie attendu après 'q' :\n%s", out)
	}

	// PaletteModel.Update : saisie, up, down, enter, esc
	pal := components.NewPalette([]components.Command{
		{ID: "1", Title: "Alpha", Category: "A"},
		{ID: "2", Title: "Beta", Category: "B"},
	})
	pal.Open()
	pal.Update(tea.KeyMsg{Type: tea.KeyDown})
	pal.Update(tea.KeyMsg{Type: tea.KeyUp})
	pal.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	pal.Update(tea.KeyMsg{Type: tea.KeyEnter})
	pal.Open()
	pal.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// core.RingBuffer & core.StreamSub edge cases
	rb := core.NewRingBuffer[float64](0)
	rb.Push(1.5)
	if rb.Len() == 0 {
		t.Fatalf("RingBuffer.Len() > 0 attendu")
	}
	sub := core.NewStreamSub[int](context.Background(), 99, 1)
	sub.Emit(1)
	sub.Emit(2) // buffer plein -> branche default
	sub.Cancel()
	if !sub.IsCanceled() {
		t.Fatalf("StreamSub.IsCanceled() attendu true")
	}
}

func installFakeDockerScript(t *testing.T, output string) string {
	t.Helper()
	binDir := t.TempDir()
	script := "#!/bin/sh\ncat << 'EOF'\n" + output + "\nEOF\n"
	dockerPath := filepath.Join(binDir, "docker")
	if err := os.WriteFile(dockerPath, []byte(script), 0o755); err != nil {
		t.Fatalf("impossible d'écrire le faux script docker : %v", err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	return binDir
}

func runCmdAll(t *testing.T, m *tui.AppModel, cmd tea.Cmd, maxDepth int) {
	t.Helper()
	if cmd == nil || maxDepth <= 0 {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runCmdAll(t, m, c, maxDepth-1)
		}
		return
	}
	// Ne pas boucler sur les ticks infinis (spinner / anim / dockerLogsTick)
	_, next := m.Update(msg)
	if next != nil && maxDepth > 1 {
		runCmdAll(t, m, next, maxDepth-1)
	}
}

func TestDockerPrepProgressBarReadyAndErrorViews(t *testing.T) {
	appDir := t.TempDir()

	// 1. Phase pulling (51% + 266 MB/522 MB) : couvre renderMiniProgressBar, renderDockerPrepRows, formatDockerPrepText
	installFakeDockerScript(t, "gitelligence-ollama | Pulling model 'qwen3:0.6b'...\ngitelligence-ollama | pulling 7f4030143c1c:  51% ▕████████        ▏ 266 MB/522 MB")
	app := tui.NewAppWithAppRoot(&dockerActiveStubClient{BackendClient: bridge.NewBackendClient(".", true, true)}, false, appDir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "6"), 0)

	// Modale Docker : runCmdAll exécute dockerStatusMsg -> loadDockerLogsCmd -> dockerLogsLoadedMsg !
	runCmdAll(t, app, sendKey(app, "d"), 3)
	if out := stripANSI(app.View()); !strings.Contains(out, "51%") {
		t.Fatalf("barre de progression 51%% attendue dans la modale Docker :\n%s", out)
	}
	// Terminal Docker avec barre de progression
	runCmdAll(t, app, sendKey(app, "t"), 2)
	_ = app.View()
	sendKey(app, "esc")
	sendKey(app, "esc")
	// Hub preview avec barre de progression chargée
	sendKey(app, "down")
	_ = app.View()

	// 2. Phase ready
	installFakeDockerScript(t, "gitelligence-ollama | Pulling model 'qwen3:0.6b'...\ngitelligence-ollama | Model 'qwen3:0.6b' is already present.")
	runCmdAll(t, app, sendKey(app, "d"), 3)
	_ = app.View()
	sendKey(app, "esc")
	_ = app.View()

	// 3. Phase error
	installFakeDockerScript(t, "gitelligence-ollama | ERREUR : impossible de télécharger le modèle")
	runCmdAll(t, app, sendKey(app, "d"), 3)
	_ = app.View()
	sendKey(app, "esc")
	_ = app.View()
}

func TestBridgeEnvFindAppRootAndUIStylesProgress(t *testing.T) {
	// FindAppRoot sur un sous-dossier d'un projet contenant src/git_commit_release_notes_generator/service/core.py
	root := t.TempDir()
	svcDir := filepath.Join(root, "src", "git_commit_release_notes_generator", "service")
	_ = os.MkdirAll(svcDir, 0o755)
	_ = os.WriteFile(filepath.Join(svcDir, "core.py"), []byte("# core\n"), 0o600)
	sub := filepath.Join(root, "a", "b")
	_ = os.MkdirAll(sub, 0o755)
	_ = bridge.FindAppRoot(sub)

	// ActiveAPIKey via variables d'environnement
	t.Setenv("OPENAI_API_KEY", "sk-env-openai")
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-env")
	t.Setenv("GEMINI_API_KEY", "AIza-env")
	t.Setenv("MISTRAL_API_KEY", "mistral-env")
	t.Setenv("OPENROUTER_API_KEY", "sk-or-env")
	for _, p := range []string{"openai", "anthropic", "gemini", "mistral", "openrouter"} {
		_ = bridge.ActiveAPIKey(&models.ConfigResponse{LLMProvider: p, LLMAPIKey: "sk-test"})
	}
}

type failingSaveConfigClient struct {
	bridge.BackendClient
}

func (f *failingSaveConfigClient) SaveConfigWithDockerLLM(baseURL, model string, timeoutS float64, mockUI, dockerLLM bool, mockAI ...bool) (*models.ActionResult, error) {
	return nil, errors.New("permission denied on .env")
}

func (f *failingSaveConfigClient) StartDockerOllama() (*models.ActionResult, error) {
	return nil, errors.New("docker daemon non démarré")
}

func (f *failingSaveConfigClient) StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error) {
	return nil, errors.New("docker compose down échoué")
}

func TestConfigSaveErrorsAndModelPickerKeys(t *testing.T) {
	app := tui.NewAppWithAppRoot(&failingSaveConfigClient{BackendClient: bridge.NewBackendClient(".", true, true)}, true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "6"), 0)

	// 1. Erreur sauvegarde Docker toggle
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	runCmdDepth(t, app, sendKey(app, "o"), 0)

	// 2. Erreur sauvegarde Préférences
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)

	// 3. Erreur sauvegarde Python
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	sendKey(app, "esc")

	// 4. Erreur sauvegarde modèle [L] + navigation pgdown/pgup
	runCmdDepth(t, app, sendKey(app, "l"), 0)
	sendKey(app, "pgdown")
	sendKey(app, "pgup")
	sendKey(app, "down")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// 5. Commit modals : enter sur champs 0,1,2 dans [M] + esc, enter vide dans [R] et [T]
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	runCmdDepth(t, app, sendKey(app, "g"), 0)
	sendKey(app, "m")
	sendKey(app, "enter") // champ 0 -> 1
	sendKey(app, "enter") // champ 1 -> 2
	sendKey(app, "enter") // champ 2 -> 3
	sendKey(app, "esc")
	sendKey(app, "r")
	sendKey(app, "enter") // feedback vide
	sendKey(app, "esc")
	sendKey(app, "t")
	sendKey(app, "enter")
	runCmdDepth(t, app, sendKey(app, "enter"), 0) // consigne vide
}

type multiConflictStubClient struct {
	bridge.BackendClient
	withMarkers bool
}

func (m *multiConflictStubClient) ListConflicts() (*models.ConflictListResponse, error) {
	return &models.ConflictListResponse{
		Success:      true,
		InProgress:   true,
		Operation:    "merge",
		MergeMessage: "Merge branch 'feature'",
		Conflicts: []models.ConflictFile{
			{
				Path:                "alpha.go",
				ConflictType:        "both_modified",
				ResolutionSupported: true,
				SectionCount:        1,
			},
			{
				Path:                "beta.go",
				ConflictType:        "both_added",
				ResolutionSupported: true,
				SectionCount:        1,
			},
		},
	}, nil
}

func (m *multiConflictStubClient) ResolveConflictStream(path string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	content := "a := 1\nb := 2\n"
	if m.withMarkers {
		content = "<<<<<<< HEAD\na := 1\n=======\na := 2\n>>>>>>> feat\n"
	}
	return &models.ConflictResolution{
		Success:             true,
		FilePath:            path,
		ResolvedFullContent: content,
		Sections: []models.ConflictSection{
			{SectionIndex: 1, StartLine: 1, EndLine: 5, Ours: "a := 1", Theirs: "a := 2", ResolvedCode: content, Explanation: "Fusion combinée"},
		},
	}, nil
}

func TestConflictMultiFileNavigationAndProposalActions(t *testing.T) {
	stub := &multiConflictStubClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		withMarkers:   true,
	}
	app := tui.NewAppWithAppRoot(stub, true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "3"), 0)

	// Navigation multi-fichiers + focus aperçu (Tab, up/down, PgDn/PgUp, Esc) + souris
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "tab")
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "pgdown")
	sendKey(app, "pgup")
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	sendKey(app, "esc") // quitte le focus aperçu sans quitter l'onglet
	_ = app.View()

	// Ouvrir les actions du fichier 0 puis lancer la résolution IA (avec marqueurs -> erreur sur [V])
	sendKey(app, "enter")
	runCmdAll(t, app, sendKey(app, "enter"), 3)
	_ = app.View()
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	sendKey(app, "v") // Erreur marqueurs de conflit encore présents
	sendKey(app, "o") // Confirmer "ours" -> annuler
	sendKey(app, "esc")
	sendKey(app, "t") // Confirmer "theirs" -> annuler
	sendKey(app, "esc")
	sendKey(app, "r") // Retour à cfFileActions

	// Relancer sans marqueurs -> [V] ouvre la modale de confirmation
	stub.withMarkers = false
	runCmdAll(t, app, sendKey(app, "enter"), 3)
	sendKey(app, "v")
	sendKey(app, "esc")
}

func TestAppHomeCardMouseClicksAndWideNarrow(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	_ = app.View()

	// Clics souris sur la grille d'accueil (large)
	for _, pos := range [][2]int{{15, 10}, {75, 10}, {15, 18}, {75, 18}} {
		_, cmd := app.Update(tea.MouseMsg{
			X:      pos[0],
			Y:      pos[1],
			Action: tea.MouseActionPress,
			Button: tea.MouseButtonLeft,
		})
		runCmdDepth(t, app, cmd, 0)
		sendKey(app, "esc")
	}

	// Même chose en mode étroit
	app.Update(tea.WindowSizeMsg{Width: 68, Height: 24})
	_ = app.View()
	_, cmd := app.Update(tea.MouseMsg{X: 10, Y: 10, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	runCmdDepth(t, app, cmd, 0)
}

func TestBridgeEnvActiveProvidersAndModels(t *testing.T) {
	if bridge.ActiveAPIKey(nil) != "" || bridge.ActiveBaseURL(nil) != "" || bridge.ActiveModel(nil) != "" {
		t.Fatalf("valeurs vides attendues pour cfg nil")
	}
	if bridge.ProviderDisplayName("") != "Ollama" || bridge.ProviderDisplayName("custom_prov") != "custom_prov" {
		t.Fatalf("ProviderDisplayName inattendu")
	}

	cases := []*models.ConfigResponse{
		{LLMProvider: "ollama", OllamaBaseURL: "http://127.0.0.1:11434", OllamaModel: "qwen3:0.6b"},
		{LLMProvider: "openai", OpenAIAPIKey: "sk-oa", OpenAIBaseURL: "https://api.openai.com/v1", OpenAIModel: "gpt-4o"},
		{LLMProvider: "anthropic", AnthropicAPIKey: "sk-ant", AnthropicBaseURL: "https://api.anthropic.com", AnthropicModel: "claude-3-5-sonnet"},
		{LLMProvider: "gemini", LLMAPIKey: "AIza-123"},
		{LLMProvider: "gemini", LLMBaseURL: "https://custom.gemini.local", LLMModel: "gemini-2.5-pro"},
		{LLMProvider: "unknown_custom", OllamaModel: "fallback-model"},
	}
	for _, c := range cases {
		_ = bridge.ActiveAPIKey(c)
		_ = bridge.ActiveBaseURL(c)
		_ = bridge.ActiveModel(c)
		_ = bridge.ProviderDisplayName(c.LLMProvider)
	}
}

func TestConfigPrefsAndPythonKeyboardBranches(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Parcours 3 : Environnement Python — navigation complète, ctrl+u, saisie, boutons
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	sendKey(app, "ctrl+u")
	for _, r := range "/usr/bin/python3" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab")       // bouton Vérifier / Enregistrer
	sendKey(app, "shift+tab") // retour champ
	sendKey(app, "down")
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "up")
	sendKey(app, "enter")
	runCmdDepth(t, app, sendKey(app, "v"), 0)
	sendKey(app, "esc")

	// Parcours 4 : Préférences & Dépôt — navigation complète
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	for _, k := range []string{"tab", "shift+tab", "down", " ", "down", " ", "down", " ", "down", "right", "left", "up"} {
		sendKey(app, k)
	}
	sendKey(app, "esc")
}

func TestCommitStudioEditDiffAndRegenFlows(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "1"), 0)

	// Voir diff unifié [D] + scroll + retour
	sendKey(app, "d")
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "pgdown")
	sendKey(app, "pgup")
	sendKey(app, "esc")

	// Générer le message de commit
	runCmdAll(t, app, sendKey(app, "g"), 3)

	// Modifier le message [M] puis sauvegarder [Ctrl+S]
	sendKey(app, "m")
	sendKey(app, "tab")
	sendKey(app, "shift+tab")
	for _, r := range "feat(cli): ajout tests" {
		sendKey(app, string(r))
	}
	sendKey(app, "ctrl+s")

	// Régénérer avec feedback [R]
	sendKey(app, "r")
	for _, r := range "plus court" {
		sendKey(app, string(r))
	}
	runCmdAll(t, app, sendKey(app, "enter"), 3)

	// Type forcé [T] + consigne
	sendKey(app, "t")
	sendKey(app, "down")
	sendKey(app, "enter")
	for _, r := range "insister sur les tests" {
		sendKey(app, string(r))
	}
	runCmdAll(t, app, sendKey(app, "enter"), 3)
}

func TestReleaseNotesSearchMouseAndSaveAction(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "2"), 0)

	// Recherche : / -> saisir -> esc (annule)
	sendKey(app, "/")
	sendKey(app, "f")
	sendKey(app, "esc")
	// Recherche : / -> saisir -> enter -> esc (efface filtre)
	sendKey(app, "/")
	sendKey(app, "f")
	sendKey(app, "enter")
	sendKey(app, "esc")

	// Navigation liste + aller-retour pickStart / pickEnd
	for _, k := range []string{"pgdown", "pgup", "end", "home", "down", "up"} {
		sendKey(app, k)
	}
	sendKey(app, "enter") // pickStart -> pickEnd
	sendKey(app, "esc")   // pickEnd -> pickStart
	sendKey(app, "enter") // pickStart -> pickEnd
	runCmdAll(t, app, sendKey(app, "enter"), 3)

	// Dans rnViewer : scroll souris + bascule boutons + sauvegarde via Entrée
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	sendKey(app, "right")
	sendKey(app, "left")
	runCmdAll(t, app, sendKey(app, "enter"), 2)
	// rnDone -> Entrée pour quitter
	sendKey(app, "enter")
}

type emptyModelsPingStubClient struct {
	failingSaveConfigClient
}

func (e *emptyModelsPingStubClient) PingOllama() (*models.PingResponse, error) {
	return &models.PingResponse{
		Reachable:       true,
		LatencyMs:       12,
		InstalledModels: nil,
	}, nil
}

func TestConfigPingNoModelsAndProviderSaveError(t *testing.T) {
	stub := &emptyModelsPingStubClient{
		failingSaveConfigClient: failingSaveConfigClient{
			BackendClient: bridge.NewBackendClient(".", true, true),
		},
	}
	app := tui.NewAppWithAppRoot(stub, true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "6"), 0)

	// [L] Modèle quand le serveur répond 0 modèle -> bascule en saisie manuelle
	runCmdAll(t, app, sendKey(app, "l"), 2)
	sendKey(app, "esc")

	// Wizard IA en mode Ollama -> sauvegarde en erreur (providerSavedMsg avec err != nil)
	sendKey(app, "enter") // étape 1
	sendKey(app, "enter") // étape 2
	runCmdAll(t, app, sendKey(app, "ctrl+s"), 2)
	sendKey(app, "esc")
}

func TestCommitStudioActionsButtonsAndNarrowWide(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), true, t.TempDir())
	// Largeurs extrêmes (étroit puis très large) pour couvrir leftPaneWidth sur les 3 studios
	for _, w := range []int{52, 190, 120} {
		app.Update(tea.WindowSizeMsg{Width: w, Height: 36})
		runCmdDepth(t, app, app.Init(), 0)
		for _, tab := range []string{"1", "2", "3"} {
			runCmdDepth(t, app, sendKey(app, tab), 0)
			_ = app.View()
		}
	}

	// Commit studio : diff + souris, génération, navigation boutons d'action, commit direct [C]
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	sendKey(app, "d")
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	sendKey(app, "esc")

	runCmdAll(t, app, sendKey(app, "g"), 3)
	for _, k := range []string{"right", "right", "left", "tab", "l", "h"} {
		sendKey(app, k)
	}
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	// Commit direct [C] -> cmSuccess -> Entrée pour quitter
	runCmdAll(t, app, sendKey(app, "c"), 2)
	_ = app.View()
	sendKey(app, "enter")
}

type rebaseAndFinishConflictStubClient struct {
	bridge.BackendClient
	op        string
	conflicts []models.ConflictFile
}

func (r *rebaseAndFinishConflictStubClient) ListConflicts() (*models.ConflictListResponse, error) {
	return &models.ConflictListResponse{
		Success:      true,
		InProgress:   true,
		Operation:    r.op,
		MergeMessage: "Merge branch 'dev'",
		Conflicts:    r.conflicts,
	}, nil
}

func TestConflictRebaseBinaryAndFinishMergeModal(t *testing.T) {
	// 1. Mode rebase avec fichier binaire et fichier non supporté
	stub := &rebaseAndFinishConflictStubClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		op:            "rebase",
		conflicts: []models.ConflictFile{
			{Path: "logo.png", ConflictType: "both_modified", IsBinary: true, ResolutionSupported: false, Reason: "fichier binaire"},
			{Path: "deleted.go", ConflictType: "deleted_by_us", IsBinary: false, ResolutionSupported: false, Reason: "supprimé localement"},
		},
	}
	app := tui.NewAppWithAppRoot(stub, true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "3"), 0)
	_ = app.View()
	sendKey(app, "enter") // ouvre actions du fichier binaire
	_ = app.View()
	sendKey(app, "esc")
	sendKey(app, "down")
	sendKey(app, "enter") // ouvre actions du fichier non supporté
	_ = app.View()
	sendKey(app, "esc")

	// 2. Mode merge avec 0 conflit restant -> [F] ouvre la modale de finalisation du merge
	stub.op = "merge"
	stub.conflicts = nil
	app2 := tui.NewAppWithAppRoot(stub, true, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "3"), 0)
	_ = app2.View()
	sendKey(app2, "f")
	_ = app2.View()
	sendKey(app2, "esc")
}

func TestAppResolveDirectoryAndRepoPickerModal(t *testing.T) {
	for _, p := range []string{"", ".", "~", t.TempDir()} {
		_, _ = tui.ResolveDirectoryPath(p)
	}
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)

	// Ctrl+O : ouvrir le sélecteur de dépôt, tester chemin inexistant puis chemin valide
	sendKey(app, "ctrl+o")
	sendKey(app, "ctrl+u")
	for _, r := range "/dossier/inexistant/xyz" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter")
	_ = app.View()
	sendKey(app, "esc")
}
