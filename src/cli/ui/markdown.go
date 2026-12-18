package ui

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	mdBoldRe   = regexp.MustCompile(`\*\*(.+?)\*\*`)
	mdCodeRe   = regexp.MustCompile("`([^`]+)`")
	mdLinkRe   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	mdBulletRe = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	mdNumRe    = regexp.MustCompile(`^(\s*)(\d+)\.\s+(.*)$`)
)

// RenderMarkdownLines convertit un texte Markdown (ex: Release Notes) en lignes
// stylisées avec couleurs TrueColor, puces typographiques, mise en valeur du gras
// et du code inline, ainsi qu'un découpage propre à maxWidth colonnes.
func RenderMarkdownLines(md string, maxWidth int) []string {
	if maxWidth < 30 {
		maxWidth = 60
	}
	rawLines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []string
	inCodeBlock := false

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)

		// Bloc de code clôturé ```
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			if inCodeBlock {
				lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				if lang != "" {
					out = append(out, Muted+"  ┌─ "+lang+" "+strings.Repeat("─", maxInt(4, maxWidth-VisualLen(lang)-8))+Reset)
				} else {
					out = append(out, Muted+"  ┌"+strings.Repeat("─", maxInt(4, maxWidth-4))+Reset)
				}
			} else {
				out = append(out, Muted+"  └"+strings.Repeat("─", maxInt(4, maxWidth-4))+Reset)
			}
			continue
		}

		if inCodeBlock {
			codeLine := TruncateVisual(raw, maxWidth-6)
			out = append(out, Muted+"  │ "+Reset+Cyan+codeLine+Reset)
			continue
		}

		if trimmed == "" {
			out = append(out, "")
			continue
		}

		// Règle horizontale --- ou ***
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			out = append(out, Border+strings.Repeat("─", maxWidth-2)+Reset)
			continue
		}

		// Titres H1 / H2 / H3
		if strings.HasPrefix(trimmed, "### ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
			out = append(out, Bold+Blue+"▸ "+formatInlineMarkdown(title)+Reset)
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			out = append(out, "")
			out = append(out, Bold+Magenta+"◆ "+formatInlineMarkdown(title)+Reset)
			out = append(out, Border+strings.Repeat("─", minInt(maxWidth-2, VisualLen(title)+4))+Reset)
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			out = append(out, Bold+Cyan+title+Reset)
			out = append(out, Cyan+strings.Repeat("━", minInt(maxWidth-2, VisualLen(title)+2))+Reset)
			continue
		}

		// Citations >
		if strings.HasPrefix(trimmed, "> ") {
			quote := strings.TrimSpace(strings.TrimPrefix(trimmed, "> "))
			for _, wl := range wrapText(quote, maxWidth-6) {
				out = append(out, Magenta+"  ▎ "+Reset+Italic+Gray+formatInlineMarkdown(wl)+Reset)
			}
			continue
		}

		// Liste à puces - / * / +
		if m := mdBulletRe.FindStringSubmatch(raw); m != nil {
			indentSpaces := len(m[1])
			bullet := Cyan + "•" + Reset
			if indentSpaces >= 2 {
				bullet = Muted + "◦" + Reset
			}
			prefix := strings.Repeat(" ", indentSpaces) + " " + bullet + " "
			contIndent := strings.Repeat(" ", indentSpaces+3)
			wrapped := wrapText(m[2], maxWidth-indentSpaces-4)
			for i, wl := range wrapped {
				if i == 0 {
					out = append(out, prefix+formatInlineMarkdown(wl))
				} else {
					out = append(out, contIndent+formatInlineMarkdown(wl))
				}
			}
			continue
		}

		// Liste numérotée 1. 2.
		if m := mdNumRe.FindStringSubmatch(raw); m != nil {
			indentSpaces := len(m[1])
			numPrefix := strings.Repeat(" ", indentSpaces) + " " + Yellow + m[2] + "." + Reset + " "
			contIndent := strings.Repeat(" ", indentSpaces+len(m[2])+3)
			wrapped := wrapText(m[3], maxWidth-indentSpaces-len(m[2])-4)
			for i, wl := range wrapped {
				if i == 0 {
					out = append(out, numPrefix+formatInlineMarkdown(wl))
				} else {
					out = append(out, contIndent+formatInlineMarkdown(wl))
				}
			}
			continue
		}

		// Paragraphe standard
		for _, wl := range wrapText(trimmed, maxWidth-2) {
			out = append(out, " "+formatInlineMarkdown(wl))
		}
	}

	return out
}

func formatInlineMarkdown(s string) string {
	// Liens [texte](url) -> texte (url)
	s = mdLinkRe.ReplaceAllStringFunc(s, func(match string) string {
		parts := mdLinkRe.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		return fmt.Sprintf("%s%s%s %s(%s)%s", Underline+Cyan, parts[1], Reset, Muted, parts[2], Reset)
	})
	// Code inline `code`
	s = mdCodeRe.ReplaceAllStringFunc(s, func(match string) string {
		parts := mdCodeRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		return fmt.Sprintf("%s%s %s %s", BgCode, Yellow, parts[1], Reset)
	})
	// Gras **texte**
	s = mdBoldRe.ReplaceAllStringFunc(s, func(match string) string {
		parts := mdBoldRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		return fmt.Sprintf("%s%s%s", Bold+White, parts[1], Reset)
	})
	return s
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
