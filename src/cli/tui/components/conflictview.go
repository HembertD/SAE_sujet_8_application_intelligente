package components

import (
	"fmt"
	"strings"

	"gitelligence-bridge/models"
	"gitelligence-cli/tui/theme"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type conflictZone int

const (
	zoneNormal conflictZone = iota
	zoneOurs
	zoneBase
	zoneTheirs
)

// RenderConflictFile formate un fichier contenant des marqueurs de conflit Git
// (<<<<<<< / ||||||| / ======= / >>>>>>>) avec un rendu inspiré de l'éditeur de fusion VS Code :
// bandeaux Current Change (Ma version) en vert, Incoming Change (Entrante) en bleu et numéros de lignes.
func RenderConflictFile(filePath, content string, width int, st theme.Styles) string {
	if width < 40 {
		width = 64
	}
	innerW := maxInt(36, width-2)

	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	rawLines := strings.Split(strings.TrimRight(normalized, "\n"), "\n")

	oursHeaderStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(st.Theme.Success).
		Background(lipgloss.Color("#0F2D24")).
		Width(innerW)
	oursLineStyle := lipgloss.NewStyle().
		Foreground(st.Theme.DiffAddFg).
		Background(st.Theme.DiffAddBg).
		Width(innerW)

	baseHeaderStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(st.Theme.Gold).
		Background(lipgloss.Color("#292110")).
		Width(innerW)
	baseLineStyle := lipgloss.NewStyle().
		Foreground(st.Theme.Gold).
		Background(lipgloss.Color("#1E180C")).
		Width(innerW)

	theirsHeaderStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#60A5FA")).
		Background(lipgloss.Color("#10243E")).
		Width(innerW)
	theirsLineStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#93C5FD")).
		Background(lipgloss.Color("#0E1C33")).
		Width(innerW)

	gutterStyle := lipgloss.NewStyle().Foreground(st.Theme.TextMuted)
	ctxStyle := lipgloss.NewStyle().Foreground(st.Theme.TextSecondary)

	// Pré-calcul des lignes proches d'un conflit si le fichier est volumineux (> 120 lignes)
	foldLong := len(rawLines) > 120
	nearConflict := make([]bool, len(rawLines))
	if foldLong {
		inConflict := false
		for i, l := range rawLines {
			if strings.HasPrefix(l, "<<<<<<<") {
				inConflict = true
			}
			if inConflict || strings.HasPrefix(l, ">>>>>>>") {
				for d := maxInt(0, i-3); d <= minInt(len(rawLines)-1, i+3); d++ {
					nearConflict[d] = true
				}
			}
			if strings.HasPrefix(l, ">>>>>>>") {
				inConflict = false
			}
		}
	}

	var out []string
	zone := zoneNormal
	conflictIdx := 0
	hiddenCount := 0

	flushHidden := func() {
		if hiddenCount > 0 {
			out = append(out, st.Muted.Render(fmt.Sprintf("     ⋮  %d ligne(s) identique(s) masquée(s)", hiddenCount)))
			hiddenCount = 0
		}
	}

	for idx, line := range rawLines {
		lineNo := idx + 1
		switch {
		case strings.HasPrefix(line, "<<<<<<<"):
			flushHidden()
			conflictIdx++
			zone = zoneOurs
			branchLabel := strings.TrimSpace(strings.TrimPrefix(line, "<<<<<<<"))
			if branchLabel == "" {
				branchLabel = "HEAD"
			}
			out = append(out, oursHeaderStyle.Render(fmt.Sprintf(" ▾ Conflit #%d · Current Change (Ma version : %s)", conflictIdx, branchLabel)))
		case strings.HasPrefix(line, "|||||||") && zone == zoneOurs:
			zone = zoneBase
			out = append(out, baseHeaderStyle.Render(" ── Base commune (diff3)"))
		case strings.HasPrefix(line, "=======") && (zone == zoneOurs || zone == zoneBase):
			zone = zoneTheirs
			out = append(out, theirsHeaderStyle.Render(" ── Incoming Change (Version entrante)"))
		case strings.HasPrefix(line, ">>>>>>>") && (zone == zoneTheirs || zone == zoneOurs || zone == zoneBase):
			branchLabel := strings.TrimSpace(strings.TrimPrefix(line, ">>>>>>>"))
			if branchLabel != "" {
				out = append(out, theirsHeaderStyle.Render(fmt.Sprintf(" ▴ Fin Conflit #%d (%s)", conflictIdx, branchLabel)))
			} else {
				out = append(out, theirsHeaderStyle.Render(fmt.Sprintf(" ▴ Fin Conflit #%d", conflictIdx)))
			}
			zone = zoneNormal
		default:
			if foldLong && zone == zoneNormal && !nearConflict[idx] {
				hiddenCount++
				continue
			}
			flushHidden()
			numPrefix := fmt.Sprintf("%4d │ ", lineNo)
			cleanLine := strings.ReplaceAll(line, "\t", "    ")
			text := ansi.Truncate(numPrefix+cleanLine, innerW, "…")
			switch zone {
			case zoneOurs:
				out = append(out, oursLineStyle.Render(text))
			case zoneBase:
				out = append(out, baseLineStyle.Render(text))
			case zoneTheirs:
				out = append(out, theirsLineStyle.Render(text))
			default:
				body := ansi.Truncate(cleanLine, maxInt(8, innerW-len(numPrefix)), "…")
				out = append(out, gutterStyle.Render(numPrefix)+ctxStyle.Render(body))
			}
		}
	}
	flushHidden()

	if conflictIdx == 0 && len(rawLines) == 1 && rawLines[0] == "" {
		return st.Muted.Render("  Fichier vide : " + filePath)
	}
	return strings.Join(out, "\n")
}

// RenderConflictProposal met en forme les sections résolues par l'IA dans la même grammaire VS Code.
func RenderConflictProposal(proposal *models.ConflictResolution, width int, st theme.Styles) string {
	if proposal == nil {
		return ""
	}
	if width < 40 {
		width = 64
	}
	innerW := maxInt(36, width-2)

	oursHead := lipgloss.NewStyle().Bold(true).Foreground(st.Theme.Success).Background(lipgloss.Color("#0F2D24")).Width(innerW)
	oursRow := lipgloss.NewStyle().Foreground(st.Theme.DiffAddFg).Background(st.Theme.DiffAddBg).Width(innerW)
	theirsHead := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#60A5FA")).Background(lipgloss.Color("#10243E")).Width(innerW)
	theirsRow := lipgloss.NewStyle().Foreground(lipgloss.Color("#93C5FD")).Background(lipgloss.Color("#0E1C33")).Width(innerW)
	aiHead := lipgloss.NewStyle().Bold(true).Foreground(st.Theme.AccentSecondary).Background(st.Theme.Elevated).Width(innerW)
	aiRow := lipgloss.NewStyle().Foreground(st.Theme.TextPrimary).Background(st.Theme.Surface).Width(innerW)

	var sb strings.Builder
	for i, s := range proposal.Sections {
		sb.WriteString(st.Title.Render(fmt.Sprintf("◆ Section %d/%d (lignes %d à %d)", i+1, len(proposal.Sections), s.StartLine, s.EndLine)))
		sb.WriteString("\n")
		sb.WriteString(oursHead.Render(" ▾ Current Change — Ma version"))
		sb.WriteString("\n")
		for _, l := range strings.Split(strings.TrimRight(s.Ours, "\n"), "\n") {
			sb.WriteString(oursRow.Render("   │ " + l))
			sb.WriteString("\n")
		}
		sb.WriteString(theirsHead.Render(" ── Incoming Change — Version entrante"))
		sb.WriteString("\n")
		for _, l := range strings.Split(strings.TrimRight(s.Theirs, "\n"), "\n") {
			sb.WriteString(theirsRow.Render("   │ " + l))
			sb.WriteString("\n")
		}
		sb.WriteString(aiHead.Render(" ✦ Proposition de l'IA"))
		sb.WriteString("\n")
		for _, l := range strings.Split(strings.TrimRight(s.ResolvedCode, "\n"), "\n") {
			sb.WriteString(aiRow.Render("   │ " + l))
			sb.WriteString("\n")
		}
		if strings.TrimSpace(s.Explanation) != "" {
			sb.WriteString(st.Muted.Render("   ▸ " + strings.TrimSpace(s.Explanation)))
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}
	return sb.String()
}
