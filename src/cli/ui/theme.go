package ui

import (
	"fmt"
	"strings"
)

// Pill formate un badge discret avec couleur d'accent et fond subtil.
func Pill(label, color string) string {
	if color == "" {
		color = Cyan
	}
	return fmt.Sprintf("%s%s %s %s", BgBadge, color, label, Reset)
}

// StatusPill renvoie une pastille d'état harmonisée (actif / arrêté / erreur / info).
func StatusPill(label string, active bool) string {
	if active {
		return fmt.Sprintf("%s● %s%s", Green, label, Reset)
	}
	return fmt.Sprintf("%s○ %s%s", Muted, label, Reset)
}

// KeyCap affiche une touche clavier mise en forme (ex: "↑/↓", "Entrée", "Échap").
func KeyCap(key string) string {
	return fmt.Sprintf("%s%s%s", Bold+Cyan, key, Reset)
}

// KeyHint associe une touche et son action dans une barre de raccourcis.
type KeyHint struct {
	Key    string
	Action string
}

// RenderFooterBar affiche une ligne de raccourcis clavier homogène en bas d'un panneau.
func RenderFooterBar(hints []KeyHint) string {
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, fmt.Sprintf("%s %s%s%s", KeyCap(h.Key), Gray, h.Action, Reset))
	}
	return strings.Join(parts, Muted+"  •  "+Reset)
}

// Breadcrumb formate un fil d'Ariane (ex: "Accueil › Configuration › Modèle IA").
func Breadcrumb(parts ...string) string {
	if len(parts) == 0 {
		return ""
	}
	styled := make([]string, 0, len(parts))
	for i, p := range parts {
		if i == len(parts)-1 {
			styled = append(styled, Bold+White+p+Reset)
		} else {
			styled = append(styled, Gray+p+Reset)
		}
	}
	return strings.Join(styled, Muted+" › "+Reset)
}

// PrintStepBar affiche une barre de progression d'étapes (ex: ① Analyse ── ② Génération ── ③ Validation).
func PrintStepBar(steps []string, activeIndex int) {
	if len(steps) == 0 {
		return
	}
	circled := []string{"①", "②", "③", "④", "⑤", "⑥"}
	parts := make([]string, 0, len(steps))
	for i, s := range steps {
		icon := fmt.Sprintf("(%d)", i+1)
		if i < len(circled) {
			icon = circled[i]
		}
		switch {
		case i < activeIndex:
			parts = append(parts, fmt.Sprintf("%s✔ %s%s", Green, s, Reset))
		case i == activeIndex:
			parts = append(parts, fmt.Sprintf("%s%s %s%s", Bold+Cyan, icon, s, Reset))
		default:
			parts = append(parts, fmt.Sprintf("%s%s %s%s", Muted, icon, s, Reset))
		}
	}
	fmt.Printf("  %s\n\n", strings.Join(parts, Border+" ── "+Reset))
}

// KVRow représente une ligne clé/valeur dans une section de tableau de bord.
type KVRow struct {
	Label string
	Value string
}

// CardSection regroupe un titre de section et ses lignes dans une carte structurée.
type CardSection struct {
	Title string
	Rows  []KVRow
	Lines []string // Lignes libres optionnelles (alertes, notes...)
}

// RenderDiffBar dessine une mini-barre proportionnelle (+ vert / - rouge) pour un fichier modifié.
func RenderDiffBar(added, removed, barWidth int) string {
	if barWidth <= 0 {
		barWidth = 8
	}
	total := added + removed
	if total == 0 {
		return Muted + strings.Repeat("·", barWidth) + Reset
	}
	greenCells := (added * barWidth) / total
	if added > 0 && greenCells == 0 {
		greenCells = 1
	}
	redCells := barWidth - greenCells
	if removed == 0 {
		greenCells = barWidth
		redCells = 0
	} else if removed > 0 && redCells == 0 {
		redCells = 1
		greenCells = barWidth - 1
	}
	return Green + strings.Repeat("▰", greenCells) + Red + strings.Repeat("▰", redCells) + Reset
}

// CommitTypeColor renvoie la couleur associée à un type Conventional Commits.
func CommitTypeColor(commitType string) string {
	switch strings.ToLower(strings.TrimSpace(commitType)) {
	case "feat":
		return Green
	case "fix":
		return Red
	case "refactor":
		return Magenta
	case "docs":
		return Blue
	case "perf":
		return Yellow
	case "test":
		return Cyan
	case "build", "ci", "chore":
		return Gray
	default:
		return Cyan
	}
}
