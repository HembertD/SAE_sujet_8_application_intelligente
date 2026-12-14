package views

import (
	"bufio"
	"fmt"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ShowMainMenu affiche le menu principal et retourne le choix de l'utilisateur
func ShowMainMenu(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) string {
	ui.ClearTerminal()
	ui.PrintBanner(status)

	width := 72
	var menuLines []string
	menuLines = append(menuLines, "")
	menuLines = append(menuLines, fmt.Sprintf("  %s[1]%s 📝 %sGénérer un message de commit%s  (IA Conventional Commits)", ui.Yellow+ui.Bold, ui.Reset, ui.Bold, ui.Reset))
	menuLines = append(menuLines, fmt.Sprintf("  %s[2]%s 📦 %sGénérer les Release Notes%s     (Synthèse entre tags)", ui.Yellow+ui.Bold, ui.Reset, ui.Bold, ui.Reset))
	menuLines = append(menuLines, fmt.Sprintf("  %s[3]%s ⚔️  %sRésoudre les conflits%s         (Merge, rebase, cherry-pick)", ui.Yellow+ui.Bold, ui.Reset, ui.Bold, ui.Reset))
	menuLines = append(menuLines, fmt.Sprintf("  %s[4]%s 🔀 %sIntégrer une branche%s          (Merge ou rebase guidé)", ui.Yellow+ui.Bold, ui.Reset, ui.Bold, ui.Reset))
	menuLines = append(menuLines, fmt.Sprintf("  %s[5]%s ⚙️  %sConfiguration%s                  (Modèle, URL Ollama, Timeout)", ui.Yellow+ui.Bold, ui.Reset, ui.Bold, ui.Reset))
	menuLines = append(menuLines, fmt.Sprintf("  %s[6]%s 🚪 %sQuitter%s", ui.Yellow+ui.Bold, ui.Reset, ui.Bold, ui.Reset))
	menuLines = append(menuLines, "")
	if status.HasOperationInProgress() {
		menuLines = append(menuLines, fmt.Sprintf("  %s⚠ %s en cours : %d fichier(s) en conflit → option [3]%s",
			ui.Bold+ui.Red, capitalize(operationLabel(status.Operation)), status.ConflictCount, ui.Reset))
		menuLines = append(menuLines, "")
	}

	cfg, err := client.GetConfig()
	isMockInterface := client.IsMock() || (err == nil && cfg.MockInterface)
	isMockAI := err == nil && cfg.MockAI

	if isMockInterface {
		menuLines = append(menuLines, ui.Dim+"  ℹ Mock Interface actif (flag --mockInterface ou .env)"+ui.Reset)
	}
	if isMockAI {
		menuLines = append(menuLines, ui.Dim+"  ℹ Mock IA actif (flag --mockIA ou .env)"+ui.Reset)
	}

	ui.PrintCard("Menu Principal", menuLines, width, ui.Cyan)

	fmt.Println()
	prompt := fmt.Sprintf("  %s👉 Choisissez une option (1-6 ou q) :%s ", ui.Bold+ui.Yellow, ui.Reset)
	choice, err := ReadChoice(reader, prompt)
	if err != nil {
		return "q"
	}
	return choice
}
