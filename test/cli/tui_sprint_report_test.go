package cli_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type sprintErrorClient struct {
	bridge.BackendClient
	genErr  error
	genResp *models.SprintReportResponse
	saveErr error
}

func (c *sprintErrorClient) GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{
			Phase:           "generating",
			Detail:          "Test sprint",
			OutputTokens:    12,
			TokensPerSecond: 25.0,
		})
	}
	if c.genErr != nil || c.genResp != nil {
		return c.genResp, c.genErr
	}
	return c.BackendClient.GetSprintReport(sprintNumber, since, until, onProgress)
}

func (c *sprintErrorClient) SaveMarkdownFile(relPath, content string) error {
	if c.saveErr != nil {
		return c.saveErr
	}
	return c.BackendClient.SaveMarkdownFile(relPath, content)
}

func TestBubbleTeaSprintReportFullFlowAndSave(t *testing.T) {
	dir := t.TempDir()
	// Crée un faux .git pour que FindGitRoot résolve sur dir
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	mock := bridge.NewMockClient(dir)
	app := tui.NewAppWithAppRoot(mock, true, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmdDepth(t, app, app.Init(), 0)

	// Ouvrir l'onglet [5] Sprint
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	view := ansi.Strip(app.View())
	if !strings.Contains(view, "Sprint Report Studio") || !strings.Contains(view, "Date début") || !strings.Contains(view, "Date fin") {
		t.Fatalf("studio Sprint Report attendu :\n%s", view)
	}

	// Ajuster numéro de sprint : 1 -> 2 -> 1 -> 8 -> 1
	sendKey(app, "right")
	if !strings.Contains(ansi.Strip(app.View()), "Sprint #2") {
		t.Fatalf("Sprint #2 attendu après flèche droite")
	}
	sendKey(app, "left")
	sendKey(app, "shift+right")
	sendKey(app, "shift+left")

	// Passer à Date début et ajuster
	sendKey(app, "down")
	sendKey(app, "left")
	sendKey(app, "right")
	sendKey(app, "shift+right")

	// Passer à Date fin et ajuster
	sendKey(app, "down")
	sendKey(app, "left")
	sendKey(app, "right")
	sendKey(app, "up")
	sendKey(app, "tab")

	// Lancer la génération (Entrée)
	cmd := sendKey(app, "enter")
	runCmdDepth(t, app, cmd, 0)

	view = ansi.Strip(app.View())
	if !strings.Contains(view, "Enregistrer .md") {
		t.Fatalf("lecteur Markdown Sprint attendu après génération :\n%s", view)
	}

	// Navigation boutons & défilement souris dans le viewer
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "left")
	app.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})

	// Sauvegarder avec 's' dans sprint/sprint-01.md
	saveCmd := sendKey(app, "s")
	runCmdDepth(t, app, saveCmd, 0)

	view = ansi.Strip(app.View())
	if !strings.Contains(view, "sprint/sprint-01.md") {
		t.Fatalf("confirmation de sauvegarde dans sprint/sprint-01.md attendue :\n%s", view)
	}
	if _, err := os.Stat(filepath.Join(dir, "sprint", "sprint-01.md")); err != nil {
		t.Fatalf("le fichier sprint/sprint-01.md doit exister sur disque : %v", err)
	}

	// Retour à l'accueil avec Entrée
	sendKey(app, "enter")

	// Rouvrir Sprint, tester 'r' (régénérer), Entrée sur action Nouveau (idx 2), et Esc retour accueil
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	// Action 0 (Enregistrer) via Entrée
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "enter") // retour accueil

	// Rouvrir Sprint, générer, tester action 1 (Régénérer) via Entrée puis action 2 (Nouveau) via Entrée
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "right")
	runCmdDepth(t, app, sendKey(app, "enter"), 0) // actionIdx == 1 -> régénérer
	runCmdDepth(t, app, sendKey(app, "r"), 0)
	sendKey(app, "right")
	sendKey(app, "right")
	sendKey(app, "enter") // actionIdx == 2 -> retour srForm

	// Changement de thème et retour accueil via Esc
	app.SetTheme("light")
	sendKey(app, "esc")
}

type blockingSprintClient struct {
	bridge.BackendClient
	started chan struct{}
	release chan struct{}
}

func (c *blockingSprintClient) GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error) {
	if onProgress != nil {
		onProgress(models.GenerationProgress{
			Phase:           "generating",
			Detail:          "Génération en cours",
			OutputTokens:    42,
			TokensPerSecond: 33.5,
		})
	}
	select {
	case c.started <- struct{}{}:
	default:
	}
	<-c.release
	return &models.SprintReportResponse{
		Success:      true,
		SprintNumber: sprintNumber,
		Since:        since,
		Until:        until,
		Markdown:     "# Sprint #1\n\nRapport généré en arrière-plan.",
		CommitCount:  5,
	}, nil
}

func TestBubbleTeaSprintReportStreamingCancelAndBackground(t *testing.T) {
	dir := t.TempDir()
	baseMock := bridge.NewMockClient(dir)
	blk := &blockingSprintClient{
		BackendClient: baseMock,
		started:       make(chan struct{}, 1),
		release:       make(chan struct{}),
	}

	app := tui.NewAppWithAppRoot(blk, true, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmdDepth(t, app, app.Init(), 0)

	// 1. Ouvrir [5] Sprint et démarrer la génération (sans exécuter le blocant dans ce thread)
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	genCmd := sendKey(app, "enter")
	if genCmd == nil {
		t.Fatal("commande de génération attendue")
	}

	// Rendu en cours de génération (large puis compact)
	viewGen := ansi.Strip(app.View())
	if !strings.Contains(viewGen, "Compte-rendu du Sprint #1") {
		t.Fatalf("panneau de télémétrie attendu pendant la génération :\n%s", viewGen)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 28})
	_ = app.View()
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Navigation vers l'onglet [1] pendant que Sprint génère en arrière-plan
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	_ = app.View()

	// Revenir sur [5] Sprint (session active) puis annuler avec Esc
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	cancelCmd := sendKey(app, "esc")
	runCmdDepth(t, app, cancelCmd, 0)
	close(blk.release)

	viewAfter := ansi.Strip(app.View())
	if !strings.Contains(viewAfter, "Paramètres du Sprint") {
		t.Fatalf("retour au formulaire attendu après annulation Esc :\n%s", viewAfter)
	}
}

func TestBubbleTeaAppPaletteCommandsAndMouseNavigation(t *testing.T) {
	dir := t.TempDir()
	mock := bridge.NewMockClient(dir)
	app := tui.NewAppWithAppRoot(mock, true, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	runCmdDepth(t, app, app.Init(), 0)

	// Clic souris sur les cartes d'accueil (mode large 3x2)
	app.Update(tea.MouseMsg{X: 20, Y: 14, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	app.Update(tea.MouseMsg{X: 80, Y: 22, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})

	// Clic souris sur la barre d'onglets (ligne 2) et sur le badge Palette (ligne 0, droite)
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	for _, x := range []int{5, 25, 45, 65, 85, 105, 115} {
		app.Update(tea.MouseMsg{X: x, Y: 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}
	// Clic sur badge ⌘K Palette en haut à droite
	app.Update(tea.MouseMsg{X: 112, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	sendKey(app, "esc")

	// Mode compact : clic souris sur les cartes d'accueil
	sendKey(app, "alt+0")
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, y := range []int{8, 10, 12, 14, 16, 18} {
		app.Update(tea.MouseMsg{X: 10, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		sendKey(app, "alt+0")
	}

	// Commandes palette Ctrl+K : nav:sprint, nav:merge, cfg:ping, cfg:provider, cfg:models, cfg:python, cfg:docker
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	queries := []string{"Sprint", "Merge", "Ping", "Mode IA", "Choisir le modèle", "environnement Python", "Docker"}
	for _, q := range queries {
		sendKey(app, "ctrl+k")
		for _, r := range q {
			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		sendKey(app, "alt+0")
	}
}

func TestBubbleTeaSprintReportErrorsAndCompactMode(t *testing.T) {
	dir := t.TempDir()
	baseMock := bridge.NewMockClient(dir)
	errClient := &sprintErrorClient{
		BackendClient: baseMock,
		genErr:        errors.New("serveur Ollama indisponible"),
		saveErr:       errors.New("disque plein"),
	}

	app := tui.NewAppWithAppRoot(errClient, true, dir)
	// Terminal compact (< 100 colonnes)
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 28})
	runCmdDepth(t, app, app.Init(), 0)

	// Ouvrir Sprint et lancer génération en erreur
	runCmdDepth(t, app, sendKey(app, "5"), 0)
	_ = app.View()
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	view := ansi.Strip(app.View())
	if !strings.Contains(view, "Échec de génération") || !strings.Contains(view, "Ollama indisponible") {
		t.Fatalf("écran d'erreur attendu :\n%s", view)
	}

	// Retour aux paramètres avec 'n', puis succès et échec sauvegarde
	sendKey(app, "n")
	errClient.genErr = nil
	errClient.genResp = &models.SprintReportResponse{
		Success:      true,
		SprintNumber: 2,
		Since:        "2026-12-10",
		Until:        "2026-12-17",
		Markdown:     "# Sprint #2\n\nContenu de test.",
		CommitCount:  4,
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	runCmdDepth(t, app, sendKey(app, "s"), 0)

	view = ansi.Strip(app.View())
	if !strings.Contains(view, "Échec de la sauvegarde") || !strings.Contains(view, "disque") {
		t.Fatalf("écran d'erreur de sauvegarde attendu :\n%s", view)
	}
}
