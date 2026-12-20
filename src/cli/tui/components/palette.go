package components

import (
	"fmt"
	"strings"

	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Command décrit une action exécutable depuis la palette de commandes (Ctrl+K).
type Command struct {
	ID          string
	Category    string
	Title       string
	Description string
	Shortcut    string
}

// PaletteModel gère la palette de commandes flottante inspirée d'OpenCode et Antigravity.
type PaletteModel struct {
	open     bool
	commands []Command
	matches  []core.ScoredItem[Command]
	cursor   int
	input    textinput.Model
}

// NewPalette initialise une palette de commandes prête à recevoir des commandes dynamiques.
func NewPalette(commands []Command) PaletteModel {
	ti := textinput.New()
	ti.Placeholder = "Rechercher une commande ou un espace..."
	ti.CharLimit = 80
	ti.Width = 48
	ti.Prompt = "› "

	p := PaletteModel{
		commands: commands,
		input:    ti,
	}
	p.recompute()
	return p
}

// SetCommands met à jour la liste des commandes disponibles et recalcule le filtre.
func (p *PaletteModel) SetCommands(commands []Command) {
	p.commands = commands
	p.recompute()
}

// Open ouvre la palette, réinitialise le filtre et donne le focus au champ de recherche.
func (p *PaletteModel) Open() {
	p.open = true
	p.cursor = 0
	p.input.SetValue("")
	p.input.Focus()
	p.recompute()
}

// Close referme la palette.
func (p *PaletteModel) Close() {
	p.open = false
	p.input.Blur()
}

// IsOpen indique si la palette est actuellement affichée.
func (p *PaletteModel) IsOpen() bool {
	return p.open
}

// Matches retourne les résultats courants triés par pertinence (utile pour les tests).
func (p *PaletteModel) Matches() []core.ScoredItem[Command] {
	return p.matches
}

func (p *PaletteModel) recompute() {
	q := p.input.Value()
	p.matches = core.FuzzyMatch(q, p.commands, func(c Command) string {
		return c.Category + " " + c.Title + " " + c.Description
	})
	if p.cursor >= len(p.matches) {
		p.cursor = maxInt(0, len(p.matches)-1)
	}
}

// Update traite la saisie clavier dans la palette et retourne l'ID de commande choisi le cas échéant.
func (p *PaletteModel) Update(msg tea.Msg) (selectedID string, closed bool, cmd tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return "", false, nil
	}
	switch key.String() {
	case "esc", "ctrl+k":
		p.Close()
		return "", true, nil
	case "up", "ctrl+p":
		if p.cursor > 0 {
			p.cursor--
		}
		return "", false, nil
	case "down", "ctrl+n":
		if p.cursor < len(p.matches)-1 {
			p.cursor++
		}
		return "", false, nil
	case "enter":
		if len(p.matches) == 0 {
			return "", false, nil
		}
		chosen := p.matches[p.cursor].Item.ID
		p.Close()
		return chosen, true, nil
	}

	var tiCmd tea.Cmd
	p.input, tiCmd = p.input.Update(msg)
	p.cursor = 0
	p.recompute()
	return "", false, tiCmd
}

// View rend la modale de palette de commandes centrée selon le thème actif.
func (p *PaletteModel) View(maxWidth int, st theme.Styles) string {
	boxW := minInt(74, maxInt(48, maxWidth-8))
	innerW := boxW - 6

	header := lipgloss.JoinHorizontal(
		lipgloss.Center,
		st.Accent.Render("⌘  Palette de Commandes"),
		strings.Repeat(" ", maxInt(2, innerW-36)),
		st.Muted.Render("Esc pour fermer"),
	)

	inputBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(st.Theme.BorderActive).
		Padding(0, 1).
		Width(innerW).
		Render(p.input.View())

	var rows []string
	maxVisible := 9
	start := 0
	if p.cursor >= maxVisible {
		start = p.cursor - maxVisible + 1
	}
	end := minInt(len(p.matches), start+maxVisible)

	if len(p.matches) == 0 {
		rows = append(rows, st.Muted.Render("  Aucune commande ne correspond à « "+p.input.Value()+" »."))
	} else {
		q := p.input.Value()
		for i := start; i < end; i++ {
			m := p.matches[i]
			c := m.Item
			isSel := i == p.cursor

			cat := lipgloss.NewStyle().
				Foreground(st.Theme.AccentSecondary).
				Width(14).
				Render(c.Category)

			// Surlignage flou sur le titre seul pour la lisibilité
			titleScored := core.FuzzyMatch(q, []string{c.Title}, func(s string) string { return s })
			var titleIdx []int
			if len(titleScored) > 0 {
				titleIdx = titleScored[0].MatchedIndexes
			}
			title := highlightMatchedRunes(c.Title, titleIdx, isSel, st)

			shortcut := ""
			if c.Shortcut != "" {
				shortcut = st.KeyCap.Render(c.Shortcut)
			}

			left := cat + " " + title
			gap := maxInt(1, innerW-4-lipgloss.Width(left)-lipgloss.Width(shortcut))
			line := left + strings.Repeat(" ", gap) + shortcut

			rowStyle := lipgloss.NewStyle().Width(innerW).Padding(0, 1)
			if isSel {
				rowStyle = rowStyle.
					Background(st.Theme.Elevated).
					BorderLeft(true).
					BorderStyle(lipgloss.Border{Left: "▎"}).
					BorderForeground(st.Theme.AccentPrimary)
			} else {
				rowStyle = rowStyle.PaddingLeft(2)
			}
			rows = append(rows, rowStyle.Render(line))
		}
	}

	footer := st.Muted.Render(fmt.Sprintf("%d commande(s)  •  ↑/↓ naviguer  •  Entrée exécuter", len(p.matches)))

	body := lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		inputBox,
		"",
		strings.Join(rows, "\n"),
		"",
		footer,
	)

	return st.Modal.Width(boxW).Render(body)
}

func highlightMatchedRunes(text string, indexes []int, selected bool, st theme.Styles) string {
	hit := make(map[int]bool, len(indexes))
	for _, idx := range indexes {
		hit[idx] = true
	}
	baseFg := st.Theme.TextSecondary
	if selected {
		baseFg = st.Theme.TextPrimary
	}
	normal := lipgloss.NewStyle().Foreground(baseFg).Bold(selected)
	hi := lipgloss.NewStyle().Foreground(st.Theme.AccentPrimary).Bold(true).Underline(true)

	var sb strings.Builder
	for i, r := range []rune(text) {
		if hit[i] {
			sb.WriteString(hi.Render(string(r)))
		} else {
			sb.WriteString(normal.Render(string(r)))
		}
	}
	return sb.String()
}
