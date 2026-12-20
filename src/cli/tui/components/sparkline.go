package components

import (
	"fmt"
	"strings"
	"time"

	"gitelligence-bridge/models"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

var sparkBlocks = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// RenderSparkline génère une courbe compacte Unicode à partir d'échantillons de débit.
func RenderSparkline(samples []float64, width int, st theme.Styles) string {
	if width <= 0 {
		width = 16
	}
	if len(samples) == 0 {
		return st.Muted.Render(strings.Repeat("▁", width))
	}

	// Aligne les échantillons sur la largeur demandée (prend les plus récents).
	view := samples
	if len(view) > width {
		view = view[len(view)-width:]
	}

	maxVal := 1.0
	for _, v := range view {
		if v > maxVal {
			maxVal = v
		}
	}

	var sb strings.Builder
	if len(view) < width {
		sb.WriteString(st.Muted.Render(strings.Repeat("▁", width-len(view))))
	}

	barStyle := lipgloss.NewStyle().Foreground(st.Theme.AccentSecondary)
	peakStyle := lipgloss.NewStyle().Foreground(st.Theme.Success)

	for _, v := range view {
		if v <= 0 {
			sb.WriteString(st.Muted.Render("▁"))
			continue
		}
		idx := int((v / maxVal) * float64(len(sparkBlocks)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparkBlocks) {
			idx = len(sparkBlocks) - 1
		}
		ch := string(sparkBlocks[idx])
		if idx >= len(sparkBlocks)-2 {
			sb.WriteString(peakStyle.Render(ch))
		} else {
			sb.WriteString(barStyle.Render(ch))
		}
	}
	return sb.String()
}

// RenderProgressBar dessine une barre de balayage fluide pour les phases d'inférence LLM.
func RenderProgressBar(tick, width int, phase string, st theme.Styles) string {
	if width < 8 {
		width = 20
	}
	color := st.Theme.AccentPrimary
	switch phase {
	case "thinking":
		color = st.Theme.Gold
	case "generating":
		color = st.Theme.Success
	case "vision":
		color = st.Theme.Info
	case "retry":
		color = st.Theme.Danger
	}
	span := width + 4
	step := tick % (span * 2)
	pos := step - 2
	if step > span {
		pos = span - (step - span) - 2
	}

	active := lipgloss.NewStyle().Foreground(color)
	mid := lipgloss.NewStyle().Foreground(st.Theme.TextSecondary)
	dim := lipgloss.NewStyle().Foreground(st.Theme.Border)

	var sb strings.Builder
	for i := 0; i < width; i++ {
		d := i - pos
		if d < 0 {
			d = -d
		}
		switch {
		case d <= 1:
			sb.WriteString(active.Render("█"))
		case d == 2:
			sb.WriteString(mid.Render("▓"))
		default:
			sb.WriteString(dim.Render("░"))
		}
	}
	return "[" + sb.String() + "]"
}

// RenderPipelineBar affiche la frise des phases du pipeline IA.
func RenderPipelineBar(activePhase string, st theme.Styles) string {
	type phaseItem struct {
		id    string
		label string
	}
	phases := []phaseItem{
		{id: "context", label: "Contexte"},
		{id: "thinking", label: "Réflexion"},
		{id: "generating", label: "Génération"},
		{id: "validating", label: "Validation"},
	}

	activeIdx := 0
	for i, p := range phases {
		if p.id == activePhase || (activePhase == "vision" && p.id == "context") {
			activeIdx = i
			break
		}
	}

	parts := make([]string, 0, len(phases))
	for i, p := range phases {
		switch {
		case i < activeIdx:
			parts = append(parts, st.Success.Render("✓ "+p.label))
		case i == activeIdx:
			parts = append(parts, st.Accent.Render("● "+p.label))
		default:
			parts = append(parts, st.Muted.Render("○ "+p.label))
		}
	}
	return strings.Join(parts, st.Muted.Render("  ›  "))
}

// RenderTelemetryPanel rend le panneau complet de progression IA temps réel.
func RenderTelemetryPanel(
	title string,
	prog models.GenerationProgress,
	elapsed time.Duration,
	throughput *core.RingBuffer[float64],
	tick int,
	width int,
	st theme.Styles,
) string {
	if width < 40 {
		width = 60
	}
	if elapsed <= 0 && prog.ElapsedMs > 0 {
		elapsed = time.Duration(prog.ElapsedMs) * time.Millisecond
	}
	phase := prog.Phase
	if phase == "" {
		phase = "thinking"
	}

	detail := prog.Detail
	if detail == "" {
		detail = "Préparation du contexte et inférence Ollama..."
	}

	var samples []float64
	if throughput != nil {
		samples = throughput.Values()
	}

	barW := minInt(32, maxInt(14, width-14))
	lines := []string{
		st.Title.Render("◆ "+title) + "   " + st.Muted.Render(fmt.Sprintf("%.1fs", elapsed.Seconds())),
		"",
		RenderPipelineBar(phase, st),
		"",
		RenderProgressBar(tick, barW, phase, st),
		"",
		st.Secondary.Render(detail),
	}

	if prog.TotalTokens > 0 || prog.PromptTokens > 0 || prog.TokensPerSecond > 0 {
		lines = append(lines, "")
		lines = append(lines,
			st.KVRow("Tokens", fmt.Sprintf("prompt %d  ·  sortie %d  ·  total %d", prog.PromptTokens, prog.CompletionTokens, prog.TotalTokens), 10),
			st.KVRow("Débit", fmt.Sprintf("%.1f tok/s   %s", prog.TokensPerSecond, RenderSparkline(samples, 16, st)), 10),
		)
	}
	if prog.Model != "" {
		lines = append(lines, st.KVRow("Modèle", st.Gold.Render(prog.Model), 10))
	}
	lines = append(lines, "", st.Muted.Render("Appuyez sur Esc pour interrompre la génération."))

	return lipgloss.NewStyle().
		BorderLeft(true).
		BorderStyle(lipgloss.Border{Left: "▎"}).
		BorderForeground(st.Theme.AccentPrimary).
		Padding(0, 2).
		Width(minInt(width, 80)).
		Render(strings.Join(lines, "\n"))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
