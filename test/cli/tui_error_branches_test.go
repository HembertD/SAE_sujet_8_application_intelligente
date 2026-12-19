package cli_test

import (
	"errors"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	tea "github.com/charmbracelet/bubbletea"
)

func TestConfigWizardAllCloudProvidersAndBackNavigation(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Tester détection auto pour Anthropic, Gemini, OpenRouter et retour Précédent
	for _, tc := range []struct {
		key      string
		expected string
	}{
		{"sk-ant-api03-testkey1234567", "Anthropic"},
		{"AIzaSyTestKey123456789012345", "Gemini"},
		{"sk-or-v1-testkey1234567890", "OpenRouter"},
	} {
		sendKey(app, "enter") // étape 1
		sendKey(app, "down")  // Cloud
		sendKey(app, "enter") // étape 2
		sendKey(app, "ctrl+u")
		for _, r := range tc.key {
			sendKey(app, string(r))
		}
		if out := stripANSI(app.View()); !strings.Contains(out, tc.expected) {
			t.Fatalf("détection %s attendue pour %s :\n%s", tc.expected, tc.key, out)
		}
		// Naviguer sur les champs étape 2 (tab x3 -> bouton Précédent -> enter -> retour étape 1)
		sendKey(app, "tab")
		sendKey(app, "tab")
		sendKey(app, "tab")
		sendKey(app, "esc")
	}

	// Tester Python avec chemin invalide puis "auto"
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	sendKey(app, "ctrl+u")
	for _, r := range "/chemin/inexistant/python99" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	sendKey(app, "ctrl+u")
	for _, r := range "auto" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	sendKey(app, "esc")

	// Tester Terminal Docker : g, G, pgup, pgdown, r, esc
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	runCmdDepth(t, app, sendKey(app, "t"), 0)
	sendKey(app, "g")
	sendKey(app, "G")
	sendKey(app, "pgup")
	sendKey(app, "pgdown")
	runCmdDepth(t, app, sendKey(app, "r"), 0)
	sendKey(app, "esc")
	sendKey(app, "esc")

	// Tester ModelPicker : filtre sans résultat + saisie manuelle vide (erreur)
	runCmdDepth(t, app, sendKey(app, "l"), 0)
	sendKey(app, "/")
	for _, r := range "zzzz_inexistant" {
		sendKey(app, string(r))
	}
	sendKey(app, "esc")
	// Sélectionner saisie manuelle et valider vide -> affiche erreur
	for i := 0; i < 10; i++ {
		sendKey(app, "down")
	}
	sendKey(app, "enter")
	sendKey(app, "ctrl+u")
	sendKey(app, "enter")
	sendKey(app, "esc")
}

func TestCommitAndReleaseNotesAndConflictNavigationExhaustive(t *testing.T) {
	// 1. Commit Studio : navigation diff fichiers + actions barre [V..A]
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "tab")
	sendKey(app, "down")
	sendKey(app, "pgdown")
	sendKey(app, "pgup")
	sendKey(app, "tab")
	runCmdDepth(t, app, sendKey(app, "g"), 0)
	for i := 0; i < 5; i++ {
		sendKey(app, "right")
	}
	sendKey(app, "left")
	sendKey(app, "a") // retour accueil

	// 2. Release Notes : navigation pickStart -> pickEnd -> Esc -> pickStart -> erreur génération
	errClient := &errorFlowClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		rnErr:         errors.New("timeout llm"),
	}
	app2 := tui.NewAppWithAppRoot(errClient, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "2"), 0)
	sendKey(app2, "down")
	sendKey(app2, "up")
	sendKey(app2, "enter") // pickEnd
	sendKey(app2, "esc")   // retour pickStart
	sendKey(app2, "enter") // pickEnd
	sendKey(app2, "down")
	runCmdDepth(t, app2, sendKey(app2, "enter"), 0) // erreur génération
	_ = app2.View()

	// 3. Conflits : proposition IA -> défilement PgDn/PgUp -> [R] régénérer -> [B] retour
	app3 := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app3.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app3, app3.Init(), 0)
	runCmdDepth(t, app3, sendKey(app3, "3"), 0)
	sendKey(app3, "enter")
	runCmdDepth(t, app3, sendKey(app3, "i"), 0)
	sendKey(app3, "pgdown")
	sendKey(app3, "pgup")
	runCmdDepth(t, app3, sendKey(app3, "r"), 0)
	sendKey(app3, "b")
	_ = app3.View()
}

type failAllClient struct {
	bridge.BackendClient
	diffErr     error
	stageErr    error
	genErr      error
	pushErr     error
	listConfErr error
	resolveErr  error
	takeSideErr error
	abortErr    error
	rnErr       error
	binaryConf  bool
}

func (f *failAllClient) GetDiff() (*models.DiffResponse, error) {
	if f.diffErr != nil {
		return nil, f.diffErr
	}
	return f.BackendClient.GetDiff()
}

func (f *failAllClient) StageAll() (*models.ActionResult, error) {
	if f.stageErr != nil {
		return nil, f.stageErr
	}
	return f.BackendClient.StageAll()
}

func (f *failAllClient) GenerateCommitWithProgress(fb string, onP func(models.GenerationProgress)) (*models.CommitProposal, error) {
	if f.genErr != nil {
		return nil, f.genErr
	}
	return f.BackendClient.GenerateCommitWithProgress(fb, onP)
}

func (f *failAllClient) Push() (*models.ActionResult, error) {
	if f.pushErr != nil {
		return nil, f.pushErr
	}
	return f.BackendClient.Push()
}

func (f *failAllClient) ListConflicts() (*models.ConflictListResponse, error) {
	if f.listConfErr != nil {
		return nil, f.listConfErr
	}
	if f.binaryConf {
		return &models.ConflictListResponse{
			Success:    true,
			InProgress: true,
			Operation:  "merge",
			Conflicts: []models.ConflictFile{
				{Path: "logo.png", ConflictType: "both_modified", IsBinary: true, ResolutionSupported: false, SectionCount: 0},
			},
		}, nil
	}
	return f.BackendClient.ListConflicts()
}

func (f *failAllClient) ResolveConflictWithProgress(p string, onP func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	if f.resolveErr != nil {
		return nil, f.resolveErr
	}
	return f.BackendClient.ResolveConflictWithProgress(p, onP)
}

func (f *failAllClient) TakeSide(p, side string) (*models.ActionResult, error) {
	if f.takeSideErr != nil {
		return nil, f.takeSideErr
	}
	return f.BackendClient.TakeSide(p, side)
}

func (f *failAllClient) AbortOperation() (*models.ActionResult, error) {
	if f.abortErr != nil {
		return nil, f.abortErr
	}
	return f.BackendClient.AbortOperation()
}

func (f *failAllClient) GetReleaseNotesWithProgress(from, to string, onP func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	if f.rnErr != nil {
		return nil, f.rnErr
	}
	return f.BackendClient.GetReleaseNotesWithProgress(from, to, onP)
}

func TestAllStudiosErrorAndCancelBranches(t *testing.T) {
	// 1. Commit : erreur GetDiff, erreur GenerateCommit, annulation GenerateCommit, erreur Push
	c1 := &failAllClient{BackendClient: bridge.NewBackendClient(".", true, true), diffErr: errors.New("git diff failed")}
	app1 := tui.NewAppWithAppRoot(c1, false, t.TempDir())
	app1.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app1, app1.Init(), 0)
	runCmdDepth(t, app1, sendKey(app1, "1"), 0)
	_ = app1.View()

	c2 := &failAllClient{BackendClient: bridge.NewBackendClient(".", true, true), genErr: errors.New("ollama 500")}
	app2 := tui.NewAppWithAppRoot(c2, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "1"), 0)
	runCmdDepth(t, app2, sendKey(app2, "g"), 0)
	_ = app2.View()

	c2.genErr = bridge.ErrGenerationCanceled
	runCmdDepth(t, app2, sendKey(app2, "g"), 0)

	c2.genErr = nil
	c2.pushErr = errors.New("remote rejected")
	runCmdDepth(t, app2, sendKey(app2, "g"), 0)
	runCmdDepth(t, app2, sendKey(app2, "v"), 0)
	runCmdDepth(t, app2, sendKey(app2, "o"), 0)
	_ = app2.View()

	// 2. Conflits : erreur ListConflicts, fichier binaire, erreur ResolveConflict, annulation ResolveConflict, erreur TakeSide/Abort
	c3 := &failAllClient{BackendClient: bridge.NewBackendClient(".", true, true), listConfErr: errors.New("git status failed")}
	app3 := tui.NewAppWithAppRoot(c3, false, t.TempDir())
	app3.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app3, app3.Init(), 0)
	runCmdDepth(t, app3, sendKey(app3, "3"), 0)
	_ = app3.View()

	c4 := &failAllClient{BackendClient: bridge.NewBackendClient(".", true, true), binaryConf: true, takeSideErr: errors.New("checkout failed"), abortErr: errors.New("abort failed")}
	app4 := tui.NewAppWithAppRoot(c4, false, t.TempDir())
	app4.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app4, app4.Init(), 0)
	runCmdDepth(t, app4, sendKey(app4, "3"), 0)
	sendKey(app4, "enter")
	sendKey(app4, "o")
	runCmdDepth(t, app4, sendKey(app4, "o"), 0)
	sendKey(app4, "x")
	runCmdDepth(t, app4, sendKey(app4, "o"), 0)

	c5 := &failAllClient{BackendClient: bridge.NewBackendClient(".", true, true), resolveErr: errors.New("llm error")}
	app5 := tui.NewAppWithAppRoot(c5, false, t.TempDir())
	app5.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app5, app5.Init(), 0)
	runCmdDepth(t, app5, sendKey(app5, "3"), 0)
	sendKey(app5, "enter")
	runCmdDepth(t, app5, sendKey(app5, "i"), 0)
	c5.resolveErr = bridge.ErrGenerationCanceled
	runCmdDepth(t, app5, sendKey(app5, "i"), 0)

	// 3. Release Notes : annulation ErrGenerationCanceled
	c6 := &failAllClient{BackendClient: bridge.NewBackendClient(".", true, true), rnErr: bridge.ErrGenerationCanceled}
	app6 := tui.NewAppWithAppRoot(c6, false, t.TempDir())
	app6.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app6, app6.Init(), 0)
	runCmdDepth(t, app6, sendKey(app6, "2"), 0)
	sendKey(app6, "enter")
	sendKey(app6, "down")
	runCmdDepth(t, app6, sendKey(app6, "enter"), 0)
}

func TestConfigCloudSaveAndPaletteNavigationAll(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Sauvegarde complète Cloud OpenAI (étape 1 -> étape 2 -> étape 3 -> Ctrl+S)
	sendKey(app, "enter")
	sendKey(app, "down")
	sendKey(app, "enter")
	sendKey(app, "ctrl+u")
	for _, r := range "sk-proj-testkey1234567890" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	for _, r := range "gpt-4o-mini" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab")
	sendKey(app, "right")
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)

	// Palette : tester toutes les commandes de navigation
	for _, q := range []string{"Commit IA", "Release Notes", "Conflits Git", "Configuration", "accueil"} {
		sendKey(app, "ctrl+k")
		for _, r := range q {
			sendKey(app, string(r))
		}
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
	}

	// Souris : tester les 4 quadrants accueil + tous les onglets
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	for _, pt := range [][2]int{{20, 15}, {80, 15}, {20, 23}, {80, 23}} {
		sendKey(app, "alt+0")
		runCmdDepth(t, app, func() tea.Msg {
			_, cmd := app.Update(tea.MouseMsg{X: pt[0], Y: pt[1], Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
			if cmd != nil {
				return cmd()
			}
			return nil
		}, 0)
	}
	for _, x := range []int{6, 28, 52, 74, 96} {
		app.Update(tea.MouseMsg{X: x, Y: 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}

	// Assistant IA : navigation complète boutons étape 1 -> 2 -> 3 -> Précédent -> 2 -> Précédent -> 1 -> Annuler
	runCmdDepth(t, app, sendKey(app, "7"), 0)
	sendKey(app, "enter") // étape 1
	sendKey(app, "tab")
	sendKey(app, "shift+tab")
	sendKey(app, "enter") // étape 2
	sendKey(app, "tab")
	sendKey(app, "tab")
	sendKey(app, "tab")                           // bouton Précédent
	sendKey(app, "enter")                         // retour étape 1
	sendKey(app, "enter")                         // étape 2
	runCmdDepth(t, app, sendKey(app, "enter"), 0) // étape 3
	// Tester effort IA left/right et modèle vide -> erreur inline
	sendKey(app, "tab")
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "tab")   // bouton Enregistrer
	sendKey(app, "tab")   // bouton Précédent
	sendKey(app, "enter") // retour étape 2
	sendKey(app, "esc")

	// Python : tab sur tous les boutons (Vérifier, Enregistrer, Annuler)
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	sendKey(app, "tab")
	sendKey(app, "tab")
	sendKey(app, "tab")
	sendKey(app, "shift+tab")
	sendKey(app, "esc")

	// Docker : navigation left/right/tab sur boutons
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "tab")
	sendKey(app, "esc")

	// Préférences : navigation tab / shift+tab / enter sur Annuler puis Enregistrer
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	sendKey(app, "tab")
	sendKey(app, "shift+tab")
	sendKey(app, "esc")

	// Mode compact 72x22 sur ModelPicker + Ping + Python + Prefs + Docker
	app.Update(tea.WindowSizeMsg{Width: 72, Height: 22})
	runCmdDepth(t, app, sendKey(app, "l"), 0)
	_ = app.View()
	sendKey(app, "esc")
	runCmdDepth(t, app, sendKey(app, "t"), 0)
	_ = app.View()
	sendKey(app, "esc")
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	_ = app.View()
	sendKey(app, "esc")
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	_ = app.View()
	sendKey(app, "esc")

	// Commit : cmEmptyStaged -> [N] annuler, et cmPushConfirm -> [N] sans push
	emptyC := &stubCoverClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		diffOverride:  &models.DiffResponse{Success: true, Files: nil},
	}
	appE := tui.NewAppWithAppRoot(emptyC, false, t.TempDir())
	appE.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, appE, appE.Init(), 0)
	runCmdDepth(t, appE, sendKey(appE, "1"), 0)
	sendKey(appE, "n")

	appP := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	appP.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, appP, appP.Init(), 0)
	runCmdDepth(t, appP, sendKey(appP, "1"), 0)
	runCmdDepth(t, appP, sendKey(appP, "g"), 0)
	runCmdDepth(t, appP, sendKey(appP, "v"), 0)
	sendKey(appP, "n")
	sendKey(appP, "enter")
}
