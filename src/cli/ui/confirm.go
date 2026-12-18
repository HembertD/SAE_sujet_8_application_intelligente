package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// confirmInteractive permet aux tests de forcer le mode texte si nécessaire.
var confirmInteractive = IsInteractiveStdin

// Confirm affiche une demande de confirmation interactive [ ✓ Oui ] [ ✗ Non ]
// navigable au clavier (←/→, Tab, o/n, Entrée) dans un terminal, et bascule
// proprement en lecture texte [O/n] / [o/N] hors terminal (tests, redirections).
func Confirm(reader *bufio.Reader, question string, defaultYes bool) bool {
	if confirmInteractive() {
		if val, ok := confirmRaw(question, defaultYes); ok {
			return val
		}
	}
	return confirmText(reader, question, defaultYes)
}

func confirmText(reader *bufio.Reader, question string, defaultYes bool) bool {
	hint := "[o/N]"
	if defaultYes {
		hint = "[O/n]"
	}
	fmt.Printf("  %s👉 %s %s :%s ", Bold+Yellow, question, hint, Reset)
	input, err := reader.ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(input))
	if answer == "" && err != nil {
		return false
	}
	switch answer {
	case "":
		return defaultYes
	case "o", "oui", "y", "yes":
		return true
	default:
		return false
	}
}

func confirmRaw(question string, defaultYes bool) (bool, bool) {
	restore, err := EnterRawMode()
	if err != nil {
		return false, false
	}
	defer restore()

	fmt.Print(HideCursor)
	selected := defaultYes
	hint := "[o/N]"
	if defaultYes {
		hint = "[O/n]"
	}

	render := func(final bool) {
		var yesPill, noPill string
		if selected {
			yesPill = fmt.Sprintf("%s%s ✔ Oui %s", BgSelect, Bold+Green, Reset)
			noPill = fmt.Sprintf("%s ✗ Non %s", Muted, Reset)
		} else {
			yesPill = fmt.Sprintf("%s ✔ Oui %s", Muted, Reset)
			noPill = fmt.Sprintf("%s%s ✗ Non %s", BgSelect, Bold+Red, Reset)
		}
		if final {
			chosen := Red + "Non" + Reset
			if selected {
				chosen = Green + "Oui" + Reset
			}
			fmt.Printf("\r\033[K  %s👉 %s %s :%s %s\n", Bold+Yellow, question, hint, Reset, chosen)
			return
		}
		fmt.Printf("\r\033[K  %s👉 %s %s :%s  %s  %s", Bold+Yellow, question, hint, Reset, yesPill, noPill)
	}

	render(false)
	buf := make([]byte, 16)
	for {
		n, readErr := os.Stdin.Read(buf)
		if readErr != nil || n == 0 {
			render(true)
			return false, true
		}
		var done bool
		selected, done = ApplyConfirmKeys(buf[:n], selected)
		if done {
			render(true)
			return selected, true
		}
		render(false)
	}
}

// ApplyConfirmKeys interprète les octets clavier pour le composant Confirm.
// Exportée pour les tests unitaires déterministes.
func ApplyConfirmKeys(input []byte, current bool) (bool, bool) {
	for i := 0; i < len(input); i++ {
		b := input[i]
		if b == 27 {
			if i == len(input)-1 {
				return false, true
			}
			if input[i+1] == '[' && i+2 < len(input) {
				switch input[i+2] {
				case 'C', 'D': // Flèche droite / gauche : bascule
					current = !current
				}
				i += 2
			}
			continue
		}
		switch b {
		case '\r', '\n':
			return current, true
		case 3: // Ctrl+C
			return false, true
		case '\t', ' ':
			current = !current
		case 'o', 'O', 'y', 'Y':
			current = true
		case 'n', 'N':
			current = false
		case 'h', 'H', 'l', 'L':
			current = !current
		}
	}
	return current, false
}
