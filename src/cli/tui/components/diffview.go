package components

import (
	"fmt"
	"strconv"
	"strings"

	"gitelligence-bridge/models"
	"gitelligence-cli/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

// RenderDiffMiniBar dessine une barre proportionnelle + / - pour un fichier modifié.
func RenderDiffMiniBar(added, removed, width int, st theme.Styles) string {
	if width <= 0 {
		width = 6
	}
	total := added + removed
	if total == 0 {
		return st.Muted.Render(strings.Repeat("·", width))
	}
	g := (added * width) / total
	if added > 0 && g == 0 {
		g = 1
	}
	r := width - g
	if removed == 0 {
		g, r = width, 0
	} else if removed > 0 && r == 0 {
		g, r = width-1, 1
	}
	return lipgloss.NewStyle().Foreground(st.Theme.Success).Render(strings.Repeat("▰", g)) +
		lipgloss.NewStyle().Foreground(st.Theme.Danger).Render(strings.Repeat("▰", r))
}

// RenderUnifiedDiff formate le patch unifié d'un fichier avec numéros de lignes et coloration TrueColor.
func RenderUnifiedDiff(file models.DiffFile, width int, st theme.Styles) string {
	if width < 36 {
		width = 60
	}

	var out []string
	header := st.Heading.Render("▎ "+file.Path) + "  " +
		st.Pill(file.Status, st.Theme.Info) + "  " +
		st.Success.Render(fmt.Sprintf("+%d", file.Added)) + " " +
		st.Danger.Render(fmt.Sprintf("-%d", file.Removed))
	if file.HasSecretsMasked {
		header += "  " + st.Pill("SECRETS MASQUÉS", st.Theme.Warning)
	}
	out = append(out, header, st.Muted.Render(strings.Repeat("─", maxInt(20, width-2))))

	if file.Binary {
		out = append(out, "", st.Info.Render("◆ Fichier binaire / média détecté (image, PDF, DOCX ou archive)."))
		out = append(out, st.Muted.Render("  L'analyse du contenu est assurée directement par le backend IA/vision."))
		return strings.Join(out, "\n")
	}

	if strings.TrimSpace(file.Patch) == "" {
		out = append(out, "", st.Muted.Render("  Aucun diff textuel détaillé disponible pour ce fichier."))
		return strings.Join(out, "\n")
	}

	oldLine, newLine := 0, 0
	addLineStyle := lipgloss.NewStyle().Foreground(st.Theme.DiffAddFg).Background(st.Theme.DiffAddBg).Width(width - 2)
	delLineStyle := lipgloss.NewStyle().Foreground(st.Theme.DiffDelFg).Background(st.Theme.DiffDelBg).Width(width - 2)
	ctxLineStyle := lipgloss.NewStyle().Foreground(st.Theme.TextSecondary)
	hunkStyle := lipgloss.NewStyle().Foreground(st.Theme.AccentSecondary).Bold(true)
	gutterStyle := lipgloss.NewStyle().Foreground(st.Theme.TextMuted)

	for _, raw := range strings.Split(strings.TrimRight(file.Patch, "\n"), "\n") {
		switch {
		case strings.HasPrefix(raw, "diff "), strings.HasPrefix(raw, "index "),
			strings.HasPrefix(raw, "--- "), strings.HasPrefix(raw, "+++ "):
			out = append(out, st.Muted.Render(raw))
		case strings.HasPrefix(raw, "@@"):
			oldLine, newLine = parseHunkStart(raw)
			out = append(out, hunkStyle.Render(raw))
		case strings.HasPrefix(raw, "+"):
			num := fmt.Sprintf("     %4d │ ", newLine)
			newLine++
			out = append(out, addLineStyle.Render(num+raw))
		case strings.HasPrefix(raw, "-"):
			num := fmt.Sprintf("%4d      │ ", oldLine)
			oldLine++
			out = append(out, delLineStyle.Render(num+raw))
		default:
			num := gutterStyle.Render(fmt.Sprintf("%4d %4d │ ", oldLine, newLine))
			if oldLine > 0 || newLine > 0 {
				oldLine++
				newLine++
			}
			body := raw
			if strings.HasPrefix(body, " ") {
				body = " " + body[1:]
			}
			out = append(out, num+ctxLineStyle.Render(body))
		}
	}

	return strings.Join(out, "\n")
}

func parseHunkStart(hunk string) (int, int) {
	// Format typique : @@ -12,6 +14,9 @@
	parts := strings.Split(hunk, " ")
	oldStart, newStart := 1, 1
	for _, p := range parts {
		if strings.HasPrefix(p, "-") && len(p) > 1 {
			num := strings.SplitN(p[1:], ",", 2)[0]
			if v, err := strconv.Atoi(num); err == nil && v > 0 {
				oldStart = v
			}
		}
		if strings.HasPrefix(p, "+") && len(p) > 1 {
			num := strings.SplitN(p[1:], ",", 2)[0]
			if v, err := strconv.Atoi(num); err == nil && v > 0 {
				newStart = v
			}
		}
	}
	return oldStart, newStart
}
