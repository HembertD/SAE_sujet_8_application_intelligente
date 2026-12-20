package views

import (
	"bufio"
	"fmt"
	"strconv"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ShowIntegrationFlow orchestre l'intégration d'une branche dans la branche
// courante (#137) : choix de la branche, analyse et recommandation du backend,
// choix de la stratégie, confirmation, puis bascule vers l'écran des conflits
// si le merge / rebase s'arrête sur des conflits.
// Aucune opération Git n'est lancée sans confirmation explicite.
func ShowIntegrationFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) {
	printIntegrationHeader(status)

	// Une opération déjà en cours se termine dans l'écran des conflits.
	if status.HasOperationInProgress() {
		ui.PrintWarning(fmt.Sprintf("%s est déjà en cours : il faut le terminer ou l'annuler avant d'intégrer une autre branche.",
			capitalize(operationLabel(status.Operation))))
		waitForEnter(reader)
		ShowConflictFlow(reader, client, status)
		return
	}

	target, ok := selectBranch(reader, client)
	if !ok {
		return
	}

	spinner := ui.NewSpinner(fmt.Sprintf("Analyse de l'intégration de '%s'...", target))
	spinner.Start()
	analysis, err := client.AnalyzeIntegration(target)
	spinner.Stop("")
	if err != nil || analysis == nil {
		ui.PrintErrorCard("Analyse Impossible", fmt.Sprintf("Impossible d'analyser l'intégration de '%s' : %s", target, errText(err)))
		waitForEnter(reader)
		return
	}

	printIntegrationAnalysis(analysis)
	if len(analysis.Blockers) > 0 {
		ui.PrintErrorCard("Intégration Bloquée", "Aucune opération n'a été lancée :", analysis.Blockers...)
		waitForEnter(reader)
		return
	}
	if analysis.Behind == 0 {
		ui.PrintInfo(analysis.Reason)
		waitForEnter(reader)
		return
	}

	strategy, ok := selectStrategy(reader, analysis)
	if !ok {
		return
	}
	if strategy == "rebase" && analysis.CurrentPublished {
		ui.PrintWarning(fmt.Sprintf("La branche '%s' est déjà publiée : le rebase réécrit %d commit(s) déjà partagés. Il faudra ensuite un « git push --force-with-lease », et les autres personnes qui utilisent cette branche devront la resynchroniser.",
			analysis.CurrentBranch, analysis.Ahead))
	}
	if !confirm(reader, integrationQuestion(strategy, analysis)) {
		ui.PrintInfo("Aucune opération n'a été lancée.")
		waitForEnter(reader)
		return
	}

	runIntegration(reader, client, target, strategy)
}

func printIntegrationHeader(status *models.RepoStatus) {
	ui.ClearTerminal()
	ui.PrintBanner(status)
	fmt.Println(ui.Bold + ui.Cyan + "🔀 Intégration de branches" + ui.Reset)
	fmt.Println(ui.Dim + "Merge ou rebase d'une branche dans la branche courante, avec une stratégie recommandée." + ui.Reset)
	fmt.Println()
}

// selectBranch propose les branches locales puis distantes (hors branche courante).
func selectBranch(reader *bufio.Reader, client bridge.BackendClient) (string, bool) {
	spinner := ui.NewSpinner("Récupération des branches...")
	spinner.Start()
	branches, err := client.ListBranches()
	spinner.Stop("")
	if err != nil || branches == nil {
		ui.PrintErrorCard("Branches Inaccessibles", fmt.Sprintf("Impossible de lister les branches : %s", errText(err)),
			"Vérifiez que le répertoire cible est un dépôt Git valide.")
		waitForEnter(reader)
		return "", false
	}

	var names []string
	var items []ui.MenuItem
	add := func(name, detail string) {
		if name == branches.Current {
			return
		}
		names = append(names, name)
		items = append(items, ui.MenuItem{Key: strconv.Itoa(len(names)), Label: "🌿 " + name, Detail: detail, Color: ui.Yellow})
	}
	for _, b := range branches.Local {
		add(b, "Branche locale")
	}
	for _, b := range branches.Remote {
		add(b, "Branche distante (état du dernier fetch)")
	}
	if len(names) == 0 {
		ui.PrintInfo(fmt.Sprintf("Aucune autre branche que '%s' : il n'y a rien à intégrer.", branches.Current))
		waitForEnter(reader)
		return "", false
	}
	items = append(items, ui.MenuItem{Key: "R", Label: "🚪 Retour au menu principal", Detail: "Rien n'est modifié.", Color: ui.Cyan})

	choice, err := ui.SelectMenuItem(reader, fmt.Sprintf("Branche à intégrer dans '%s'", branches.Current), items, 0, "R")
	if err != nil || choice == "R" {
		return "", false
	}
	n, errNum := strconv.Atoi(choice)
	if errNum != nil || n < 1 || n > len(names) {
		return "", false
	}
	return names[n-1], true
}

func printIntegrationAnalysis(a *models.IntegrationAnalysis) {
	published := "non"
	if a.CurrentPublished {
		published = "oui"
	}
	lines := []string{"",
		fmt.Sprintf("  Branche courante   : %s%s%s (publiée : %s)", ui.Bold, a.CurrentBranch, ui.Reset, published),
		fmt.Sprintf("  Branche à intégrer : %s%s%s", ui.Bold, a.Target, ui.Reset),
		fmt.Sprintf("  Commits à intégrer : %s%d%s", ui.Bold, a.Behind, ui.Reset),
		fmt.Sprintf("  Commits propres    : %s%d%s", ui.Bold, a.Ahead, ui.Reset),
		""}
	if a.Recommended == "merge" || a.Recommended == "rebase" {
		lines = append(lines,
			fmt.Sprintf("  %s💡 Recommandation : %s%s", ui.Bold+ui.Green, a.Recommended, ui.Reset),
			fmt.Sprintf("  %s%s%s", ui.Dim, a.Reason, ui.Reset), "")
	}
	ui.PrintCard("Analyse de l'intégration", lines, 72, ui.Cyan)
	fmt.Println()
}

// selectStrategy propose merge et rebase, la stratégie recommandée en premier choix.
func selectStrategy(reader *bufio.Reader, a *models.IntegrationAnalysis) (string, bool) {
	mergeDetail := "Crée un commit de merge : l'historique des deux branches est conservé tel quel."
	if a.CanFastForward {
		mergeDetail = "Avance rapide : la branche est simplement déplacée, aucun commit n'est créé."
	}
	rebaseDetail := fmt.Sprintf("Rejoue vos %d commit(s) au-dessus de '%s' : historique linéaire, commits réécrits.", a.Ahead, a.Target)

	items := []ui.MenuItem{
		{Key: "M", Label: "🔀 Merge" + recommendedSuffix(a, "merge"), Detail: mergeDetail, Color: ui.Green},
		{Key: "B", Label: "📐 Rebase" + recommendedSuffix(a, "rebase"), Detail: rebaseDetail, Color: ui.Yellow},
		{Key: "R", Label: "🚪 Retour au menu principal", Detail: "Rien n'est modifié.", Color: ui.Cyan},
	}
	defaultIndex := 0
	if a.Recommended == "rebase" {
		defaultIndex = 1
	}
	choice, err := ui.SelectMenuItem(reader, "Stratégie d'intégration", items, defaultIndex, "R")
	switch {
	case err != nil:
		return "", false
	case choice == "M":
		return "merge", true
	case choice == "B":
		return "rebase", true
	}
	return "", false
}

func recommendedSuffix(a *models.IntegrationAnalysis, strategy string) string {
	if a.Recommended == strategy {
		return " (recommandé)"
	}
	return ""
}

func integrationQuestion(strategy string, a *models.IntegrationAnalysis) string {
	if strategy == "rebase" {
		return fmt.Sprintf("Rebaser '%s' sur '%s' ?", a.CurrentBranch, a.Target)
	}
	return fmt.Sprintf("Fusionner '%s' dans '%s' ?", a.Target, a.CurrentBranch)
}

// runIntegration lance l'opération confirmée et bascule vers l'écran des
// conflits si elle s'arrête sur des conflits.
func runIntegration(reader *bufio.Reader, client bridge.BackendClient, target, strategy string) {
	spinner := ui.NewSpinner(fmt.Sprintf("Intégration de '%s' (%s) en cours...", target, strategy))
	spinner.Start()
	res, err := client.Integrate(target, strategy)
	spinner.Stop("")
	if err != nil || res == nil {
		ui.PrintErrorCard("Échec de l'Intégration", fmt.Sprintf("Impossible d'intégrer '%s' : %s", target, errText(err)))
		waitForEnter(reader)
		return
	}

	switch res.Status {
	case "conflicts":
		ui.PrintWarning(res.Message)
		ui.PrintInfo("Ouverture de l'écran de résolution des conflits.")
		waitForEnter(reader)
		status, errStatus := client.GetRepoStatus()
		if errStatus != nil {
			status = nil
		}
		ShowConflictFlow(reader, client, status)
	case "up_to_date":
		ui.PrintInfo(res.Message)
		waitForEnter(reader)
	default:
		ui.PrintSuccess(fmt.Sprintf("%s [SHA: %s%s%s]", res.Message, ui.Bold+ui.Green, res.Sha, ui.Reset))
		ui.NotifySuccess(fmt.Sprintf("'%s' intégrée.", target))
		waitForEnter(reader)
	}
}

func errText(err error) string {
	if err == nil {
		return "réponse vide du backend"
	}
	return err.Error()
}
