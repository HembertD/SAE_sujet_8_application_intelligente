package ui

import (
	"fmt"
	"os"
	"strings"

	"gitelligence-bridge/models"
)

// FilterCommits filtre une liste de commits par SHA, tag, message ou auteur (insensible à la casse).
func FilterCommits(commits []models.CommitItem, query string) []models.CommitItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return commits
	}
	out := make([]models.CommitItem, 0, len(commits))
	for _, c := range commits {
		if strings.Contains(strings.ToLower(c.Sha), q) ||
			strings.Contains(strings.ToLower(c.Tag), q) ||
			strings.Contains(strings.ToLower(c.Message), q) ||
			strings.Contains(strings.ToLower(c.Author), q) {
			out = append(out, c)
		}
	}
	return out
}

// SelectCommit affiche un sélecteur interactif avancé au clavier pour choisir un commit.
//
// Touches :
//   - Flèches Haut/Bas ou j/k : déplacer le curseur
//   - Page Up / Page Down : défilement par bloc
//   - Home / End ou g / G : début / fin de l'historique
//   - / : activer la recherche instantanée par SHA, tag, message ou auteur
//   - Entrée : valider la sélection
//   - Échap ou q : annuler (ou vider la recherche active)
func SelectCommit(commits []models.CommitItem, title string, defaultIndex int) (models.CommitItem, bool, error) {
	if len(commits) == 0 {
		return models.CommitItem{}, true, fmt.Errorf("aucun commit disponible dans l'historique")
	}

	if !IsInteractiveStdin() {
		idx := defaultIndex
		if idx < 0 || idx >= len(commits) {
			idx = 0
		}
		return commits[idx], false, nil
	}

	restore, err := EnterRawMode()
	if err != nil {
		idx := defaultIndex
		if idx < 0 || idx >= len(commits) {
			idx = 0
		}
		return commits[idx], false, nil
	}
	defer restore()

	fmt.Print(HideCursor)

	selectedIndex := defaultIndex
	if selectedIndex < 0 {
		selectedIndex = 0
	}
	if selectedIndex >= len(commits) {
		selectedIndex = len(commits) - 1
	}

	searchMode := false
	searchQuery := ""
	totalLinesRendered := 0

	for {
		visible := FilterCommits(commits, searchQuery)
		if selectedIndex >= len(visible) {
			selectedIndex = len(visible) - 1
		}
		if selectedIndex < 0 {
			selectedIndex = 0
		}

		viewportSize := 10
		if len(visible) < viewportSize && len(visible) > 0 {
			viewportSize = len(visible)
		}
		if len(visible) == 0 {
			viewportSize = 1
		}

		lines := renderCommitSelectorLines(title, visible, len(commits), selectedIndex, viewportSize, searchMode, searchQuery)

		if totalLinesRendered > 0 {
			fmt.Printf("\r\033[%dA", totalLinesRendered)
		}
		for _, l := range lines {
			fmt.Println("\r" + l + "\033[K")
		}
		// Si la liste filtrée est plus courte que le rendu précédent, efface le surplus en dessous.
		if len(lines) < totalLinesRendered {
			fmt.Print("\033[J")
		}
		totalLinesRendered = len(lines)

		buf := make([]byte, 16)
		n, readErr := os.Stdin.Read(buf)
		if readErr != nil || n == 0 {
			return models.CommitItem{}, true, readErr
		}

		// Mode recherche active : saisie de caractères pour filtrer en direct
		if searchMode {
			for i := 0; i < n; i++ {
				b := buf[i]
				if b == '\r' || b == '\n' {
					searchMode = false
					break
				}
				if b == 27 && i == n-1 {
					searchMode = false
					searchQuery = ""
					selectedIndex = 0
					break
				}
				if b == 27 && i+2 < n && buf[i+1] == '[' {
					switch buf[i+2] {
					case 'A':
						selectedIndex--
					case 'B':
						selectedIndex++
					}
					i += 2
					continue
				}
				if b == 3 { // Ctrl+C
					fmt.Printf("\r\033[%dA\033[J", totalLinesRendered)
					return models.CommitItem{}, true, nil
				}
				if b == 127 || b == 8 { // Backspace
					runes := []rune(searchQuery)
					if len(runes) > 0 {
						searchQuery = string(runes[:len(runes)-1])
						selectedIndex = 0
					}
					continue
				}
				if b >= 32 && b < 127 {
					searchQuery += string(b)
					selectedIndex = 0
				}
			}
			continue
		}

		// Validation (Entrée)
		if buf[0] == '\r' || buf[0] == '\n' {
			if len(visible) == 0 {
				continue
			}
			fmt.Printf("\r\033[%dA\033[J", totalLinesRendered)
			return visible[selectedIndex], false, nil
		}

		// Annulation ('q', 'Q', Escape seul, Ctrl+C)
		if buf[0] == 'q' || buf[0] == 'Q' || buf[0] == 3 || (n == 1 && buf[0] == 27) {
			if n == 1 && buf[0] == 27 && searchQuery != "" {
				searchQuery = ""
				selectedIndex = 0
				continue
			}
			fmt.Printf("\r\033[%dA\033[J", totalLinesRendered)
			return models.CommitItem{}, true, nil
		}

		// Activation du filtre instantané (supporte aussi une rafale "/terme\r")
		if buf[0] == '/' {
			searchMode = true
			for i := 1; i < n; i++ {
				b := buf[i]
				if b == '\r' || b == '\n' {
					searchMode = false
					break
				}
				if b >= 32 && b < 127 {
					searchQuery += string(b)
					selectedIndex = 0
				}
			}
			continue
		}

		// Navigation clavier
		if n == 1 {
			switch buf[0] {
			case 'k', 'K':
				selectedIndex--
			case 'j', 'J':
				selectedIndex++
			case 'g':
				selectedIndex = 0
			case 'G':
				selectedIndex = len(visible) - 1
			}
		} else if n >= 3 && buf[0] == 27 && buf[1] == '[' {
			switch buf[2] {
			case 'A': // Flèche Haut
				selectedIndex--
			case 'B': // Flèche Bas
				selectedIndex++
			case '5': // Page Up
				selectedIndex -= viewportSize
			case '6': // Page Down
				selectedIndex += viewportSize
			case 'H': // Home
				selectedIndex = 0
			case 'F': // End
				selectedIndex = len(visible) - 1
			}
		}

		if selectedIndex < 0 {
			selectedIndex = 0
		}
		if len(visible) > 0 && selectedIndex >= len(visible) {
			selectedIndex = len(visible) - 1
		}
	}
}

func renderCommitSelectorLines(
	title string,
	visible []models.CommitItem,
	totalCount int,
	selectedIndex int,
	viewportSize int,
	searchMode bool,
	searchQuery string,
) []string {
	width := LayoutWidth()
	inner := width - 4

	scrollOffset := 0
	if selectedIndex >= viewportSize {
		scrollOffset = selectedIndex - viewportSize + 1
	}
	if scrollOffset+viewportSize > len(visible) {
		scrollOffset = len(visible) - viewportSize
	}
	if scrollOffset < 0 {
		scrollOffset = 0
	}

	var lines []string
	topBarLen := width - VisualLen(title) - 5
	if topBarLen < 0 {
		topBarLen = 0
	}
	lines = append(lines, Cyan+"╭─ "+Bold+White+title+Reset+Cyan+" "+strings.Repeat("─", topBarLen)+"╮"+Reset)

	if searchMode || searchQuery != "" {
		cursorGlyph := ""
		if searchMode {
			cursorGlyph = Cyan + "▌" + Reset
		}
		searchLine := fmt.Sprintf("🔍 Filtre : %s%s%s%s  %s(%d/%d résultat(s))%s",
			Bold+White, searchQuery, Reset, cursorGlyph,
			Muted, len(visible), totalCount, Reset)
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(searchLine, inner), Cyan, Reset))
	} else {
		instruction := "Naviguer : [↑/↓] [PgUp/PgDn]  •  Filtrer : [/]  •  Valider : [Entrée]  •  Annuler : [q/Échap]"
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Muted, PadRight(TruncateVisual(instruction, inner), inner), Reset+Cyan, Reset))
	}
	lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)

	if len(visible) == 0 {
		emptyMsg := Yellow + "Aucun commit ne correspond au filtre « " + searchQuery + " »." + Reset
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadCenter(emptyMsg, inner), Cyan, Reset))
		lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)
		statusText := fmt.Sprintf("Commit 0/%d  |  Appuyez sur [Échap] pour réinitialiser le filtre", totalCount)
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Muted, PadRight(statusText, inner), Reset+Cyan, Reset))
		lines = append(lines, Cyan+"╰"+strings.Repeat("─", width-2)+"╯"+Reset)
		return lines
	}

	// Indicateur de défilement vers le haut
	if scrollOffset > 0 {
		upText := fmt.Sprintf("▲  %d commit(s) plus récents au-dessus", scrollOffset)
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Yellow, PadCenter(upText, inner), Cyan, Reset))
	} else {
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Muted, PadCenter("─ Début de l'historique (HEAD) ─", inner), Cyan, Reset))
	}

	// Calcul de la position du curseur de barre de défilement (scrollbar) à droite
	thumbPos := 0
	if len(visible) > 1 && viewportSize > 1 {
		thumbPos = (selectedIndex * (viewportSize - 1)) / (len(visible) - 1)
	}

	contentWidth := inner - 2 // Réserve 2 colonnes pour la barre de défilement
	for i := 0; i < viewportSize; i++ {
		cIdx := scrollOffset + i
		if cIdx >= len(visible) {
			break
		}
		commit := visible[cIdx]
		isSelected := cIdx == selectedIndex

		scrollChar := Border + "│" + Reset
		if i == thumbPos {
			scrollChar = Cyan + "┃" + Reset
		}

		tagBadge := ""
		if commit.Tag != "" {
			tagBadge = Magenta + "(" + commit.Tag + ") " + Reset
		}

		dateStr := Muted + commit.Date + Reset
		prefix := "   "
		shaColor := Cyan
		msgColor := Reset
		if isSelected {
			prefix = Cyan + "▎" + Reset + BgSelect + Bold + Yellow + "❯ " + Reset + BgSelect
			shaColor = Bold + Yellow
			msgColor = Bold + White
		}

		shaStr := fmt.Sprintf("%s[%s]%s", shaColor, commit.Sha, Reset)
		if isSelected {
			shaStr = fmt.Sprintf("%s[%s]%s%s", shaColor, commit.Sha, Reset, BgSelect)
			if commit.Tag != "" {
				tagBadge = Magenta + "(" + commit.Tag + ") " + Reset + BgSelect
			}
			dateStr = Gray + commit.Date + Reset + BgSelect
		}

		reserved := VisualLen(prefix) + VisualLen(shaStr) + 1 + VisualLen(tagBadge) + 1 + VisualLen(dateStr)
		maxMsgLen := contentWidth - reserved
		if maxMsgLen < 12 {
			maxMsgLen = 12
		}
		msg := TruncateVisual(commit.Message, maxMsgLen)
		rawItem := fmt.Sprintf("%s%s %s%s%s %s", prefix, shaStr, tagBadge, msgColor, msg, dateStr)

		if isSelected {
			padded := PadRight(rawItem, contentWidth)
			lines = append(lines, fmt.Sprintf("%s│%s %s%s%s %s %s│%s", Cyan, Reset, BgSelect, padded, Reset, scrollChar, Cyan, Reset))
		} else {
			lines = append(lines, fmt.Sprintf("%s│%s %s %s %s│%s", Cyan, Reset, PadRight(rawItem, contentWidth), scrollChar, Cyan, Reset))
		}
	}

	remainingBelow := len(visible) - (scrollOffset + viewportSize)
	if remainingBelow > 0 {
		downText := fmt.Sprintf("▼  %d commit(s) plus anciens en-dessous", remainingBelow)
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Yellow, PadCenter(downText, inner), Cyan, Reset))
	} else {
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Muted, PadCenter("─ Fin de l'historique ─", inner), Cyan, Reset))
	}

	lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)
	selectedCommit := visible[selectedIndex]
	statusText := fmt.Sprintf("Commit %d/%d  │  SHA: %s  │  Auteur: %s",
		selectedIndex+1, len(visible), selectedCommit.Sha, selectedCommit.Author)
	lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Gray, PadRight(TruncateVisual(statusText, inner), inner), Reset+Cyan, Reset))
	lines = append(lines, Cyan+"╰"+strings.Repeat("─", width-2)+"╯"+Reset)
	return lines
}
