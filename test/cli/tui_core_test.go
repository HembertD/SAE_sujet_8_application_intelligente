package cli_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"gitelligence-bridge/models"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	tea "github.com/charmbracelet/bubbletea"
)

func TestFuzzyMatchGenericScoringAndHighlights(t *testing.T) {
	type item struct {
		ID    string
		Title string
	}
	items := []item{
		{ID: "1", Title: "Ouvrir Release Notes"},
		{ID: "2", Title: "Ouvrir Commit IA"},
		{ID: "3", Title: "Tester connexion Ollama"},
		{ID: "4", Title: "Ouvrir Configuration"},
	}

	// Requête vide -> retourne tout dans l'ordre initial
	all := core.FuzzyMatch("", items, func(i item) string { return i.Title })
	if len(all) != 4 {
		t.Fatalf("requête vide : attendu 4, obtenu %d", len(all))
	}

	// Recherche floue "cfg" ou "conf"
	res := core.FuzzyMatch("conf", items, func(i item) string { return i.Title })
	if len(res) == 0 || res[0].Item.ID != "4" {
		t.Fatalf("attendu Configuration en tête, obtenu %+v", res)
	}
	if len(res[0].MatchedIndexes) != 4 {
		t.Errorf("4 indices attendus pour 'conf', obtenu %v", res[0].MatchedIndexes)
	}

	// Recherche non-contiguë "rn" -> doit matcher "Ouvrir Release Notes"
	resRN := core.FuzzyMatch("rn", items, func(i item) string { return i.Title })
	foundRN := false
	for _, m := range resRN {
		if m.Item.ID == "1" {
			foundRN = true
		}
	}
	if !foundRN {
		t.Errorf("'rn' doit matcher 'Ouvrir Release Notes' : %+v", resRN)
	}
}

func TestRingBufferFixedCapacity(t *testing.T) {
	rb := core.NewRingBuffer[float64](3)
	if rb.Len() != 0 {
		t.Fatalf("Len initial = %d, attendu 0", rb.Len())
	}

	rb.Push(10.0)
	rb.Push(20.0)
	rb.Push(30.0)
	rb.Push(40.0) // écrase 10.0

	if rb.Len() != 3 {
		t.Fatalf("Len = %d, attendu 3", rb.Len())
	}
	vals := rb.Values()
	want := []float64{20.0, 30.0, 40.0}
	for i := range want {
		if vals[i] != want[i] {
			t.Errorf("vals[%d] = %v, attendu %v", i, vals[i], want[i])
		}
	}

	rb.Clear()
	if rb.Len() != 0 || len(rb.Values()) != 0 {
		t.Errorf("Clear doit vider le RingBuffer")
	}
}

func TestStreamSubCancellationAndEvents(t *testing.T) {
	sub := core.NewStreamSub[int](context.Background(), 42, 8)
	if sub.ID() != 42 {
		t.Fatalf("ID = %d, attendu 42", sub.ID())
	}

	sub.Emit(7)
	msg := sub.Next()()
	ev, ok := msg.(core.StreamEvent[int])
	if !ok || ev.Value != 7 || ev.StreamID != 42 || ev.Closed {
		t.Fatalf("événement inattendu : %+v", msg)
	}

	sub.Cancel()
	if !sub.IsCanceled() {
		t.Fatal("IsCanceled doit être true après Cancel()")
	}
	msgCancel := sub.Next()()
	evCancel, ok := msgCancel.(core.StreamEvent[int])
	if !ok || !evCancel.Canceled || !evCancel.Closed {
		t.Fatalf("événement d'annulation attendu, obtenu %+v", msgCancel)
	}
}

func TestThemeRegistryAndCycles(t *testing.T) {
	reg := theme.Registry()
	if len(reg) != 1 {
		t.Fatalf("attendu 1 thème (antigravity) dans le registre, obtenu %d", len(reg))
	}
	def := theme.Default()
	if def.ID != "antigravity" {
		t.Errorf("thème par défaut = %q, attendu antigravity", def.ID)
	}
	if theme.Next("antigravity").ID != "antigravity" {
		t.Error("Next doit toujours retourner antigravity")
	}
	if theme.ByID("inconnu").ID != "antigravity" {
		t.Error("ByID doit replier sur antigravity")
	}
}

func TestComponentsOverlayDiffSparklineMarkdownAndPalette(t *testing.T) {
	st := theme.NewStyles(theme.Default())

	// 1. Overlay
	base := strings.Repeat("Ligne de fond 0123456789\n", 12)
	modal := st.Modal.Width(28).Render("Modale Flottante")
	comp := stripANSI(components.CompositeOverlay(base, modal, 60, 12))
	if !strings.Contains(comp, "Modale Flottante") || !strings.Contains(comp, "Ligne de fond") {
		t.Errorf("CompositeOverlay doit préserver le fond et afficher la modale :\n%s", comp)
	}

	// 2. Diff unifié
	diff := models.DiffFile{
		Path:             "src/app.go",
		Status:           "M",
		Added:            2,
		Removed:          1,
		HasSecretsMasked: true,
		Patch:            "@@ -10,3 +10,4 @@\n context\n-oldLine\n+newLine1\n+newLine2\n",
	}
	renderedDiff := stripANSI(components.RenderUnifiedDiff(diff, 70, st))
	for _, want := range []string{"src/app.go", "SECRETS MASQUÉS", "+newLine1", "-oldLine", "10"} {
		if !strings.Contains(renderedDiff, want) {
			t.Errorf("RenderUnifiedDiff sans %q :\n%s", want, renderedDiff)
		}
	}

	// 3. Sparkline & Télémétrie
	rb := core.NewRingBuffer[float64](8)
	rb.Push(12)
	rb.Push(28)
	rb.Push(45)
	panel := stripANSI(components.RenderTelemetryPanel(
		"Test Inférence",
		models.GenerationProgress{Phase: "generating", TotalTokens: 120, CompletionTokens: 40, PromptTokens: 80, TokensPerSecond: 45.2, Model: "gemma4:26b"},
		1500*time.Millisecond,
		rb,
		3,
		72,
		st,
	))
	for _, want := range []string{"Test Inférence", "45.2 tok/s", "gemma4:26b", "Esc"} {
		if !strings.Contains(panel, want) {
			t.Errorf("RenderTelemetryPanel sans %q :\n%s", want, panel)
		}
	}

	// Régression #149 : un elapsedMs figé ne doit pas écraser le compteur live.
	livePanel := stripANSI(components.RenderTelemetryPanel(
		"Génération de la review",
		models.GenerationProgress{Phase: "context", PromptTokens: 10514, ElapsedMs: 3800, Model: "qwen3:0.6b"},
		9400*time.Millisecond,
		nil,
		5,
		72,
		st,
	))
	if !strings.Contains(livePanel, "9.4s") {
		t.Errorf("RenderTelemetryPanel devrait afficher le compteur live 9.4s et non le ElapsedMs figé :\n%s", livePanel)
	}
	fallbackPanel := stripANSI(components.RenderTelemetryPanel(
		"Génération de la review",
		models.GenerationProgress{Phase: "context", PromptTokens: 10514, ElapsedMs: 3800, Model: "qwen3:0.6b"},
		0,
		nil,
		5,
		72,
		st,
	))
	if !strings.Contains(fallbackPanel, "3.8s") {
		t.Errorf("RenderTelemetryPanel devrait utiliser ElapsedMs en fallback quand elapsed <= 0 :\n%s", fallbackPanel)
	}

	// 4. Markdown
	md := stripANSI(components.RenderMarkdown("# Titre\n- Élément **gras** avec `code`\n> Note", 60, st))
	if !strings.Contains(md, "◆ Titre") || !strings.Contains(md, "▸ Élément gras") || !strings.Contains(md, "▎ Note") {
		t.Errorf("RenderMarkdown inattendu :\n%s", md)
	}

	// 5. Palette de commandes
	pal := components.NewPalette([]components.Command{
		{ID: "a", Category: "Nav", Title: "Ouvrir Commit"},
		{ID: "b", Category: "Infra", Title: "Ping Ollama"},
	})
	pal.Open()
	pal.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	pal.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	pal.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	pal.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	chosen, closed, _ := pal.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !closed || chosen != "b" {
		t.Errorf("Palette sélection attendue ('b', true), obtenu (%q, %v)", chosen, closed)
	}

	// 6. Visionneuse de conflits style VS Code
	conflictContent := strings.Join([]string{
		"def calcul(x):",
		"<<<<<<< HEAD",
		"    return x + 1",
		"||||||| base",
		"    return x",
		"=======",
		"    return x * 2",
		">>>>>>> feature",
	}, "\n")
	cfRendered := stripANSI(components.RenderConflictFile("calcul.py", conflictContent, 76, st))
	for _, want := range []string{"Current Change (Ma version : HEAD)", "Base commune (diff3)", "Incoming Change (Version entrante)", "return x + 1", "return x * 2", "Fin Conflit #1 (feature)"} {
		if !strings.Contains(cfRendered, want) {
			t.Errorf("RenderConflictFile sans %q :\n%s", want, cfRendered)
		}
	}

	propRendered := stripANSI(components.RenderConflictProposal(&models.ConflictResolution{
		FilePath: "calcul.py",
		Sections: []models.ConflictSection{{
			SectionIndex: 0, StartLine: 2, EndLine: 6,
			Ours: "return x + 1", Theirs: "return x * 2",
			ResolvedCode: "return (x + 1) * 2", Explanation: "Combine les deux logiques",
		}},
	}, 76, st))
	for _, want := range []string{"Section 1/1", "Current Change — Ma version", "Incoming Change — Version entrante", "Proposition de l'IA", "Combine les deux logiques"} {
		if !strings.Contains(propRendered, want) {
			t.Errorf("RenderConflictProposal sans %q :\n%s", want, propRendered)
		}
	}
}
