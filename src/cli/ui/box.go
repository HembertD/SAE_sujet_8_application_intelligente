package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"gitelligence-bridge/models"
	"gitelligence-cli/version"
)

// resolveWidth garantit une largeur exploitable et harmonisée.
func resolveWidth(width int) int {
	if width <= 0 {
		return LayoutWidth()
	}
	if width < 12 {
		return 12
	}
	return width
}

// PrintBanner affiche la bannière principale moderne en haut du TUI.
func PrintBanner(repoStatus *models.RepoStatus) {
	width := LayoutWidth()
	inner := width - 4

	// Ligne supérieure : logo dégradé + badge de version aligné à droite
	logo := fmt.Sprintf("%s⚡ %s%s", Yellow, BrandGradient("GITELLIGENCE"), Reset)
	subtitle := Muted + "Assistant Git Intelligent" + Reset
	verBadge := Pill("v"+version.Number, Cyan)

	leftHeader := logo + "  " + subtitle
	gap := inner - VisualLen(leftHeader) - VisualLen(verBadge)
	if gap < 1 {
		leftHeader = logo
		gap = inner - VisualLen(leftHeader) - VisualLen(verBadge)
	}
	if gap < 1 {
		gap = 1
	}
	headerLine := leftHeader + strings.Repeat(" ", gap) + verBadge

	fmt.Println(Cyan + "╭" + strings.Repeat("─", width-2) + "╮" + Reset)
	fmt.Printf("%s│%s %s %s│%s\n", Cyan, Reset, PadRight(headerLine, inner), Cyan, Reset)
	fmt.Println(Cyan + "├" + strings.Repeat("─", width-2) + "┤" + Reset)

	if repoStatus != nil && repoStatus.IsGitRepo {
		repoName := filepath.Base(repoStatus.RepoPath)
		if repoName == "" || repoName == "." {
			repoName = repoStatus.RepoPath
		}
		pathDisplay := TruncateVisual(repoStatus.RepoPath, inner-12)
		pathText := fmt.Sprintf("%s📁 Dépôt :%s %s%s%s %s(%s)%s",
			Gray, Reset, Bold+White, repoName, Reset, Muted, pathDisplay, Reset)
		if VisualLen(pathText) > inner {
			pathText = fmt.Sprintf("%s📁 Dépôt :%s %s", Gray, Reset, TruncateVisual(repoStatus.RepoPath, inner-12))
		}
		fmt.Printf("%s│%s %s %s│%s\n", Cyan, Reset, PadRight(pathText, inner), Cyan, Reset)

		stagedColor := Green
		if repoStatus.StagedCount == 0 {
			stagedColor = Yellow
		}
		unstagedColor := Gray
		if repoStatus.UnstagedCount > 0 {
			unstagedColor = Yellow
		}
		statusText := fmt.Sprintf("🌿 %s%s%s  %s│%s  Staged : %s%d%s  %s│%s  Non-staged : %s%d%s",
			Bold+Green, repoStatus.Branch, Reset,
			Border, Reset,
			stagedColor+Bold, repoStatus.StagedCount, Reset,
			Border, Reset,
			unstagedColor+Bold, repoStatus.UnstagedCount, Reset,
		)
		fmt.Printf("%s│%s %s %s│%s\n", Cyan, Reset, PadRight(statusText, inner), Cyan, Reset)

		if repoStatus.HasOperationInProgress() {
			opText := fmt.Sprintf("%s⚔️  Opération en cours : %s  │  Conflits : %d%s",
				Bold+Red, repoStatus.Operation, repoStatus.ConflictCount, Reset)
			fmt.Printf("%s│%s %s %s│%s\n", Cyan, Reset, PadRight(opText, inner), Cyan, Reset)
		}
	} else {
		errText := Red + "⚠️  Aucun dépôt Git détecté dans le répertoire courant" + Reset
		fmt.Printf("%s│%s %s %s│%s\n", Cyan, Reset, PadRight(errText, inner), Cyan, Reset)
	}

	fmt.Println(Cyan + "╰" + strings.Repeat("─", width-2) + "╯" + Reset)
	fmt.Println()
}

// PrintAppHeader affiche la bannière principale suivie d'un fil d'Ariane contextuel.
func PrintAppHeader(repoStatus *models.RepoStatus, breadcrumb ...string) {
	PrintBanner(repoStatus)
	if len(breadcrumb) > 0 {
		fmt.Printf("  %s\n\n", Breadcrumb(breadcrumb...))
	}
}

// PrintCard affiche un panneau encadré aux bordures arrondies avec titre et alignement Unicode exact.
func PrintCard(title string, lines []string, width int, borderColor string) {
	width = resolveWidth(width)
	if borderColor == "" {
		borderColor = Cyan
	}
	titleFormatted := ""
	if title != "" {
		titleFormatted = " " + Bold + White + title + Reset + " "
	}
	topBarLen := width - 3 - VisualLen(titleFormatted)
	if topBarLen < 0 {
		topBarLen = 0
	}

	fmt.Println(borderColor + "╭─" + Reset + titleFormatted + borderColor + strings.Repeat("─", topBarLen) + "╮" + Reset)
	inner := width - 4
	for _, line := range lines {
		fmt.Printf("%s│%s %s %s│%s\n", borderColor, Reset, PadRight(line, inner), borderColor, Reset)
	}
	fmt.Println(borderColor + "╰" + strings.Repeat("─", width-2) + "╯" + Reset)
}

// PrintSectionedCard affiche un tableau de bord multi-sections avec alignement automatique des colonnes clé/valeur.
func PrintSectionedCard(title string, sections []CardSection, width int, borderColor string) {
	width = resolveWidth(width)
	if borderColor == "" {
		borderColor = Cyan
	}
	inner := width - 4

	// Calcule la largeur maximale des libellés sur toutes les sections pour un alignement parfait.
	maxLabel := 0
	for _, sec := range sections {
		for _, r := range sec.Rows {
			if l := VisualLen(r.Label); l > maxLabel {
				maxLabel = l
			}
		}
	}
	if maxLabel > inner/2 {
		maxLabel = inner / 2
	}

	var lines []string
	for sIdx, sec := range sections {
		if sIdx > 0 {
			lines = append(lines, Border+strings.Repeat("─", inner)+Reset)
		}
		if sec.Title != "" {
			lines = append(lines, fmt.Sprintf(" %s%s%s", Bold+Cyan, sec.Title, Reset))
		}
		for _, row := range sec.Rows {
			paddedLabel := PadRight(Gray+row.Label+Reset, maxLabel)
			lines = append(lines, fmt.Sprintf("  %s  %s%s%s  %s", paddedLabel, Border, "│", Reset, row.Value))
		}
		for _, extra := range sec.Lines {
			lines = append(lines, extra)
		}
	}

	PrintCard(title, lines, width, borderColor)
}

// PrintDiffTable affiche les fichiers modifiés avec statut coloré, barre visuelle et bilan global.
func PrintDiffTable(files []models.DiffFile, width int) {
	if len(files) == 0 {
		PrintWarning("Aucun fichier indexé (staged) pour le moment.")
		return
	}
	width = resolveWidth(width)
	inner := width - 4

	var lines []string
	totalAdded := 0
	totalRemoved := 0
	secretCount := 0

	// Largeur dynamique de la colonne chemin
	pathCol := inner - 32
	if pathCol < 24 {
		pathCol = 24
	}

	header := fmt.Sprintf(" %s%-6s%s %s%s%s %s%s%s",
		Muted, "ÉTAT", Reset,
		Muted, PadRight("FICHIER", pathCol), Reset,
		Muted, "MODIFICATIONS", Reset,
	)
	lines = append(lines, header)
	lines = append(lines, Border+strings.Repeat("─", inner)+Reset)

	for _, f := range files {
		totalAdded += f.Added
		totalRemoved += f.Removed
		if f.HasSecretsMasked {
			secretCount++
		}

		statusColor := Yellow
		switch f.Status {
		case "A":
			statusColor = Green
		case "D":
			statusColor = Red
		case "M":
			statusColor = Cyan
		case "R":
			statusColor = Magenta
		}

		var statsCol string
		if f.Binary {
			statsCol = Pill("BINAIRE", Yellow)
		} else {
			bar := RenderDiffBar(f.Added, f.Removed, 6)
			statsCol = fmt.Sprintf("%s %s+%d%s/%s-%d%s", bar, Green, f.Added, Muted, Red, f.Removed, Reset)
		}

		warning := ""
		if f.HasSecretsMasked {
			warning = " " + Red + "🔒 Secret" + Reset
		}

		displayPath := TruncateVisual(f.Path, pathCol)
		fileLine := fmt.Sprintf(" %s[%s]%s   %s %s%s",
			statusColor+Bold, f.Status, Reset,
			PadRight(White+displayPath+Reset, pathCol),
			statsCol,
			warning,
		)
		lines = append(lines, fileLine)
	}

	lines = append(lines, Border+strings.Repeat("─", inner)+Reset)
	summary := fmt.Sprintf(" %s%d fichier(s)%s  %s•%s  %s+%d ajouts%s  %s•%s  %s-%d suppressions%s",
		Bold+White, len(files), Reset,
		Muted, Reset,
		Green, totalAdded, Reset,
		Muted, Reset,
		Red, totalRemoved, Reset,
	)
	if secretCount > 0 {
		summary += fmt.Sprintf("  %s•%s  %s🔒 %d secret(s) masqué(s)%s", Muted, Reset, Red, secretCount, Reset)
	}
	lines = append(lines, summary)

	PrintCard("Modifications Staged", lines, width, Blue)
}

// PrintCommitCard affiche le message de commit structuré proposé par l'IA.
func PrintCommitCard(typeStr, scope, subject, body string, width int) {
	width = resolveWidth(width)
	inner := width - 4
	var lines []string

	isErr := strings.ToLower(typeStr) == "erreur" || strings.ToLower(typeStr) == "error" || (typeStr == "" && subject == "")

	borderColor := Green
	cardTitle := "Proposition Conventional Commit"
	typeColor := CommitTypeColor(typeStr)

	if isErr {
		borderColor = Red
		cardTitle = "Erreur de Génération"
		typeColor = Red
		if typeStr == "" && subject == "" {
			typeStr = "erreur"
			subject = "aucune réponse du serveur (timeout ou échec IA)"
		}
	}

	header := fmt.Sprintf("%s%s%s", Bold+typeColor, typeStr, Reset)
	if scope != "" {
		header = fmt.Sprintf("%s(%s%s%s)", header, Yellow, scope, Reset)
	}
	header = fmt.Sprintf("%s: %s%s%s", header, Bold+White, subject, Reset)

	lines = append(lines, "")
	lines = append(lines, "  "+header)
	lines = append(lines, "")

	if body != "" {
		lines = append(lines, Border+strings.Repeat("─", inner)+Reset)
		lines = append(lines, "")
		for _, rawLine := range strings.Split(body, "\n") {
			if strings.TrimSpace(rawLine) == "" {
				lines = append(lines, "")
				continue
			}
			for _, wl := range wrapText(rawLine, inner-4) {
				lines = append(lines, "  "+Gray+wl+Reset)
			}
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
	PrintCard("Métriques IA", lines, resolveWidth(width), Blue)
}

// PrintSuccess affiche un message de succès.
func PrintSuccess(msg string) {
	fmt.Printf("\n  %s✔%s %s%s%s\n\n", Green, Reset, Bold+Green, msg, Reset)
}

// wrapText découpe un texte en plusieurs lignes ne dépassant pas maxWidth colonnes visibles.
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

// PrintErrorCard affiche un encadré d'erreur standardisé et harmonisé pour toute l'application.
func PrintErrorCard(title string, message string, hints ...string) {
	width := LayoutWidth()
	inner := width - 4
	var lines []string

	if strings.TrimSpace(title) == "" {
		title = "Erreur"
	}

	lines = append(lines, "")

	msgLines := wrapText(message, inner-6)
	for i, l := range msgLines {
		if i == 0 {
			lines = append(lines, fmt.Sprintf("  %s✖%s %s%s%s", Bold+Red, Reset, Bold+White, l, Reset))
		} else {
			lines = append(lines, fmt.Sprintf("    %s%s", l, Reset))
		}
	}

	if len(hints) > 0 {
		lines = append(lines, "")
		lines = append(lines, "  "+Border+strings.Repeat("─", inner-4)+Reset)
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("  %s💡 Suggestions / Actions :%s", Bold+Yellow, Reset))
		for _, hint := range hints {
			hintLines := wrapText(hint, inner-10)
			for j, hl := range hintLines {
				if j == 0 {
					lines = append(lines, fmt.Sprintf("    %s•%s %s", Yellow, Reset, hl))
				} else {
					lines = append(lines, fmt.Sprintf("      %s", hl))
				}
			}
		}
	}
	lines = append(lines, "")

	PrintCard(title, lines, width, Red)
	fmt.Println()
}

// PrintWarning affiche un avertissement.
func PrintWarning(msg string) {
	fmt.Printf("\n  %s⚠️  Avertissement :%s %s\n\n", Yellow+Bold, Reset, msg)
}

// PrintInfo affiche une information.
func PrintInfo(msg string) {
	fmt.Printf("  %sℹ%s %s\n", Cyan+Bold, Reset, msg)
}
