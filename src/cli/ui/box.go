package ui

import (
	"fmt"
	"strings"

	"gitelligence-bridge/models"
)

// PrintBanner affiche la bannière stylisée principale en haut du TUI
func PrintBanner(repoStatus *models.RepoStatus) {
	width := 72
	fmt.Println(Cyan + "╭" + strings.Repeat("─", width-2) + "╮" + Reset)
	fmt.Printf("%s│%s│%s\n", Cyan, PadCenter(Bold+Yellow+"⚡ GITELLIGENCE ⚡"+Reset, width-2), Cyan)
	fmt.Printf("%s│%s│%s\n", Cyan, PadCenter(Dim+"Assistant Git Intelligent"+Reset, width-2), Cyan)
	fmt.Println(Cyan + "├" + strings.Repeat("─", width-2) + "┤" + Reset)

	if repoStatus != nil && repoStatus.IsGitRepo {
		pathText := fmt.Sprintf("📁 Dépôt : %s", repoStatus.RepoPath)
		fmt.Printf("%s│  %s│%s\n", Cyan, PadRight(pathText, width-4), Cyan)

		stagedColor := Green
		if repoStatus.StagedCount == 0 {
			stagedColor = Yellow
		}
		statusText := fmt.Sprintf("🌿 Branche : %s%s%s  |  Staged : %s%d%s  |  Non-staged : %d",
			Bold+Green, repoStatus.Branch, Reset,
			stagedColor+Bold, repoStatus.StagedCount, Reset,
			repoStatus.UnstagedCount,
		)
		fmt.Printf("%s│  %s│%s\n", Cyan, PadRight(statusText, width-4), Cyan)
		if repoStatus.HasOperationInProgress() {
			opText := fmt.Sprintf("%s⚔️  Opération en cours : %s  |  Conflits : %d%s",
				Bold+Red, repoStatus.Operation, repoStatus.ConflictCount, Reset)
			fmt.Printf("%s│  %s│%s\n", Cyan, PadRight(opText, width-4), Cyan)
		}
	} else {
		errText := Red + "⚠️ Aucun dépôt Git détecté dans le répertoire courant" + Reset
		fmt.Printf("%s│  %s│%s\n", Cyan, PadRight(errText, width-4), Cyan)
	}

	fmt.Println(Cyan + "╰" + strings.Repeat("─", width-2) + "╯" + Reset)
	fmt.Println()
}

// PrintCard affiche un panneau encadré avec titre et lignes de contenu
func PrintCard(title string, lines []string, width int, borderColor string) {
	if borderColor == "" {
		borderColor = Cyan
	}
	titleFormatted := ""
	if title != "" {
		titleFormatted = " " + Bold + title + Reset + " "
	}
	topBarLen := width - 2 - VisualLen(titleFormatted)
	if topBarLen < 0 {
		topBarLen = 0
	}

	fmt.Println(borderColor + "╭─" + Reset + titleFormatted + borderColor + strings.Repeat("─", topBarLen) + "╮" + Reset)
	for _, line := range lines {
		fmt.Printf("%s│%s %s %s│%s\n", borderColor, Reset, PadRight(line, width-4), borderColor, Reset)
	}
	fmt.Println(borderColor + "╰" + strings.Repeat("─", width-2) + "╯" + Reset)
}

// PrintDiffTable affiche les fichiers modifiés avec coloration de statut
func PrintDiffTable(files []models.DiffFile, width int) {
	if len(files) == 0 {
		PrintWarning("Aucun fichier indexé (staged) pour le moment.")
		return
	}

	var lines []string
	lines = append(lines, Bold+"Fichiers détectés dans le diff indexé :"+Reset)
	lines = append(lines, Dim+strings.Repeat("─", width-6)+Reset)

	for _, f := range files {
		statusColor := Yellow
		switch f.Status {
		case "A":
			statusColor = Green
		case "D":
			statusColor = Red
		case "M":
			statusColor = Cyan
		}

		diffStats := fmt.Sprintf("(+%d / -%d)", f.Added, f.Removed)
		if f.Binary {
			diffStats = Yellow + "[Binaire]" + Reset
		}

		warning := ""
		if f.HasSecretsMasked {
			warning = " " + Red + Bold + "🔒 [Secret Masqué]" + Reset
		}

		fileLine := fmt.Sprintf(" %s[%s]%s %-34s %s%s",
			statusColor+Bold, f.Status, Reset,
			f.Path,
			diffStats,
			warning,
		)
		lines = append(lines, fileLine)
	}

	PrintCard("Modifications Staged", lines, width, Blue)
}

// PrintCommitCard affiche le message de commit structuré proposé par l'IA
func PrintCommitCard(typeStr, scope, subject, body string, width int) {
	var lines []string

	isErr := strings.ToLower(typeStr) == "erreur" || strings.ToLower(typeStr) == "error" || (typeStr == "" && subject == "")

	borderColor := Green
	cardTitle := "Proposition Conventional Commit"
	headerColor := Bold + Green

	if isErr {
		borderColor = Red
		cardTitle = "Erreur de Génération"
		headerColor = Bold + Red
		if typeStr == "" && subject == "" {
			typeStr = "erreur"
			subject = "aucune réponse du serveur (timeout ou échec IA)"
		}
	}

	header := fmt.Sprintf("%s%s%s", headerColor, typeStr, Reset)
	if scope != "" {
		header = fmt.Sprintf("%s(%s%s%s)", header, Yellow, scope, Reset)
	}
	header = fmt.Sprintf("%s: %s%s%s", header, Bold+White, subject, Reset)

	lines = append(lines, "")
	lines = append(lines, "  "+header)
	lines = append(lines, "")

	if body != "" {
		lines = append(lines, Dim+strings.Repeat("─", width-6)+Reset)
		lines = append(lines, "")
		for _, bLine := range strings.Split(body, "\n") {
			lines = append(lines, "  "+bLine)
		}
		lines = append(lines, "")
	}

	PrintCard(cardTitle, lines, width, borderColor)
}

// FormatGenerationMetricsLines formate les lignes du bilan tokens/durée pour affichage ou tests.
func FormatGenerationMetricsLines(metrics *models.GenerationMetrics) []string {
	if metrics == nil {
		return nil
	}

	durStr := FormatDurationMs(metrics.DurationMs)
	serverInfo := ""
	if metrics.ServerDurationMs > 0 {
		serverInfo = fmt.Sprintf(" (serveur %s)", FormatDurationMs(metrics.ServerDurationMs))
	}

	modelLabel := metrics.Model
	if modelLabel == "" {
		modelLabel = "LLM"
	}
	modelRunes := []rune(modelLabel)
	if len(modelRunes) > 22 {
		modelLabel = string(modelRunes[:19]) + "..."
	}

	line1 := fmt.Sprintf(" ▸ Modèle : %s%s%s  •  Durée : %s%s%s%s",
		Cyan+Bold, modelLabel, Reset,
		Yellow+Bold, durStr, Reset, Dim+serverInfo+Reset,
	)

	detailTokens := fmt.Sprintf("%d prompt + %d générés", metrics.PromptTokens, metrics.CompletionTokens)
	line2 := fmt.Sprintf(" ◈ Tokens : %s%d total%s (%s)",
		Green+Bold, metrics.TotalTokens, Reset, detailTokens,
	)

	lines := []string{line1, line2}

	var extras []string
	if metrics.TokensPerSecond > 0 {
		extras = append(extras, fmt.Sprintf("Débit moyen : %s%.1f tok/s%s", Green+Bold, metrics.TokensPerSecond, Reset))
	}
	if metrics.ThinkingTokens > 0 && metrics.OutputTokens > 0 {
		extras = append(extras, fmt.Sprintf("%s%d réfl. / %d sortie%s", Dim, metrics.ThinkingTokens, metrics.OutputTokens, Reset))
	}
	if metrics.Attempts > 1 {
		extras = append(extras, fmt.Sprintf("%s%d essais%s", Yellow, metrics.Attempts, Reset))
	}
	if len(extras) > 0 {
		const maxLineWidth = 68
		prefix := " ✦ Détail : "
		indent := strings.Repeat(" ", VisualLen(prefix))
		current := prefix + extras[0]
		for _, item := range extras[1:] {
			candidate := current + "  •  " + item
			if VisualLen(candidate) <= maxLineWidth {
				current = candidate
			} else {
				lines = append(lines, current)
				current = indent + item
			}
		}
		lines = append(lines, current)
	}

	return lines
}

// PrintGenerationMetricsCard affiche un panneau compact récapitulant la consommation de tokens et la durée.
func PrintGenerationMetricsCard(metrics *models.GenerationMetrics, width int) {
	lines := FormatGenerationMetricsLines(metrics)
	if len(lines) == 0 {
		return
	}
	PrintCard("Métriques IA", lines, width, Blue)
}

// PrintSuccess affiche un message de succès
func PrintSuccess(msg string) {
	fmt.Printf("\n  %s✔%s %s%s%s\n\n", Green, Reset, Bold+Green, msg, Reset)
}

// wrapText découpe un texte en plusieurs lignes ne dépassant pas maxWidth caractères visibles
func wrapText(text string, maxWidth int) []string {
	if maxWidth <= 10 {
		maxWidth = 60
	}
	var result []string
	paragraphs := strings.Split(text, "\n")
	for _, p := range paragraphs {
		p = strings.TrimSpace(p)
		if p == "" {
			result = append(result, "")
			continue
		}
		words := strings.Fields(p)
		if len(words) == 0 {
			continue
		}
		curr := words[0]
		for _, w := range words[1:] {
			if VisualLen(curr+" "+w) <= maxWidth {
				curr += " " + w
			} else {
				result = append(result, curr)
				curr = w
			}
		}
		if curr != "" {
			result = append(result, curr)
		}
	}
	return result
}

// PrintErrorCard affiche un encadré d'erreur standardisé et harmonisé pour toute l'application
func PrintErrorCard(title string, message string, hints ...string) {
	width := 72
	var lines []string

	if strings.TrimSpace(title) == "" {
		title = "Erreur"
	}

	lines = append(lines, "")

	// Formatage du message principal avec découpage automatique
	msgLines := wrapText(message, 62)
	for i, l := range msgLines {
		if i == 0 {
			lines = append(lines, fmt.Sprintf("  %s✖%s %s%s%s", Bold+Red, Reset, Bold+White, l, Reset))
		} else {
			lines = append(lines, fmt.Sprintf("    %s%s", l, Reset))
		}
	}

	// Suggestions et actions de dépannage optionnelles
	if len(hints) > 0 {
		lines = append(lines, "")
		lines = append(lines, "  "+Dim+strings.Repeat("─", width-8)+Reset)
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("  %s💡 Suggestions / Actions :%s", Bold+Yellow, Reset))
		for _, hint := range hints {
			hintLines := wrapText(hint, 58)
			for j, hl := range hintLines {
				if j == 0 {
					lines = append(lines, fmt.Sprintf("    • %s%s", hl, Reset))
				} else {
					lines = append(lines, fmt.Sprintf("      %s%s", hl, Reset))
				}
			}
		}
	}
	lines = append(lines, "")

	PrintCard(title, lines, width, Red)
	fmt.Println()
}

// PrintWarning affiche un avertissement
func PrintWarning(msg string) {
	fmt.Printf("\n  %s⚠️ Avertissement :%s %s\n\n", Yellow+Bold, Reset, msg)
}

// PrintInfo affiche une information
func PrintInfo(msg string) {
	fmt.Printf("  %sℹ%s %s\n", Cyan+Bold, Reset, msg)
}
