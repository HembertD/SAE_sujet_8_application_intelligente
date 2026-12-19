package views

import (
	"bufio"
	"fmt"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ShowMainMenu affiche le tableau de bord interactif principal et retourne le choix utilisateur.
func ShowMainMenu(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) string {
	ui.ClearTerminal()
	ui.PrintAppHeader(status, "Accueil")

	cfg, err := client.GetConfig()
	isMockInterface := client.IsMock() || (err == nil && cfg != nil && cfg.MockInterface)
	isMockAI := err == nil && cfg != nil && cfg.MockAI

	// Alerte prioritaire si une opération Git avec conflits est en cours
	if status.HasOperationInProgress() {
		alertLines := []string{
			fmt.Sprintf("  %s⚠ %s en cours : %d fichier(s) en conflit → option [3]%s",
				ui.Bold+ui.Red, capitalize(operationLabel(status.Operation)), status.ConflictCount, ui.Reset),
		}
		ui.PrintCard("Conflits Détectés", alertLines, 0, ui.Red)
		fmt.Println()
	}

	// Indicateurs discrets des modes de développement actifs
	if isMockInterface || isMockAI {
		var badges []string
		if isMockInterface {
			badges = append(badges, ui.Pill("Mock Interface", ui.Yellow))
		}
		if isMockAI {
			badges = append(badges, ui.Pill("Mock IA", ui.Magenta))
		}
		fmt.Printf("  %sModes actifs :%s %s\n\n", ui.Muted, ui.Reset, joinBadges(badges))
	}

	commitBadge := ""
	if status != nil && status.IsGitRepo {
		if status.StagedCount > 0 {
			commitBadge = ui.Pill(fmt.Sprintf("%d staged", status.StagedCount), ui.Green)
		} else if status.UnstagedCount > 0 {
			commitBadge = ui.Pill(fmt.Sprintf("%d modifié(s)", status.UnstagedCount), ui.Yellow)
		}
	}

	conflictBadge := ""
	if status.HasOperationInProgress() {
		conflictBadge = ui.Pill(fmt.Sprintf("⚠ %d conflit(s)", status.ConflictCount), ui.Red)
	}

	configBadge := ""
	if err == nil && cfg != nil && cfg.OllamaModel != "" {
		configBadge = ui.Pill(cfg.OllamaModel, ui.Cyan)
	}

	items := []ui.MenuItem{
		{
			Key:    "1",
			Label:  "📝 Générer un message de commit",
			Detail: "Analyse du diff indexé (staged) et génération IA au format Conventional Commits.",
			Color:  ui.Green,
			Badge:  commitBadge,
		},
		{
			Key:    "2",
			Label:  "📦 Générer les Release Notes",
			Detail: "Synthèse Markdown catégorisée de l'historique Git entre deux commits ou tags.",
			Color:  ui.Magenta,
		},
		{
			Key:    "3",
			Label:  "⚔️  Résoudre les conflits",
			Detail: "Résolution assistée par IA fichier par fichier (merge, rebase, cherry-pick).",
			Color:  ui.Yellow,
			Badge:  conflictBadge,
		},
		{
			Key:    "4",
			Label:  "🔀 Intégrer une branche",
			Detail: "Intégration guidée d'une branche via merge ou rebase avec gestion des conflits.",
			Color:  ui.Blue,
		},
		{
			Key:    "5",
			Label:  "🚀 Créer une Pull Request",
			Detail: "Générer le titre et la description via l'IA puis créer la PR sur GitHub.",
			Color:  ui.Cyan,
		},
		{
			Key:    "6",
			Label:  "🔍 Review de branche / PR (IA)",
			Detail: "Analyser une Pull Request ou une branche, exporter ou publier le rapport.",
			Color:  ui.Magenta,
		},
		{
			Key:    "7",
			Label:  "⚙️  Configuration",
			Detail: "Serveur Ollama, modèle IA, conteneur Docker, Python et notifications.",
			Color:  ui.Cyan,
			Badge:  configBadge,
		},
		{
			Key:    "8",
			Label:  "🚪 Quitter",
			Detail: "Fermer Gitelligence proprement (raccourci : q ou Échap).",
			Color:  ui.Red,
		},
	}

	choice, selErr := ui.SelectMenuItem(reader, "Menu Principal", items, 0, "8")
	if selErr != nil {
		return "q"
	}
	return choice
}

func joinBadges(badges []string) string {
	out := ""
	for i, b := range badges {
		if i > 0 {
			out += "  "
		}
		out += b
	}
	return out
}
