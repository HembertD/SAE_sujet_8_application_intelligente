package ui

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// MenuItem est une entrée d'un menu de sélection : Key est la touche qui la
// choisit (« 1 », « V »...), Label son libellé et Detail une ligne d'aide
// affichée en bas du cadre quand l'entrée est sélectionnée.
type MenuItem struct {
	Key      string
	Label    string
	Detail   string
	Color    string
	Group    string
	Disabled bool
	Reason   string
}

// menuInteractive indique si le menu peut passer le terminal en mode touche
// par touche. C'est une variable pour que les tests forcent le mode texte.
var menuInteractive = isInteractiveStdin

// SelectMenuItem affiche un menu dans le style du sélecteur de commits
// (SelectCommit) et renvoie la touche (Key) de l'entrée choisie.
//
// Dans un terminal : flèches Haut/Bas (ou j/k) pour se déplacer, Entrée pour
// valider. Taper la touche d'une entrée place le curseur dessus, Entrée
// confirme : « 1 » puis Entrée fonctionne donc comme avant. Échap ou q
// choisit l'entrée cancelKey (retour), si elle existe.
//
// Hors terminal (tests, redirection, Windows sans stty), le menu est affiché
// en liste et la touche est lue sur reader : le comportement reste scriptable.
func SelectMenuItem(reader *bufio.Reader, title string, items []MenuItem, defaultIndex int, cancelKey string, customPrompt ...string) (string, error) {
	if len(items) == 0 {
		return "", fmt.Errorf("menu vide")
	}
	if defaultIndex < 0 || defaultIndex >= len(items) {
		defaultIndex = 0
	}
	prompt := ""
	if len(customPrompt) > 0 {
		prompt = customPrompt[0]
	} else {
		keys := make([]string, 0, len(items))
		for _, item := range items {
			keys = append(keys, item.Key)
		}
		prompt = fmt.Sprintf("  %s👉 Votre choix (%s) :%s ", Bold+Yellow, compactKeys(keys), Reset)
	}
	if menuInteractive() {
		if key, ok, err := selectMenuItemRaw(title, items, defaultIndex, cancelKey, prompt); ok {
			return key, err
		}
	}
	return selectMenuItemText(reader, title, items, prompt, cancelKey, len(customPrompt) > 0)
}

func isInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
}

// selectMenuItemText est le repli sans terminal : liste numérotée et saisie d'une touche.
func selectMenuItemText(reader *bufio.Reader, title string, items []MenuItem, prompt string, cancelKey string, returnUnknown bool) (string, error) {
	fmt.Println(Bold + "  " + title + " :" + Reset)
	lastGroup := ""
	for _, it := range items {
		if it.Group != "" && it.Group != lastGroup {
			fmt.Println(Dim + "  " + it.Group + Reset)
			lastGroup = it.Group
		}
		color := it.Color
		if color == "" {
			color = Cyan
		}
		label := it.Label
		if it.Disabled {
			label += " (indisponible)"
		}
		fmt.Printf("    %s[%s]%s %s\n", color+Bold, it.Key, Reset, label)
	}
	fmt.Println()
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
		if cancelKey != "" && strings.EqualFold(choice, cancelKey) {
			return cancelKey, nil
		}
		matched := false
		for _, it := range items {
			if strings.ToUpper(it.Key) == choice {
				matched = true
				if it.Disabled {
					if returnUnknown {
						return "", nil
					}
					PrintWarning(disabledMenuReason(it))
					break
				}
				return it.Key, nil
			}
		}
		if matched {
			if err != nil {
				return "", err
			}
			continue
		}
		if returnUnknown {
			return "", nil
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

// selectMenuItemRaw gère la navigation au clavier. ok=false si le terminal
// n'a pas pu passer en mode touche par touche (repli texte).
func selectMenuItemRaw(title string, items []MenuItem, selected int, cancelKey string, prompt string) (string, bool, error) {
	rawCmd := exec.Command("stty", "-echo", "-icanon", "min", "1")
	rawCmd.Stdin = os.Stdin
	if err := rawCmd.Run(); err != nil {
		return "", false, nil
	}
	defer func() {
		restoreCmd := exec.Command("stty", "echo", "icanon")
		restoreCmd.Stdin = os.Stdin
		_ = restoreCmd.Run()
		fmt.Print(ShowCursor)
	}()
	fmt.Print(HideCursor)

	rendered := 0
	for {
		lines := RenderMenuLines(title, items, selected)
		lines = append(lines, prompt)
		if rendered > 0 {
			fmt.Printf("\r\033[%dA", rendered)
		}
		for _, l := range lines {
			fmt.Println("\r" + l + "\033[K")
		}
		rendered = len(lines)

		buf := make([]byte, 16)
		n, err := os.Stdin.Read(buf)
		if err != nil || n == 0 {
			return "", true, err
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
// Une même lecture peut contenir plusieurs touches (« 1 » puis Entrée, flèches
// puis Entrée, collage) : touches et séquences d'échappement sont traitées dans
// l'ordre. Renvoie la nouvelle sélection et, si une entrée est validée
// (Entrée) ou annulée (Échap seul, q, Ctrl+C), sa touche.
func ApplyMenuKeys(input []byte, items []MenuItem, selected int, cancelKey string) (int, string, bool) {
	unknown := false
	clamp := func(i int) int {
		if i < 0 {
			return 0
		}
		if i >= len(items) {
			return len(items) - 1
		}
		return i
	}

	for i := 0; i < len(input); i++ {
		b := input[i]
		if b == 27 {
			// Échap seul (dernier octet lu) : annulation.
			if i == len(input)-1 {
				return selected, cancelKey, cancelKey != ""
			}
			// Séquence CSI « ESC [ x » : flèches, Début, Fin.
			if input[i+1] == '[' && i+2 < len(input) {
				unknown = false
				switch input[i+2] {
				case 'A':
					selected = clamp(selected - 1)
				case 'B':
					selected = clamp(selected + 1)
				case 'H':
					selected = 0
				case 'F':
					selected = len(items) - 1
				}
				i += 2
			}
			continue
		}
		switch {
		case b == '\r' || b == '\n':
			if unknown || items[selected].Disabled {
				return selected, "", false
			}
			return selected, items[selected].Key, true
		case b == 3: // Ctrl+C
			return selected, cancelKey, cancelKey != ""
		case (b == 'q' || b == 'Q') && indexOfKey(items, "Q") < 0:
			if cancelKey != "" {
				return selected, cancelKey, true
			}
		case (b == 'k' || b == 'K') && indexOfKey(items, "K") < 0:
			unknown = false
			selected = clamp(selected - 1)
		case (b == 'j' || b == 'J') && indexOfKey(items, "J") < 0:
			unknown = false
			selected = clamp(selected + 1)
		default:
			if idx := indexOfKey(items, strings.ToUpper(string(rune(b)))); idx >= 0 {
				unknown = false
				selected = idx
			} else if b >= 32 && b <= 126 {
				unknown = true
			}
		}
	}
	return selected, "", false
}

func indexOfKey(items []MenuItem, key string) int {
	for i, it := range items {
		if strings.ToUpper(it.Key) == key {
			return i
		}
	}
	return -1
}

func disabledMenuReason(item MenuItem) string {
	if item.Reason != "" {
		return item.Reason
	}
	return "Cette action est indisponible dans le contexte actuel."
}

// RenderMenuLines dessine le cadre du menu, dans le style de SelectCommit.
func RenderMenuLines(title string, items []MenuItem, selected int) []string {
	width := 72
	topBarLen := width - VisualLen(title) - 5
	if topBarLen < 0 {
		topBarLen = 0
	}
	lines := []string{Cyan + "╭─ " + Bold + title + Reset + Cyan + " " + strings.Repeat("─", topBarLen) + "╮" + Reset}
	instruction := "Naviguer : [↑/↓] ou touche  •  Valider : [Entrée]"
	lines = append(lines, fmt.Sprintf("%s│%s  %s%s│%s", Cyan, Dim, PadRight(instruction, width-4), Reset+Cyan, Reset))
	lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)

	lastGroup := ""
	for i, it := range items {
		if it.Group != "" && it.Group != lastGroup {
			if lastGroup != "" {
				lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight("", width-4), Cyan, Reset))
			}
			lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(Bold+"  "+it.Group+Reset, width-4), Cyan, Reset))
			lastGroup = it.Group
		}
		color := it.Color
		if color == "" {
			color = Cyan
		}
		cursor := "  "
		label := it.Label
		if i == selected {
			cursor = Bold + Yellow + "❯ " + Reset
			label = Bold + White + it.Label + Reset
		}
		if it.Disabled {
			label = Dim + it.Label + " (indisponible)" + Reset
		}
		raw := fmt.Sprintf("%s%s[%s]%s %s", cursor, color+Bold, it.Key, Reset, label)
		lines = append(lines, fmt.Sprintf("%s│%s %s %s│%s", Cyan, Reset, PadRight(raw, width-4), Cyan, Reset))
	}

	lines = append(lines, Cyan+"├"+strings.Repeat("─", width-2)+"┤"+Reset)
	detail := items[selected].Detail
	if items[selected].Disabled {
		detail = disabledMenuReason(items[selected])
	}
	if detail == "" {
		detail = items[selected].Label
	}
	lines = append(lines, fmt.Sprintf("%s│%s  %s%s│%s", Cyan, Dim, PadRight(truncateRunes(detail, width-4), width-4), Reset+Cyan, Reset))
	lines = append(lines, Cyan+"╰"+strings.Repeat("─", width-2)+"╯"+Reset)
	return lines
}
