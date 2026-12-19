package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-cli/tui"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/theme"
	tea "github.com/charmbracelet/bubbletea"
)

func TestAppBackgroundGenerationNavigationAndBusyPopup(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)

	// Ouvrir [1] Commit IA et charger le diff
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	// Lancer la génération sans consommer la complétion (on reste en cmGenerating)
	_ = sendKey(app, "g")

	// Vérifier que le spinner apparaît dans la barre d'onglets
	tabView := stripANSI(app.View())
	if !strings.Contains(tabView, "Commit IA") {
		t.Fatalf("onglet Commit IA attendu :\n%s", tabView)
	}

	// Naviguer librement vers [4] Configuration pendant que [1] génère
	runCmdDepth(t, app, sendKey(app, "7"), 0)
	cfgView := stripANSI(app.View())
	if !strings.Contains(cfgView, "Choisissez un parcours") {
		t.Fatalf("navigation libre vers Configuration attendue pendant la génération :\n%s", cfgView)
	}

	// Tenter Ctrl+O (changement de dépôt) -> doit afficher la grosse popup modale rouge
	sendKey(app, "ctrl+o")
	popupView := stripANSI(app.View())
	if !strings.Contains(popupView, "Action impossible") || !strings.Contains(popupView, "Génération IA en cours") {
		t.Fatalf("popup modale d'erreur attendue sur Ctrl+O pendant génération :\n%s", popupView)
	}
	// Fermer la popup avec Esc
	sendKey(app, "esc")

	// Tenter de modifier Docker [D] -> [O] -> doit ouvrir la popup bloquante
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "Action impossible") {
		t.Fatalf("popup modale attendue sur modification Docker pendant génération :\n%s", out)
	}
	// Fermer la popup au clic souris
	app.Update(tea.MouseMsg{X: 30, Y: 10, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})

	// Aller à l'accueil Workbench (alt+0) -> vérifier le badge "Génération…" sur la carte [1]
	sendKey(app, "alt+0")
	for i := 0; i < 6; i++ {
		sendKey(app, "left")
	}
	homeView := stripANSI(app.View())
	if !strings.Contains(homeView, "Génération") {
		t.Fatalf("indicateur Génération attendu sur l'accueil Workbench :\n%s", homeView)
	}

	// Revenir sur [1] et interrompre proprement avec Esc
	sendKey(app, "1")
	sendKey(app, "esc")
}

func TestAppHelpersMouseAndThemes(t *testing.T) {
	// ResolveDirectoryPath
	dir := t.TempDir()
	resolved, err := tui.ResolveDirectoryPath(dir)
	if err != nil || resolved != dir {
		t.Fatalf("ResolveDirectoryPath(%q) = %q, %v", dir, resolved, err)
	}
	if _, err := tui.ResolveDirectoryPath(""); err == nil {
		t.Fatalf("erreur attendue sur chemin vide")
	}
	if _, err := tui.ResolveDirectoryPath(filepath.Join(dir, "inexistant")); err == nil {
		t.Fatalf("erreur attendue sur dossier inexistant")
	}
	tmpFile := filepath.Join(dir, "file.txt")
	_ = os.WriteFile(tmpFile, []byte("ok"), 0o600)
	if _, err := tui.ResolveDirectoryPath(tmpFile); err == nil {
		t.Fatalf("erreur attendue sur un fichier (non-dossier)")
	}

	// SetTheme + CommitTypeColor + PaletteModel
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	app.SetTheme("cobalt")
	if app.ActiveThemeID() == "" {
		t.Fatalf("ActiveThemeID ne doit pas être vide")
	}

	st := theme.NewStyles(theme.Default())
	for _, typ := range []string{"feat", "fix", "refactor", "docs", "test", "chore", "perf", "ci", "style", "build", "unknown"} {
		_ = st.CommitTypeColor(typ)
	}

	pal := components.NewPalette(nil)
	pal.SetCommands([]components.Command{{ID: "a", Title: "Alpha", Category: "Test"}})
	pal.Open()
	if len(pal.Matches()) != 1 {
		t.Fatalf("1 match attendu dans la palette, reçu %d", len(pal.Matches()))
	}

	// Souris : clic sur badge Palette en haut à droite, puis Esc, puis clic carte accueil + barre d'onglets
	app.Update(tea.MouseMsg{X: 115, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	sendKey(app, "esc")
	// Clic carte accueil (mode large)
	app.Update(tea.MouseMsg{X: 20, Y: 16, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	// Clic barre d'onglets (ligne 2)
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	app.Update(tea.MouseMsg{X: 25, Y: 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	// Mode compact : clic carte accueil
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 22})
	sendKey(app, "alt+0")
	app.Update(tea.MouseMsg{X: 15, Y: 9, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
}

func TestCommitStudioManualEditTypeAndFeedbackModals(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)

	// Ouvrir [1] Commit IA -> générer [G]
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	runCmdDepth(t, app, sendKey(app, "g"), 0)

	// Modale [M] édition manuelle : naviguer Tab/Shift+Tab, taper et sauvegarder Ctrl+S
	sendKey(app, "m")
	if out := stripANSI(app.View()); !strings.Contains(out, "Édition manuelle") {
		t.Fatalf("modale édition manuelle attendue :\n%s", out)
	}
	sendKey(app, "tab")
	sendKey(app, "tab")
	sendKey(app, "shift+tab")
	sendKey(app, "ctrl+s")

	// Modale [T] type forcé : naviguer, Entrée -> consigne -> Esc
	sendKey(app, "t")
	if out := stripANSI(app.View()); !strings.Contains(out, "Imposer un type") {
		t.Fatalf("modale type forcé attendue :\n%s", out)
	}
	sendKey(app, "down")
	sendKey(app, "enter")
	sendKey(app, "esc")
	sendKey(app, "esc")

	// Modale [R] feedback -> Esc
	sendKey(app, "r")
	sendKey(app, "esc")

	// Modale [D] diff inspect -> Tab focus -> Esc
	sendKey(app, "d")
	sendKey(app, "tab")
	sendKey(app, "down")
	sendKey(app, "esc")
}

func TestConflictFocusTabAndRenderConflictFileEdgeCases(t *testing.T) {
	// Tester RenderConflictFile avec diff3 (|||||||), tabulations et > 120 lignes
	var b strings.Builder
	for i := 0; i < 60; i++ {
		b.WriteString("\tcontext_line_very_long_for_truncation_check_0123456789_abcdef\n")
	}
	b.WriteString("<<<<<<< HEAD\n\tval = 1\n||||||| base\n\tval = 0\n=======\n\tval = 2\n>>>>>>> feature\n")
	for i := 0; i < 65; i++ {
		b.WriteString("after_line\n")
	}
	st := theme.NewStyles(theme.Default())
	rendered := stripANSI(components.RenderConflictFile("big.go", b.String(), 60, st))
	if !strings.Contains(rendered, "Conflit #1") || !strings.Contains(rendered, "Base commune") || !strings.Contains(rendered, "masquée") {
		t.Fatalf("rendu RenderConflictFile incomplet :\n%s", rendered)
	}

	// Tester focus Tab (Fichiers <-> Aperçu) dans [3] Conflits
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "3"), 0)

	sendKey(app, "tab")
	if out := stripANSI(app.View()); !strings.Contains(out, "Focus : Aperçu") {
		t.Fatalf("badge Focus : Aperçu attendu après Tab :\n%s", out)
	}
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "esc")
	if out := stripANSI(app.View()); !strings.Contains(out, "Focus : Fichiers") {
		t.Fatalf("retour à Focus : Fichiers attendu après Esc :\n%s", out)
	}
}

func TestReleaseNotesSearchAndGenerationFlow(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)

	// Ouvrir [2] Release Notes
	runCmdDepth(t, app, sendKey(app, "2"), 0)
	// Recherche floue '/'
	sendKey(app, "/")
	sendKey(app, "f")
	sendKey(app, "enter")
	// Sélectionner borne de début et fin
	sendKey(app, "enter")
	sendKey(app, "down")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	_ = app.View()
}
