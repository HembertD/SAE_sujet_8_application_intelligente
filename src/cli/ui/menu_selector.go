package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// MenuItem est une entrée d'un menu interactif : Key est la touche raccourci (« 1 », « V »...),
// Label son libellé, Detail une ligne d'aide affichée dans l'inspecteur en bas du cadre,
// Badge une pastille optionnelle alignée à droite, et IsSeparator indique un titre de section non sélectionnable.
type MenuItem struct {
	Key         string
	Label       string
	Detail      string
	Color       string
	Badge       string
	IsSeparator bool
}

// menuInteractive indique si le menu peut passer le terminal en mode touche
// par touche. C'est une variable pour que les tests forcent le mode texte.
var menuInteractive = IsInteractiveStdin

// SelectMenuItem affiche un menu interactif pleine largeur avec surlignage actif,
// navigation clavier (↑/↓, j/k, Début/Fin, raccourcis directs, Entrée, Échap/q)
// et repli texte scriptable hors terminal (tests, redirections).
func SelectMenuItem(reader *bufio.Reader, title string, items []MenuItem, defaultIndex int, cancelKey string) (string, error) {
	if len(items) == 0 || !hasSelectableItem(items) {
		return "", fmt.Errorf("menu vide")
	}
	selected := clampSelectable(items, defaultIndex, 1)
	if menuInteractive() {
		if key, ok, err := selectMenuItemRaw(title, items, selected, cancelKey); ok {
			return key, err
		}
	}
	return selectMenuItemText(reader, title, items)
}

func hasSelectableItem(items []MenuItem) bool {
	for _, it := range items {
		if !it.IsSeparator {
			return true
		}
	}
	return false
}

func firstSelectable(items []MenuItem) int {
	for i, it := range items {
		if !it.IsSeparator {
			return i
		}
	}
	return 0
}

func lastSelectable(items []MenuItem) int {
	for i := len(items) - 1; i >= 0; i-- {
		if !items[i].IsSeparator {
			return i
		}
	}
	return 0
}

func clampSelectable(items []MenuItem, idx, dir int) int {
	if len(items) == 0 {
		return 0
	}
	if idx < 0 {
		return firstSelectable(items)
	}
	if idx >= len(items) {
		return lastSelectable(items)
	}
	if !items[idx].IsSeparator {
		return idx
	}
	if dir >= 0 {
		for i := idx + 1; i < len(items); i++ {
			if !items[i].IsSeparator {
				return i
			}
		}
		for i := idx - 1; i >= 0; i-- {
			if !items[i].IsSeparator {
				return i
			}
		}
	} else {
		for i := idx - 1; i >= 0; i-- {
			if !items[i].IsSeparator {
				return i
			}
		}
		for i := idx + 1; i < len(items); i++ {
			if !items[i].IsSeparator {
				return i
			}
		}
	}
	return 0
}

// selectMenuItemText est le repli sans terminal : liste claire et saisie d'une touche.
func selectMenuItemText(reader *bufio.Reader, title string, items []MenuItem) (string, error) {
	fmt.Println(Bold + "  " + title + " :" + Reset)
	keys := make([]string, 0, len(items))
	for _, it := range items {
		if it.IsSeparator {
			if it.Label != "" {
				fmt.Printf("\n  %s%s%s\n", Muted+Bold, it.Label, Reset)
			}
			continue
		}
		color := it.Color
		if color == "" {
			color = Cyan
		}
		badge := ""
		if it.Badge != "" {
			badge = "  " + it.Badge
		}
		fmt.Printf("    %s[%s]%s %s%s\n", color+Bold, it.Key, Reset, it.Label, badge)
		keys = append(keys, it.Key)
	}
	fmt.Println()
	prompt := fmt.Sprintf("  %s👉 Votre choix (%s) :%s ", Bold+Yellow, compactKeys(keys), Reset)
	for {
		fmt.Print(prompt)
		line, err := reader.ReadString('\n')
		choice := strings.ToUpper(strings.TrimSpace(line))
		if choice == "" {
			if err != nil {
				return "", err
			}
			continue
		}
		for _, it := range items {
			if !it.IsSeparator && strings.ToUpper(it.Key) == choice {
				return it.Key, nil
			}
		}
		PrintWarning("Choix non reconnu.")
		if err != nil {
			return "", err
		}
	}
}

// compactKeys résume les touches numériques consécutives (1/2/3/V/R -> 1-3/V/R).
func compactKeys(keys []string) string {
	var out []string
	numbers := 0
	for _, k := range keys {
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			numbers++
			continue
		}
		out = append(out, k)
	}
	switch {
	case numbers == 1:
		out = append([]string{"1"}, out...)
	case numbers > 1:
		out = append([]string{fmt.Sprintf("1-%d", numbers)}, out...)
	}
	return strings.Join(out, "/")
}

// selectMenuItemRaw gère la navigation au clavier via le mode raw natif (sans fork stty).
func selectMenuItemRaw(title string, items []MenuItem, selected int, cancelKey string) (string, bool, error) {
	restore, err := EnterRawMode()
	if err != nil {
		return "", false, nil
	}
	defer restore()
	fmt.Print(HideCursor)

	rendered := 0
	for {
		lines := RenderMenuLines(title, items, selected)
		if rendered > 0 {
			fmt.Printf("\r\033[%dA", rendered)
		}
		for _, l := range lines {
			fmt.Println("\r" + l + "\033[K")
		}
		rendered = len(lines)

		buf := make([]byte, 16)
		n, readErr := os.Stdin.Read(buf)
		if readErr != nil || n == 0 {
			return "", true, readErr
		}

		var key string
		var done bool
		selected, key, done = ApplyMenuKeys(buf[:n], items, selected, cancelKey)
		if done {
			fmt.Printf("\r\033[%dA\033[J", rendered)
			return key, true, nil
		}
	}
}

// ApplyMenuKeys applique au menu les octets lus en une fois sur le terminal.
func ApplyMenuKeys(input []byte, items []MenuItem, selected int, cancelKey string) (int, string, bool) {
	selected = clampSelectable(items, selected, 1)

	for i := 0; i < len(input); i++ {
		b := input[i]
		if b == 27 {
			if i == len(input)-1 {
				return selected, cancelKey, cancelKey != ""
			}
			if input[i+1] == '[' && i+2 < len(input) {
				switch input[i+2] {
				case 'A':
					selected = clampSelectable(items, selected-1, -1)
				case 'B':
					selected = clampSelectable(items, selected+1, 1)
				case 'H':
					selected = firstSelectable(items)
				case 'F':
					selected = lastSelectable(items)
				}
				i += 2
			}
			continue
		}
		switch {
		case b == '\r' || b == '\n':
			return selected, items[selected].Key, true
		case b == 3: // Ctrl+C
			return selected, cancelKey, cancelKey != ""
		case (b == 'q' || b == 'Q') && indexOfKey(items, "Q") < 0:
			if cancelKey != "" {
				return selected, cancelKey, true
			}
		case (b == 'k' || b == 'K') && indexOfKey(items, "K") < 0:
			selected = clampSelectable(items, selected-1, -1)
		case (b == 'j' || b == 'J') && indexOfKey(items, "J") < 0:
			selected = clampSelectable(items, selected+1, 1)
		default:
			if idx := indexOfKey(items, strings.ToUpper(string(rune(b)))); idx >= 0 {
				selected = idx
			}
		}
	}
	return selected, "", false
}

func indexOfKey(items []MenuItem, key string) int {
	for i, it := range items {
		if !it.IsSeparator && strings.ToUpper(it.Key) == key {
			return i
		}
	}
	return -1
}

// RenderMenuLines dessine le cadre du menu interactif avec surlignage pleine largeur,
// séparateurs de section, pastilles alignées à droite et barre d'inspection contextuelle.
func RenderMenuLines(title string, items []MenuItem, selected int) []string {
	width := LayoutWidth()
	inner := width - 4
	selected = clampSelectable(items, selected, 1)

	topBarLen := width - VisualLen(title) - 5
	if topBarLen < 0 {
		topBarLen = 0
	}
	lines := []string{Cyan + "╭─ " + Bold + White + title + Reset + Cyan + " " + strings.Repeat("─", topBarLen) + "╮" + Reset}
	instruction := "Naviguer : [↑/↓] ou touche  •  Valider : [Entrée]  •  Retour : [Échap]"
	lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Muted, PadRight(TruncateVisual(instruction, inner), inner), Reset+Cyan, Reset))
	lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)

	for i, it := range items {
		if it.IsSeparator {
			sepLabel := ""
			if it.Label != "" {
				sepLabel = " " + Muted + Bold + it.Label + Reset + " "
			}
			rem := inner - VisualLen(sepLabel)
			if rem < 0 {
				rem = 0
			}
			sepLine := sepLabel + Border + strings.Repeat("─", rem) + Reset
			lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(sepLine, inner), Cyan, Reset))
			continue
		}

		color := it.Color
		if color == "" {
			color = Cyan
		}
		isSelected := i == selected

		var leftPart string
		if isSelected {
			leftPart = fmt.Sprintf("%s▎%s %s❯%s %s[%s]%s %s%s%s",
				Cyan, Reset+BgSelect,
				Bold+Yellow, Reset+BgSelect,
				color+Bold, it.Key, Reset+BgSelect,
				Bold+White, it.Label, Reset+BgSelect,
			)
		} else {
			leftPart = fmt.Sprintf("    %s[%s]%s %s", color+Bold, it.Key, Reset, it.Label)
		}

		rightBadge := it.Badge
		var rowContent string
		if rightBadge != "" {
			gap := inner - VisualLen(leftPart) - VisualLen(rightBadge)
			if gap < 2 {
				gap = 2
			}
			if isSelected {
				rowContent = leftPart + strings.Repeat(" ", gap) + rightBadge
			} else {
				rowContent = leftPart + strings.Repeat(" ", gap) + rightBadge
			}
		} else {
			rowContent = leftPart
		}

		if isSelected {
			padded := PadRight(rowContent, inner)
			lines = append(lines, fmt.Sprintf("%s│%s %s%s%s %s│%s", Cyan, Reset, BgSelect, padded, Reset, Cyan, Reset))
		} else {
			lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(rowContent, inner), Cyan, Reset))
		}
	}

	lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)
	detail := items[selected].Detail
	if detail == "" {
		detail = items[selected].Label
	}
	lines = append(lines, fmt.Sprintf("%s│%s  %s %s│%s", Cyan, Gray, PadRight(TruncateVisual(detail, inner-1), inner-1), Reset+Cyan, Reset))
	lines = append(lines, Cyan+"╰"+strings.Repeat("─", width-2)+"╯"+Reset)
	return lines
}
