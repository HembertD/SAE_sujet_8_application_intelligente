package components

import (
	"regexp"
	"strings"

	"gitelligence-cli/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

var (
	reInlineCode = regexp.MustCompile("`([^`]+)`")
	reInlineBold = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reInlineLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
)

// RenderMarkdown met en forme du Markdown (release notes, résumés) avec une typographie
// épurée et sans surcharge visuelle, calquée sur le thème actif.
func RenderMarkdown(md string, width int, st theme.Styles) string {
	if width < 32 {
		width = 64
	}
	rawLines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []string
	inCode := false
	codeLang := ""

	codeFrameStyle := lipgloss.NewStyle().
		BorderLeft(true).
		BorderStyle(lipgloss.Border{Left: "│"}).
		BorderForeground(st.Theme.Border).
		PaddingLeft(1).
		Foreground(st.Theme.TextPrimary)

	quoteStyle := lipgloss.NewStyle().
		BorderLeft(true).
		BorderStyle(lipgloss.Border{Left: "▎"}).
		BorderForeground(st.Theme.AccentSecondary).
		PaddingLeft(1).
		Foreground(st.Theme.TextSecondary).
		Italic(true)

	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if !inCode {
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				lbl := "code"
				if codeLang != "" {
					lbl = codeLang
				}
				out = append(out, st.Muted.Render("┌─ "+lbl))
			} else {
				inCode = false
				codeLang = ""
				out = append(out, st.Muted.Render("└─"))
			}
			continue
		}
		if inCode {
			out = append(out, codeFrameStyle.Render(line))
			continue
		}

		switch {
		case trimmed == "":
			out = append(out, "")
		case trimmed == "---" || trimmed == "***":
			out = append(out, st.Muted.Render(strings.Repeat("─", minInt(width-4, 48))))
		case strings.HasPrefix(trimmed, "# "):
			title := strings.TrimPrefix(trimmed, "# ")
			out = append(out,
				st.Accent.Render("◆ "+title),
				st.Muted.Render(strings.Repeat("─", minInt(width-4, lipgloss.Width(title)+4))),
			)
		case strings.HasPrefix(trimmed, "## "):
			title := strings.TrimPrefix(trimmed, "## ")
			out = append(out, "", st.AccentAlt.Render("▸ "+title))
		case strings.HasPrefix(trimmed, "### "):
			title := strings.TrimPrefix(trimmed, "### ")
			out = append(out, st.Heading.Render("  › "+title))
		case strings.HasPrefix(trimmed, "> "):
			q := strings.TrimPrefix(trimmed, "> ")
			out = append(out, quoteStyle.Render(renderInlineMarkdown(q, st)))
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* "):
			indent := countLeadingSpaces(line)
			bullet := st.Accent.Render("▸")
			pad := "  "
			if indent >= 2 {
				bullet = st.Muted.Render("◦")
				pad = "    "
			}
			item := strings.TrimSpace(trimmed[2:])
			out = append(out, pad+bullet+" "+renderInlineMarkdown(item, st))
		default:
			out = append(out, "  "+renderInlineMarkdown(trimmed, st))
		}
	}

	return strings.Join(out, "\n")
}

func renderInlineMarkdown(s string, st theme.Styles) string {
	s = reInlineLink.ReplaceAllStringFunc(s, func(m string) string {
		sub := reInlineLink.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		return st.Info.Render(sub[1]) + " " + st.Muted.Render("("+sub[2]+")")
	})
	s = reInlineCode.ReplaceAllStringFunc(s, func(m string) string {
		sub := reInlineCode.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		return lipgloss.NewStyle().
			Foreground(st.Theme.Gold).
			Background(st.Theme.Elevated).
			Padding(0, 1).
			Render(sub[1])
	})
	s = reInlineBold.ReplaceAllStringFunc(s, func(m string) string {
		sub := reInlineBold.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		return st.Heading.Render(sub[1])
	})
	return s
}

func countLeadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else {
			break
		}
	}
	return n
}
