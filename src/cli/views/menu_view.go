package views

import (
	"bufio"
	"fmt"

	bridge "sae-git-bridge"
	"sae-git-bridge/models"
	"sae-git-cli/ui"
)

// ShowMainMenu affiche le tableau de bord et le sélecteur d'actions principal.
func ShowMainMenu(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) string {
	ui.ClearTerminal()
	ui.PrintBanner(status)

	var statusLines []string
	if status.HasOperationInProgress() {
		statusLines = append(statusLines, fmt.Sprintf("  %s⚠ %s en cours : %d fichier(s) en conflit → option [3]%s",
			ui.Bold+ui.Red, capitalize(operationLabel(status.Operation)), status.ConflictCount, ui.Reset))
	}

	cfg, err := client.GetConfig()
	isMockInterface := client.IsMock() || (err == nil && cfg.MockInterface)
	isMockAI := err == nil && cfg.MockAI
	if isMockInterface {
		statusLines = append(statusLines, ui.Dim+"  ℹ Mock Interface actif (flag --mockInterface ou .env)"+ui.Reset)
	}
	if isMockAI {
		statusLines = append(statusLines, ui.Dim+"  ℹ Mock IA actif (flag --mockIA ou .env)"+ui.Reset)
	}
	if len(statusLines) > 0 {
		ui.PrintCard("Contexte", statusLines, 72, ui.Yellow)
		fmt.Println()
	}

	prompt := fmt.Sprintf("  %s👉 Choisissez une option (1-5 ou q) :%s ", ui.Bold+ui.Yellow, ui.Reset)
	choice, err := ui.SelectMenuItem(reader, "Menu Principal", mainMenuItems(), 0, "q", prompt)
	if err != nil {
		return "q"
	}
	return choice
}

func mainMenuItems() []ui.MenuItem {
	return []ui.MenuItem{
		{Key: "1", Label: "📝 Générer un message de commit", Detail: "Analyse le diff indexé et propose un Conventional Commit", Color: ui.Green, Group: "Génération"},
		{Key: "2", Label: "📦 Générer les Release Notes", Detail: "Synthétise l'historique entre deux commits ou tags", Color: ui.Yellow, Group: "Génération"},
		{Key: "3", Label: "⚔️  Résoudre les conflits", Detail: "Merge, rebase, cherry-pick ou revert en cours", Color: ui.Magenta, Group: "Opération Git"},
		{Key: "4", Label: "⚙️  Configuration", Detail: "Modèle, URL Ollama, Python, notifications et Docker", Color: ui.Cyan, Group: "Application"},
		{Key: "5", Label: "🚪 Quitter", Detail: "Ferme Gitelligence (raccourci q)", Color: ui.Red, Group: "Navigation"},
	}
}
