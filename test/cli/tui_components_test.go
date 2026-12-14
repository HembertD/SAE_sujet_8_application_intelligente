package cli_test

import (
	"bufio"
	"strings"
	"testing"

	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

func TestVisualLenAndTruncateVisualUnicodeAndEmojis(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
	}{
		{"ascii", "Gitelligence", 12},
		{"ansi ignoré", ui.Bold + ui.Cyan + "Git" + ui.Reset, 3},
		{"emoji double largeur", "⚡", 2},
		{"symbole + variation selector FE0F", "⚔️", 2},
		{"engrenage + FE0F", "⚙️", 2},
		{"texte mixte accentué et emoji", "📝 Générer", 10},
	}
	for _, c := range cases {
		if got := ui.VisualLen(c.text); got != c.want {
			t.Errorf("%s : VisualLen(%q) = %d, attendu %d", c.name, c.text, got, c.want)
		}
	}

	if got := ui.TruncateVisual("Bonjour le monde", 8); ui.VisualLen(got) > 8 || !strings.HasSuffix(got, "…") {
		t.Errorf("TruncateVisual inattendu : %q (len=%d)", got, ui.VisualLen(got))
	}
	if got := ui.TruncateVisual("Court", 10); got != "Court" {
		t.Errorf("TruncateVisual ne doit pas tronquer une chaîne courte : %q", got)
	}
	if got := ui.TruncateVisual("abc", 1); got != "…" {
		t.Errorf("TruncateVisual(1) = %q, attendu '…'", got)
	}
	if got := ui.TruncateVisual("abc", 0); got != "" {
		t.Errorf("TruncateVisual(0) = %q, attendu vide", got)
	}
}

func TestRenderMarkdownLinesFormatting(t *testing.T) {
	md := strings.Join([]string{
		"# Release v2.0",
		"## Nouveautés",
		"### Détails",
		"- Ajout de **TUI 2.0** avec `RenderMarkdownLines`",
		"  - Sous-élément avec [lien](https://example.com)",
		"1. Première étape",
		"> Citation importante",
		"---",
		"```go",
		"fmt.Println(\"ok\")",
		"```",
		"Paragraphe simple de conclusion.",
	}, "\n")

	lines := ui.RenderMarkdownLines(md, 70)
	joined := stripANSI(strings.Join(lines, "\n"))

	for _, want := range []string{
		"Release v2.0",
		"◆ Nouveautés",
		"▸ Détails",
		"• Ajout de TUI 2.0 avec  RenderMarkdownLines ",
		"◦ Sous-élément avec lien (https://example.com)",
		"1. Première étape",
		"▎ Citation importante",
		"┌─ go",
		"fmt.Println(\"ok\")",
		"Paragraphe simple de conclusion.",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("RenderMarkdownLines sans %q :\n%s", want, joined)
		}
	}
}

func TestApplyConfirmKeysAndTextMode(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		current bool
		wantVal bool
		wantEnd bool
	}{
		{"Entrée conserve true", "\r", true, true, true},
		{"Entrée conserve false", "\n", false, false, true},
		{"o puis Entrée", "o\r", false, true, true},
		{"n puis Entrée", "n\r", true, false, true},
		{"Tab bascule", "\t", false, true, false},
		{"Flèche droite bascule", "\x1b[C", true, false, false},
		{"Flèche gauche bascule", "\x1b[D", false, true, false},
		{"Échap annule vers false", "\x1b", true, false, true},
		{"Ctrl+C annule vers false", "\x03", true, false, true},
	}
	for _, c := range cases {
		val, done := ui.ApplyConfirmKeys([]byte(c.input), c.current)
		if val != c.wantVal || done != c.wantEnd {
			t.Errorf("%s : obtenu (%v, %v), attendu (%v, %v)", c.name, val, done, c.wantVal, c.wantEnd)
		}
	}

	withNullStdout(t, func() {
		if !ui.Confirm(bufio.NewReader(strings.NewReader("\n")), "Continuer ?", true) {
			t.Error("Confirm(defaultYes=true) sur entrée vide doit renvoyer true")
		}
		if ui.Confirm(bufio.NewReader(strings.NewReader("\n")), "Continuer ?", false) {
			t.Error("Confirm(defaultYes=false) sur entrée vide doit renvoyer false")
		}
		if !ui.Confirm(bufio.NewReader(strings.NewReader("oui\n")), "Continuer ?", false) {
			t.Error("Confirm('oui') doit renvoyer true")
		}
		if ui.Confirm(bufio.NewReader(strings.NewReader("")), "Continuer ?", true) {
			t.Error("Confirm(EOF) doit renvoyer false")
		}
	})
}

func TestMenuSelectorWithSeparatorsAndBadges(t *testing.T) {
	items := []ui.MenuItem{
		{IsSeparator: true, Label: "SECTION A"},
		{Key: "1", Label: "Premier", Detail: "Détail 1", Badge: ui.Pill("OK", ui.Green)},
		{IsSeparator: true, Label: "SECTION B"},
		{Key: "2", Label: "Second", Detail: "Détail 2"},
	}

	// La navigation doit sauter les séparateurs
	sel, key, done := ui.ApplyMenuKeys([]byte("\x1b[B"), items, 1, "")
	if sel != 3 || key != "" || done {
		t.Errorf("Flèche bas doit sauter le séparateur : obtenu (%d, %q, %v)", sel, key, done)
	}
	sel, _, _ = ui.ApplyMenuKeys([]byte("\x1b[A"), items, 3, "")
	if sel != 1 {
		t.Errorf("Flèche haut doit sauter le séparateur : obtenu %d, attendu 1", sel)
	}

	rendered := stripANSI(strings.Join(ui.RenderMenuLines("Test Sections", items, 0), "\n"))
	for _, want := range []string{"SECTION A", "SECTION B", "❯ [1] Premier", "OK", "Détail 1"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("RenderMenuLines sans %q :\n%s", want, rendered)
		}
	}
}

func TestFilterCommitsSearch(t *testing.T) {
	commits := []models.CommitItem{
		{Sha: "aaa1111", Tag: "v1.2.0", Message: "feat(cli): nouveau menu", Author: "Maxence"},
		{Sha: "bbb2222", Tag: "", Message: "fix(bridge): timeout docker", Author: "Dorian"},
		{Sha: "ccc3333", Tag: "v1.1.0", Message: "docs: mise à jour README", Author: "Enzo"},
	}

	if got := ui.FilterCommits(commits, ""); len(got) != 3 {
		t.Errorf("filtre vide : attendu 3, obtenu %d", len(got))
	}
	if got := ui.FilterCommits(commits, "v1.2"); len(got) != 1 || got[0].Sha != "aaa1111" {
		t.Errorf("filtre par tag : %+v", got)
	}
	if got := ui.FilterCommits(commits, "DORIAN"); len(got) != 1 || got[0].Sha != "bbb2222" {
		t.Errorf("filtre par auteur insensible à la casse : %+v", got)
	}
	if got := ui.FilterCommits(commits, "introuvable"); len(got) != 0 {
		t.Errorf("filtre sans correspondance : attendu 0, obtenu %d", len(got))
	}
}

func TestThemeAndDashboardPrimitives(t *testing.T) {
	out := stripANSI(captureStdout(t, func() {
		ui.PrintAppHeader(&models.RepoStatus{
			IsGitRepo: true, RepoPath: "/tmp/gitelligence", Branch: "dev", StagedCount: 2, UnstagedCount: 1,
		}, "Accueil", "Configuration")
		ui.PrintStepBar([]string{"Analyse", "Génération", "Validation"}, 1)
		ui.PrintSectionedCard("Tableau", []ui.CardSection{
			{
				Title: "Section 1",
				Rows:  []ui.KVRow{{Label: "Clé", Value: "Valeur"}},
				Lines: []string{"  Note libre"},
			},
			{
				Title: "Section 2",
				Rows:  []ui.KVRow{{Label: "Statut", Value: ui.StatusPill("Actif", true)}},
			},
		}, 0, ui.Cyan)
		ui.RestoreTerminal()
	}))

	for _, want := range []string{
		"GITELLIGENCE", "Accueil › Configuration",
		"✔ Analyse", "② Génération", "③ Validation",
		"Section 1", "Clé", "Valeur", "Section 2", "● Actif",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("sortie primitive sans %q :\n%s", want, out)
		}
	}

	if bar := stripANSI(ui.RenderDiffBar(10, 5, 6)); len([]rune(bar)) != 6 {
		t.Errorf("RenderDiffBar largeur attendue 6, obtenu %q", bar)
	}
	if bar := stripANSI(ui.RenderDiffBar(0, 0, 6)); bar != "······" {
		t.Errorf("RenderDiffBar vide inattendu : %q", bar)
	}
	if footer := stripANSI(ui.RenderFooterBar([]ui.KeyHint{{Key: "↑/↓", Action: "Naviguer"}, {Key: "q", Action: "Quitter"}})); !strings.Contains(footer, "↑/↓ Naviguer") {
		t.Errorf("RenderFooterBar inattendu : %q", footer)
	}
	if grad := stripANSI(ui.BrandGradient("GITELLIGENCE")); grad != "GITELLIGENCE" {
		t.Errorf("BrandGradient texte altéré : %q", grad)
	}
	if w := ui.LayoutWidth(); w < ui.MinLayoutWidth || w > ui.MaxLayoutWidth {
		t.Errorf("LayoutWidth hors bornes : %d", w)
	}
	if w, h := ui.TerminalSize(); w <= 0 || h <= 0 {
		t.Errorf("TerminalSize invalide : %dx%d", w, h)
	}
	if ui.CommitTypeColor("feat") == "" || ui.CommitTypeColor("unknown") == "" {
		t.Error("CommitTypeColor ne doit jamais être vide")
	}
}
