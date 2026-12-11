package cli_test

import (
	"bufio"
	"strings"
	"testing"

	"sae-git-cli/ui"
)

func TestMenuSelectorGroupsAndDisabledItems(t *testing.T) {
	items := []ui.MenuItem{
		{Key: "T", Label: "Tester", Group: "Diagnostic"},
		{Key: "L", Label: "Choisir", Group: "Paramètres", Disabled: true, Reason: "Serveur injoignable"},
		{Key: "R", Label: "Retour", Group: "Navigation"},
	}

	out := stripANSI(strings.Join(ui.RenderMenuLines("Actions", items, 1), "\n"))
	assertContains(t, out, "Diagnostic", "Paramètres", "Navigation", "Choisir (indisponible)", "Serveur injoignable")

	selected, key, done := ui.ApplyMenuKeys([]byte("\r"), items, 1, "R")
	if selected != 1 || key != "" || done {
		t.Errorf("Entrée sur une option désactivée : (%d, %q, %v), attendu (1, vide, false)", selected, key, done)
	}

	selected, key, done = ui.ApplyMenuKeys([]byte("\x1b[B\r"), items, 1, "R")
	if selected != 2 || key != "R" || !done {
		t.Errorf("navigation après une option désactivée : (%d, %q, %v), attendu (2, R, true)", selected, key, done)
	}
}

func TestMenuSelectorTextModeCustomPromptAndCancel(t *testing.T) {
	items := []ui.MenuItem{
		{Key: "1", Label: "Commit", Group: "Génération"},
		{Key: "5", Label: "Quitter", Group: "Navigation"},
	}
	prompt := "  Choisissez une option (1-5 ou q) : "

	var choice string
	var err error
	out := stripANSI(captureStdout(t, func() {
		choice, err = ui.SelectMenuItem(bufio.NewReader(strings.NewReader("q\n")), "Menu Principal", items, 0, "q", prompt)
	}))
	if err != nil || choice != "q" {
		t.Fatalf("annulation texte = (%q, %v), attendu (q, nil)", choice, err)
	}
	assertContains(t, out, "Génération", "Navigation", "Choisissez une option (1-5 ou q)")

	out = stripANSI(captureStdout(t, func() {
		choice, err = ui.SelectMenuItem(bufio.NewReader(strings.NewReader("9\n")), "Menu Principal", items, 0, "q", prompt)
	}))
	if err != nil || choice != "" {
		t.Fatalf("choix inconnu = (%q, %v), attendu (vide, nil)", choice, err)
	}
	assertContains(t, out, "Choisissez une option (1-5 ou q)")
}
