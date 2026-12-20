package ui

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
)

// Constantes ANSI de base (conservées et enrichies avec des teintes TrueColor 24-bit).
const (
	Reset       = "\033[0m"
	Bold        = "\033[1m"
	Dim         = "\033[2m"
	Italic      = "\033[3m"
	Underline   = "\033[4m"
	ClearScreen = "\033[H\033[2J\033[3J"
	HideCursor  = "\033[?25l"
	ShowCursor  = "\033[?25h"

	// Palette sémantique TrueColor (lisible sur fonds sombres et clairs)
	Red     = "\033[1;38;2;251;113;133m" // Rose corail
	Green   = "\033[1;38;2;52;211;153m"  // Émeraude
	Yellow  = "\033[1;38;2;251;191;36m"  // Ambre doré
	Blue    = "\033[1;38;2;96;165;250m"  // Bleu ciel
	Magenta = "\033[1;38;2;192;132;252m" // Violet doux
	Cyan    = "\033[1;38;2;56;189;248m"  // Cyan électrique
	White   = "\033[1;38;2;248;250;252m" // Blanc neige
	Gray    = "\033[38;2;148;163;184m"   // Ardoise clair
	Muted   = "\033[38;2;100;116;139m"   // Ardoise discret
	Border  = "\033[38;2;71;85;105m"     // Bordure douce

	// Fonds subtils pour la mise en valeur (ligne sélectionnée, badges, code inline)
	BgSelect = "\033[48;2;30;41;59m" // Fond ardoise profond pour la sélection active
	BgBadge  = "\033[48;2;39;51;71m" // Fond léger pour pills et raccourcis
	BgCode   = "\033[48;2;24;33;47m" // Fond discret pour code inline
)

// Regex pour isoler et supprimer les séquences ANSI (CSI SGR, curseur, etc.)
var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

// StripANSI retire toutes les séquences d'échappement ANSI d'une chaîne.
func StripANSI(s string) string {
	return ansiRegex.ReplaceAllString(s, "")
}

// runeDisplayWidth retourne le nombre de colonnes terminal occupées par un rune.
func runeDisplayWidth(r rune) int {
	if r == 0 || r == '\n' || r == '\r' {
		return 0
	}
	if r == 0x200D || r == 0xFE0E || r == 0xFE0F {
		return 0
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if isWideRune(r) {
		return 2
	}
	return 1
}

// isWideRune détecte les emojis double-largeur et les caractères CJK / Pleine largeur.
func isWideRune(r rune) bool {
	switch {
	case r >= 0x1F300 && r <= 0x1FAFF:
		return true
	case r >= 0x1F000 && r <= 0x1F2FF:
		return true
	case r == 0x231A || r == 0x231B || (r >= 0x23E9 && r <= 0x23FA):
		return true
	case r == 0x25FD || r == 0x25FE || r == 0x2614 || r == 0x2615:
		return true
	case (r >= 0x2648 && r <= 0x2653) || r == 0x267F || r == 0x2693 || r == 0x26A1:
		return true
	case r == 0x26AA || r == 0x26AB || r == 0x26BD || r == 0x26BE || r == 0x26C4 || r == 0x26C5:
		return true
	case r == 0x26CE || r == 0x26D4 || r == 0x26EA || r == 0x26F2 || r == 0x26F3 || r == 0x26F5 || r == 0x26FA || r == 0x26FD:
		return true
	case r == 0x2705 || r == 0x270A || r == 0x270B || r == 0x2728 || r == 0x274C || r == 0x274E:
		return true
	case (r >= 0x2753 && r <= 0x2755) || r == 0x2757 || (r >= 0x2795 && r <= 0x2797):
		return true
	case r == 0x27B0 || r == 0x27BF || r == 0x2B1B || r == 0x2B1C || r == 0x2B50 || r == 0x2B55:
		return true
	case (r >= 0x1100 && r <= 0x115F) || (r >= 0x2E80 && r <= 0x9FFF) || (r >= 0xAC00 && r <= 0xD7A3):
		return true
	case (r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFF01 && r <= 0xFF60):
		return true
	default:
		return false
	}
}

// VisualLen renvoie la largeur visuelle réelle en colonnes de terminal, en ignorant
// les codes ANSI et en tenant compte des emojis double-largeur et sélecteurs U+FE0F.
func VisualLen(s string) int {
	plain := StripANSI(s)
	width := 0
	prevWidth := 0
	inZWJ := false

	for _, r := range plain {
		if r == 0x200D {
			inZWJ = true
			continue
		}
		if r == 0xFE0F {
			// Sélecteur de présentation emoji : élargit un symbole 1-colonne (ex: ⚔️, ⚙️, ⚠️, ✏️) en 2 colonnes.
			if prevWidth == 1 {
				width++
				prevWidth = 2
			}
			continue
		}
		w := runeDisplayWidth(r)
		if inZWJ {
			// Une séquence liée par ZWJ reste dans la même cellule glyphe.
			inZWJ = false
			continue
		}
		width += w
		if w > 0 {
			prevWidth = w
		}
	}
	return width
}

// TruncateVisual tronque une chaîne (sans ANSI) pour ne pas dépasser maxWidth colonnes visuelles.
func TruncateVisual(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if VisualLen(s) <= maxWidth {
		return s
	}
	if maxWidth <= 1 {
		return "…"
	}

	var sb strings.Builder
	cur := 0
	target := maxWidth - 1 // Réserve 1 colonne pour "…"
	runes := []rune(StripANSI(s))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		w := runeDisplayWidth(r)
		// Regarde si le rune suivant est U+FE0F pour anticiper le passage à 2 colonnes
		if w == 1 && i+1 < len(runes) && runes[i+1] == 0xFE0F {
			w = 2
		}
		if cur+w > target {
			break
		}
		sb.WriteRune(r)
		cur += w
		if i+1 < len(runes) && runes[i+1] == 0xFE0F {
			sb.WriteRune(runes[i+1])
			i++
		}
	}
	sb.WriteString("…")
	return sb.String()
}

// PadRight complète la chaîne avec des espaces à droite pour atteindre 'width' colonnes.
func PadRight(s string, width int) string {
	vis := VisualLen(s)
	if vis >= width {
		return s
	}
	return s + strings.Repeat(" ", width-vis)
}

// PadLeft complète la chaîne avec des espaces à gauche pour atteindre 'width' colonnes.
func PadLeft(s string, width int) string {
	vis := VisualLen(s)
	if vis >= width {
		return s
	}
	return strings.Repeat(" ", width-vis) + s
}

// PadCenter centre la chaîne dans une largeur donnée en colonnes.
func PadCenter(s string, width int) string {
	vis := VisualLen(s)
	if vis >= width {
		return s
	}
	diff := width - vis
	left := diff / 2
	right := diff - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

// ClearTerminal efface proprement l'écran et le tampon d'historique en ANSI pur (sans sous-processus).
func ClearTerminal() {
	fmt.Print(ClearScreen)
}

// Rgb colore un texte avec une couleur TrueColor 24-bit.
func Rgb(r, g, b int, text string) string {
	return fmt.Sprintf("\033[38;2;%d;%d;%dm%s%s", r, g, b, text, Reset)
}

// NeonGradient applique un dégradé animé néon (Cyan -> Magenta -> Violet).
func NeonGradient(text string, offset float64) string {
	var sb strings.Builder
	for i, r := range text {
		t := float64(i)*0.15 + offset
		red := int(127 + 127*math.Sin(t))
		green := int(127 + 127*math.Sin(t+2.0))
		blue := int(200 + 55*math.Cos(t))
		sb.WriteString(fmt.Sprintf("\033[38;2;%d;%d;%dm%c", red, green, blue, r))
	}
	sb.WriteString(Reset)
	return sb.String()
}

// ShimmerGradient applique un dégradé animé fluide de gauche à droite entre deux couleurs RGB TrueColor.
func ShimmerGradient(text string, c1, c2 [3]int, offset float64) string {
	var sb strings.Builder
	idx := 0
	for _, r := range text {
		t := 0.5 + 0.5*math.Sin(float64(idx)*0.22-offset)
		red := int(float64(c1[0]) + t*float64(c2[0]-c1[0]))
		green := int(float64(c1[1]) + t*float64(c2[1]-c1[1]))
		blue := int(float64(c1[2]) + t*float64(c2[2]-c1[2]))
		sb.WriteString(fmt.Sprintf("\033[38;2;%d;%d;%dm%c", red, green, blue, r))
		idx++
	}
	sb.WriteString(Reset)
	return sb.String()
}

// BrandGradient colore un texte avec le dégradé identitaire Gitelligence (Cyan électrique -> Violet doux).
func BrandGradient(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	c1 := [3]int{56, 189, 248}  // #38BDF8
	c2 := [3]int{192, 132, 252} // #C084FC
	var sb strings.Builder
	sb.WriteString(Bold)
	denom := float64(len(runes) - 1)
	if denom < 1 {
		denom = 1
	}
	for i, r := range runes {
		t := float64(i) / denom
		red := int(float64(c1[0]) + t*float64(c2[0]-c1[0]))
		green := int(float64(c1[1]) + t*float64(c2[1]-c1[1]))
		blue := int(float64(c1[2]) + t*float64(c2[2]-c1[2]))
		sb.WriteString(fmt.Sprintf("\033[38;2;%d;%d;%dm%c", red, green, blue, r))
	}
	sb.WriteString(Reset)
	return sb.String()
}
