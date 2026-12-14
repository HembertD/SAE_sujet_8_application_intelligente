package components

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// CompositeOverlay superpose une fenêtre flottante centrée (palette, aide, confirmation)
// par-dessus la vue de base en atténuant doucement l'arrière-plan, sans effacer le contexte.
func CompositeOverlay(base, overlay string, width, height int) string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	baseLines := normalizeCanvasLines(base, width, height)
	dimStyle := lipgloss.NewStyle().Faint(true)

	// Atténue l'arrière-plan en conservant la géométrie exacte du canvas
	for i, line := range baseLines {
		plain := ansi.Strip(line)
		baseLines[i] = dimStyle.Render(padRightVisual(plain, width))
	}

	ovLines := strings.Split(strings.TrimRight(overlay, "\n"), "\n")
	ovHeight := len(ovLines)
	ovWidth := 0
	for _, l := range ovLines {
		if w := ansi.StringWidth(l); w > ovWidth {
			ovWidth = w
		}
	}

	startY := (height - ovHeight) / 2
	if startY < 0 {
		startY = 0
	}
	startX := (width - ovWidth) / 2
	if startX < 0 {
		startX = 0
	}

	for i, ovLine := range ovLines {
		y := startY + i
		if y < 0 || y >= len(baseLines) {
			continue
		}
		ovW := ansi.StringWidth(ovLine)
		if ovW > width {
			ovLine = ansi.Truncate(ovLine, width, "…")
			ovW = ansi.StringWidth(ovLine)
		}
		bg := baseLines[y]
		bgPlain := ansi.Strip(bg)

		left := ""
		if startX > 0 {
			left = dimStyle.Render(ansi.Cut(bgPlain, 0, startX))
		}
		rightStart := startX + ovW
		right := ""
		if rightStart < width {
			right = dimStyle.Render(ansi.Cut(bgPlain, rightStart, width))
		}
		baseLines[y] = left + ovLine + right
	}

	return strings.Join(baseLines, "\n")
}

func normalizeCanvasLines(content string, width, height int) []string {
	raw := strings.Split(content, "\n")
	lines := make([]string, height)
	for i := 0; i < height; i++ {
		if i < len(raw) {
			lines[i] = raw[i]
		} else {
			lines[i] = strings.Repeat(" ", width)
		}
	}
	return lines
}

func padRightVisual(s string, width int) string {
	w := ansi.StringWidth(s)
	if w > width {
		return ansi.Truncate(s, width, "")
	}
	if w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}
