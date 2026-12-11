package cli_test

import (
	"strings"
	"testing"
	"time"

	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

func TestRenderProgressLinesFormattingAndWidth(t *testing.T) {
	width := 72
	progEst := models.GenerationProgress{
		Phase:            "thinking",
		Model:            "gemma4:26b",
		Attempt:          1,
		PromptTokens:     412,
		CompletionTokens: 58,
		TotalTokens:      470,
		ThinkingTokens:   58,
		TokensPerSecond:  28.4,
		PromptEstimated:  true,
	}

	lines := ui.RenderProgressLines("Génération du commit", progEst, 3400*time.Millisecond, 5, width)
	if len(lines) != 5 {
		t.Fatalf("attendu 5 lignes pour le panneau temps réel, obtenu %d", len(lines))
	}

	for i, l := range lines {
		vis := ui.VisualLen(l)
		if vis != width {
			t.Errorf("ligne %d : largeur visuelle attendue %d, obtenue %d (%q)", i, width, vis, ui.StripANSI(l))
		}
	}

	joined := ui.StripANSI(strings.Join(lines, "\n"))
	for _, expected := range []string{"gemma4:26b", "Réflexion du modèle", "03.4s", "28.4 tok/s", "58 gén.", "~412", "~470"} {
		if !strings.Contains(joined, expected) {
			t.Errorf("contenu attendu %q absent du panneau :\n%s", expected, joined)
		}
	}

	// Une fois le prompt confirmé par Ollama (PromptEstimated=false), le '~' disparaît
	progExact := models.GenerationProgress{
		Phase:            "generating",
		Model:            "gemma4:26b",
		Attempt:          2,
		PromptTokens:     412,
		CompletionTokens: 119,
		TotalTokens:      531,
		ThinkingTokens:   58,
		OutputTokens:     61,
		TokensPerSecond:  34.0,
		PromptEstimated:  false,
	}
	linesExact := ui.RenderProgressLines("Génération du commit", progExact, 4200*time.Millisecond, 8, width)
	joinedExact := ui.StripANSI(strings.Join(linesExact, "\n"))
	if strings.Contains(joinedExact, "~") {
		t.Errorf("le préfixe d'estimation '~' ne doit plus apparaître une fois confirmé :\n%s", joinedExact)
	}
	if !strings.Contains(joinedExact, "essai 2") || !strings.Contains(joinedExact, "531") {
		t.Errorf("attendu 'essai 2' et total exact '531' :\n%s", joinedExact)
	}

	// Vérification de la phase vision avec nom de fichier long tronqué sans déborder
	progVision := models.GenerationProgress{
		Phase:  "vision",
		Detail: "assets/captures/ecran_tres_long_pour_tester_troncature_propre_sans_debordement.png",
		Model:  "gemma4:26b",
	}
	linesVision := ui.RenderProgressLines("Génération du commit", progVision, 900*time.Millisecond, 2, width)
	for i, l := range linesVision {
		if ui.VisualLen(l) > width {
			t.Errorf("ligne vision %d déborde (%d > %d)", i, ui.VisualLen(l), width)
		}
	}
}

func TestFormatDurationHelpers(t *testing.T) {
	if got := ui.FormatDurationSeconds(4200 * time.Millisecond); got != "04.2s" {
		t.Errorf("FormatDurationSeconds(4.2s) = %q, attendu '04.2s'", got)
	}
	if got := ui.FormatDurationSeconds(75500 * time.Millisecond); got != "1m 15.5s" {
		t.Errorf("FormatDurationSeconds(75.5s) = %q, attendu '1m 15.5s'", got)
	}
	if got := ui.FormatDurationMs(450); got != "450ms" {
		t.Errorf("FormatDurationMs(450) = %q, attendu '450ms'", got)
	}
	if got := ui.FormatDurationMs(4210); got != "4.21s" {
		t.Errorf("FormatDurationMs(4210) = %q, attendu '4.21s'", got)
	}
	if got := ui.FormatDurationMs(65400); got != "1m 5.4s" {
		t.Errorf("FormatDurationMs(65400) = %q, attendu '1m 5.4s'", got)
	}
}

func TestFormatGenerationMetricsLines(t *testing.T) {
	metrics := &models.GenerationMetrics{
		Model:            "gemma4:26b",
		PromptTokens:     412,
		CompletionTokens: 119,
		TotalTokens:      531,
		ThinkingTokens:   40,
		OutputTokens:     79,
		DurationMs:       4210,
		ServerDurationMs: 4050,
		TokensPerSecond:  29.4,
		Attempts:         2,
	}

	lines := ui.FormatGenerationMetricsLines(metrics)
	if len(lines) < 3 {
		t.Fatalf("attendu au moins 3 lignes de métriques, obtenu %d", len(lines))
	}
	for i, l := range lines {
		if vis := ui.VisualLen(l); vis > 68 {
			t.Errorf("ligne métriques %d trop large (%d > 68) : %q", i, vis, ui.StripANSI(l))
		}
	}

	joined := ui.StripANSI(strings.Join(lines, "\n"))
	for _, expected := range []string{"gemma4:26b", "4.21s", "4.05s", "531 total", "412 prompt + 119 générés", "Débit moyen : 29.4 tok/s", "2 essais"} {
		if !strings.Contains(joined, expected) {
			t.Errorf("métrique attendue %q absente :\n%s", expected, joined)
		}
	}
}

func TestLiveProgressStartUpdateStop(t *testing.T) {
	lp := ui.NewLiveProgress("Test génération")
	lp.Start()

	for i := 1; i <= 10; i++ {
		lp.Update(models.GenerationProgress{
			Phase:            "generating",
			Model:            "mock-ia",
			PromptTokens:     100,
			CompletionTokens: i * 5,
			TotalTokens:      100 + i*5,
			TokensPerSecond:  25.0,
		})
	}

	// Double Stop() doit être idempotent et sans blocage ni panic
	lp.Stop()
	lp.Stop()

	// Update() après Stop() ne doit pas paniquer
	lp.Update(models.GenerationProgress{Phase: "generating"})
}

func TestShimmerGradientPreservesVisualTextAndTrueColor(t *testing.T) {
	text := "✦ Génération du commit • gemma4:26b"
	styled := ui.ShimmerGradient(text, [3]int{34, 211, 238}, [3]int{196, 246, 255}, 0.5)
	if ui.StripANSI(styled) != text {
		t.Errorf("texte altéré après suppression ANSI : %q", ui.StripANSI(styled))
	}
	if !strings.Contains(styled, "\033[38;2;") {
		t.Errorf("attendu des séquences TrueColor RGB dans la sortie")
	}

	// Vérifie que la phase change bien la palette TrueColor du titre
	linesThinking := ui.RenderProgressLines("Génération", models.GenerationProgress{Phase: "thinking"}, time.Second, 1, 72)
	linesGenerating := ui.RenderProgressLines("Génération", models.GenerationProgress{Phase: "generating"}, time.Second, 1, 72)
	if linesThinking[0] == linesGenerating[0] {
		t.Errorf("les couleurs du titre doivent s'adapter à la phase active")
	}
}

func TestWaveBarDisappearsSymmetricallyOnBothSides(t *testing.T) {
	// Sur une piste de largeur 14 avec demi-largeur 2, span = 19 (période 38) :
	// frame 0 (demi-tour gauche, pos=-3) et frame 19 (demi-tour droit, pos=16)
	// doivent être entièrement vides ([░░░░░░░░░░░░░░]), et les frames juste
	// adjacentes symétriques (1 cellule visible d'un seul côté).
	emptyBar := "[░░░░░░░░░░░░░░]"
	leftTurnaround := ui.StripANSI(ui.RenderProgressLines("Test", models.GenerationProgress{Phase: "prompt"}, time.Second, 0, 72)[1])
	rightTurnaround := ui.StripANSI(ui.RenderProgressLines("Test", models.GenerationProgress{Phase: "prompt"}, time.Second, 19, 72)[1])

	if !strings.Contains(leftTurnaround, emptyBar) {
		t.Errorf("au demi-tour gauche (frame 0), le bloc doit disparaître entièrement (%q) : %q", emptyBar, leftTurnaround)
	}
	if !strings.Contains(rightTurnaround, emptyBar) {
		t.Errorf("au demi-tour droit (frame 19), le bloc doit disparaître entièrement (%q) : %q", emptyBar, rightTurnaround)
	}

	leftPeek := ui.StripANSI(ui.RenderProgressLines("Test", models.GenerationProgress{Phase: "prompt"}, time.Second, 1, 72)[1])
	rightPeek := ui.StripANSI(ui.RenderProgressLines("Test", models.GenerationProgress{Phase: "prompt"}, time.Second, 18, 72)[1])
	if !strings.Contains(leftPeek, "[▒░░░░░░░░░░░░░]") {
		t.Errorf("entrée côté gauche attendue '[▒░░░░░░░░░░░░░]' : %q", leftPeek)
	}
	if !strings.Contains(rightPeek, "[░░░░░░░░░░░░░▒]") {
		t.Errorf("sortie côté droit attendue '[░░░░░░░░░░░░░▒]' : %q", rightPeek)
	}
}
