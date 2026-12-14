package theme

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme regroupe la palette TrueColor complète et les jetons sémantiques d'un thème TUI.
type Theme struct {
	ID          string
	Name        string
	Description string

	// Surfaces & bordures hairline
	Canvas       lipgloss.Color
	Surface      lipgloss.Color
	Elevated     lipgloss.Color
	Border       lipgloss.Color
	BorderActive lipgloss.Color

	// Typographie
	TextPrimary   lipgloss.Color
	TextSecondary lipgloss.Color
	TextMuted     lipgloss.Color

	// Accents & états
	AccentPrimary   lipgloss.Color
	AccentSecondary lipgloss.Color
	Gold            lipgloss.Color
	Success         lipgloss.Color
	Warning         lipgloss.Color
	Danger          lipgloss.Color
	Info            lipgloss.Color

	// Coloration sémantique des diffs
	DiffAddFg lipgloss.Color
	DiffAddBg lipgloss.Color
	DiffDelFg lipgloss.Color
	DiffDelBg lipgloss.Color
}

var registry = []Theme{
	{
		ID:              "antigravity",
		Name:            "Antigravity Cobalt",
		Description:     "Noir spatial, bleu électrique & violet nébuleuse",
		Canvas:          lipgloss.Color("#090A0F"),
		Surface:         lipgloss.Color("#11131C"),
		Elevated:        lipgloss.Color("#1E2638"),
		Border:          lipgloss.Color("#3E465B"),
		BorderActive:    lipgloss.Color("#60A5FA"),
		TextPrimary:     lipgloss.Color("#F8FAFC"),
		TextSecondary:   lipgloss.Color("#CBD5E1"),
		TextMuted:       lipgloss.Color("#7A869F"),
		AccentPrimary:   lipgloss.Color("#60A5FA"),
		AccentSecondary: lipgloss.Color("#A78BFA"),
		Gold:            lipgloss.Color("#FBBF24"),
		Success:         lipgloss.Color("#34D399"),
		Warning:         lipgloss.Color("#F59E0B"),
		Danger:          lipgloss.Color("#FB7185"),
		Info:            lipgloss.Color("#38BDF8"),
		DiffAddFg:       lipgloss.Color("#6EE7B7"),
		DiffAddBg:       lipgloss.Color("#0D2620"),
		DiffDelFg:       lipgloss.Color("#FDA4AF"),
		DiffDelBg:       lipgloss.Color("#2A121B"),
	},
}

// Registry retourne la palette active (Antigravity).
func Registry() []Theme {
	out := make([]Theme, len(registry))
	copy(out, registry)
	return out
}

// Default retourne le thème unique Antigravity Cobalt.
func Default() Theme {
	return registry[0]
}

// ByID retourne la palette Antigravity.
func ByID(id string) Theme {
	_ = id
	return Default()
}

// Next retourne la palette Antigravity.
func Next(id string) Theme {
	_ = id
	return Default()
}

// Styles contient l'ensemble des styles Lipgloss dérivés d'un thème actif.
type Styles struct {
	Theme Theme

	TopBar    lipgloss.Style
	FooterBar lipgloss.Style

	Pane        lipgloss.Style
	PaneFocused lipgloss.Style
	Card        lipgloss.Style
	CardActive  lipgloss.Style
	Modal       lipgloss.Style
	ModalDanger lipgloss.Style

	Title     lipgloss.Style
	Heading   lipgloss.Style
	Primary   lipgloss.Style
	Secondary lipgloss.Style
	Muted     lipgloss.Style
	Accent    lipgloss.Style
	AccentAlt lipgloss.Style
	Success   lipgloss.Style
	Warning   lipgloss.Style
	Danger    lipgloss.Style
	Info      lipgloss.Style
	Gold      lipgloss.Style

	KeyCap       lipgloss.Style
	Button       lipgloss.Style
	ButtonActive lipgloss.Style
	ButtonOK     lipgloss.Style
	ButtonDanger lipgloss.Style

	ToastOK    lipgloss.Style
	ToastError lipgloss.Style
	ToastInfo  lipgloss.Style
}

// NewStyles construit une feuille de styles cohérente à partir du thème fourni.
func NewStyles(t Theme) Styles {
	return Styles{
		Theme: t,
		TopBar: lipgloss.NewStyle().
			Foreground(t.TextPrimary).
			Padding(0, 2).
			BorderBottom(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(t.Border),
		FooterBar: lipgloss.NewStyle().
			Foreground(t.TextSecondary).
			Padding(0, 2).
			BorderTop(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(t.Border),
		Pane: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Border).
			Padding(1, 2),
		PaneFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.BorderActive).
			Padding(1, 2),
		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Border).
			Padding(0, 2),
		CardActive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.BorderActive).
			Padding(0, 2),
		Modal: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.AccentPrimary).
			Padding(1, 2),
		ModalDanger: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Danger).
			Padding(1, 2),
		Title: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.AccentPrimary),
		Heading: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextPrimary),
		Primary: lipgloss.NewStyle().
			Foreground(t.TextPrimary),
		Secondary: lipgloss.NewStyle().
			Foreground(t.TextSecondary),
		Muted: lipgloss.NewStyle().
			Foreground(t.TextMuted),
		Accent: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.AccentPrimary),
		AccentAlt: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.AccentSecondary),
		Success: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		Warning: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Warning),
		Danger: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Danger),
		Info: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
		Gold: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Gold),
		KeyCap: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.AccentPrimary).
			Background(t.Elevated).
			Padding(0, 1),
		Button: lipgloss.NewStyle().
			Foreground(t.TextSecondary).
			Background(t.Elevated).
			Padding(0, 2),
		ButtonActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Canvas).
			Background(t.AccentPrimary).
			Padding(0, 2),
		ButtonOK: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Canvas).
			Background(t.Success).
			Padding(0, 2),
		ButtonDanger: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Canvas).
			Background(t.Danger).
			Padding(0, 2),
		ToastOK: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success).
			Background(t.Elevated).
			Padding(0, 1),
		ToastError: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Danger).
			Background(t.Elevated).
			Padding(0, 1),
		ToastInfo: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.AccentSecondary).
			Background(t.Elevated).
			Padding(0, 1),
	}
}

// Pill rend un badge compact typé avec couleur sémantique.
func (s Styles) Pill(text string, fg lipgloss.Color) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(fg).
		Background(s.Theme.Elevated).
		Padding(0, 1).
		Render(text)
}

// KeyHint formate un raccourci touche + libellé pour la barre inférieure.
func (s Styles) KeyHint(key, action string) string {
	return s.KeyCap.Render(key) + " " + s.Secondary.Render(action)
}

// KVRow aligne une paire clé/valeur dans une section.
func (s Styles) KVRow(label, value string, labelWidth int) string {
	lbl := lipgloss.NewStyle().Foreground(s.Theme.TextMuted).Width(labelWidth).Render(label)
	return lbl + "  " + value
}

// StatusDot affiche un indicateur géométrique ● / ○.
func (s Styles) StatusDot(label string, active bool) string {
	if active {
		return s.Success.Render("● " + label)
	}
	return s.Muted.Render("○ " + label)
}

// ToggleSwitch rend un interrupteur booléen à largeur fixe sur 1 ligne pour les formulaires.
func (s Styles) ToggleSwitch(active, focused bool) string {
	bg := s.Theme.Elevated
	fg := s.Theme.TextMuted
	label := "○ DÉSACTIVÉ"
	if active {
		fg = s.Theme.Success
		label = "● ACTIVÉ"
	}
	st := lipgloss.NewStyle().
		Bold(active || focused).
		Foreground(fg).
		Background(bg).
		Width(13).
		Padding(0, 1)
	if focused {
		st = st.Foreground(s.Theme.Canvas).Background(s.Theme.AccentPrimary)
		if active {
			st = st.Background(s.Theme.Success)
		}
	}
	return st.Render(label)
}

// CommitTypeColor retourne la couleur sémantique d'un type Conventional Commits.
func (s Styles) CommitTypeColor(t string) lipgloss.Color {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "feat":
		return s.Theme.Success
	case "fix":
		return s.Theme.Danger
	case "refactor":
		return s.Theme.AccentSecondary
	case "docs":
		return s.Theme.Info
	case "perf":
		return s.Theme.Gold
	case "test":
		return s.Theme.AccentPrimary
	default:
		return s.Theme.TextSecondary
	}
}

// Wordmark rend le titre GITELLIGENCE avec un dégradé TrueColor fluide du thème.
func (s Styles) Wordmark(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	c1 := parseHex(string(s.Theme.AccentPrimary))
	c2 := parseHex(string(s.Theme.AccentSecondary))
	var sb strings.Builder
	n := len(runes)
	for i, r := range runes {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		hex := fmt.Sprintf("#%02X%02X%02X",
			lerpU8(c1[0], c2[0], t),
			lerpU8(c1[1], c2[1], t),
			lerpU8(c1[2], c2[2], t),
		)
		sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(hex)).Render(string(r)))
	}
	return sb.String()
}

func parseHex(h string) [3]uint8 {
	h = strings.TrimPrefix(strings.TrimSpace(h), "#")
	if len(h) != 6 {
		return [3]uint8{249, 115, 22}
	}
	var r, g, b uint8
	_, _ = fmt.Sscanf(h, "%02x%02x%02x", &r, &g, &b)
	return [3]uint8{r, g, b}
}

func lerpU8(a, b uint8, t float64) uint8 {
	v := float64(a) + (float64(b)-float64(a))*t
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}
