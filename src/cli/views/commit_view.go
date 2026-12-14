package views

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ShowCommitFlow orchestre l'écran interactif de génération de commit
func ShowCommitFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) {
	ui.ClearTerminal()
	ui.PrintBanner(status)
	width := 72

	// Pendant un conflit, proposer « git add -A » indexerait les fichiers avec
	// leurs marqueurs <<<<<<< : la résolution passe par l'écran dédié.
	if status != nil && status.ConflictCount > 0 {
		ui.PrintErrorCard("Conflits Non Résolus",
			fmt.Sprintf("%s est en cours avec %d fichier(s) en conflit : impossible de créer un commit classique.",
				capitalize(operationLabel(status.Operation)), status.ConflictCount),
			"Résolvez-les depuis le menu principal, option [3] Résoudre les conflits.",
		)
		waitForEnter(reader)
		return
	}

	fmt.Println(ui.Bold + ui.Cyan + "📝 [ÉTAPE 1/4] Analyse des modifications locales" + ui.Reset)
	fmt.Println()

	// 1. Récupération du diff depuis le backend Python
	spinnerDiff := ui.NewSpinner("Récupération de l'état Git et filtrage des secrets...")
	spinnerDiff.Start()
	diffResp, err := client.GetDiff()
	spinnerDiff.Stop("")

	if err != nil {
		ui.PrintErrorCard("Analyse Git", fmt.Sprintf("Échec de récupération du diff : %v", err), "Vérifiez que le répertoire cible est un dépôt Git valide.")
		waitForEnter(reader)
		return
	}

	// 2. Gestion de l'absence de fichiers staged
	if len(diffResp.Files) == 0 {
		ui.PrintWarning("Aucune modification n'est actuellement indexée (staged).")
		fmt.Printf("  %s👉 Voulez-vous indexer automatiquement toutes les modifications (git add -A) ? [O/n] :%s ", ui.Bold+ui.Yellow, ui.Reset)
		ans, _ := reader.ReadString('\n')
		ans = strings.ToLower(strings.TrimSpace(ans))

		if ans == "o" || ans == "oui" || ans == "" {
			spinnerStage := ui.NewSpinner("Indexation des fichiers en cours...")
			spinnerStage.Start()
			res, stageErr := client.StageAll()
			spinnerStage.Stop("")
			if stageErr == nil && (res == nil || !res.Success) {
				stageErr = fmt.Errorf("%s", actionError(res))
			}

			if stageErr != nil {
				ui.PrintErrorCard("Indexation Git", fmt.Sprintf("Erreur lors de l'indexation (git add -A) : %v", stageErr))
				waitForEnter(reader)
				return
			}
			ui.PrintSuccess(res.Message)

			// Re-télécharger le diff actualisé
			diffResp, _ = client.GetDiff()
		} else {
			ui.PrintInfo("Opération annulée. Indexez d'abord vos fichiers puis relancez le menu.")
			waitForEnter(reader)
			return
		}
	}

	// 3. Affichage du tableau des fichiers modifiés
	ui.PrintDiffTable(diffResp.Files, width)
	fmt.Println()

	// 4. Génération initiale du message de commit avec le LLM
	proposal, isError, cancelled := generateCommit(client, "")
	if cancelled {
		// Annulation de la génération initiale : retour au menu principal.
		return
	}

	// 5. Boucle d'interaction et de décision utilisateur (Event Loop)
	for {
		if !isError && proposal != nil {
			fmt.Println()
			ui.PrintCommitCard(proposal.Type, proposal.Scope, proposal.Subject, proposal.Body, width)
			if proposal.Metrics != nil {
				ui.PrintGenerationMetricsCard(proposal.Metrics, width)
			}
			fmt.Println()
		}

		// Affichage des actions disponibles
		fmt.Println(ui.Bold + "  Actions disponibles :" + ui.Reset)
		if !isError {
			fmt.Printf("    %s[V]%s Valider et appliquer le commit\n", ui.Green+ui.Bold, ui.Reset)
		}
		fmt.Printf("    %s[R]%s Refuser et commenter pour régénérer avec l'IA\n", ui.Yellow+ui.Bold, ui.Reset)
		fmt.Printf("    %s[T]%s Imposer un type Conventional Commit et régénérer\n", ui.Magenta+ui.Bold, ui.Reset)
		fmt.Printf("    %s[M]%s Modifier manuellement le message avant de commiter\n", ui.Cyan+ui.Bold, ui.Reset)
		fmt.Printf("    %s[A]%s Annuler et revenir au menu principal\n\n", ui.Red+ui.Bold, ui.Reset)

		promptChoices := "V/R/T/M/A"
		if isError {
			promptChoices = "R/T/M/A"
		}
		prompt := fmt.Sprintf("  %s👉 Votre choix (%s) :%s ", ui.Bold+ui.Yellow, promptChoices, ui.Reset)
		choice, err := ReadChoice(reader, prompt)
		if err != nil {
			return
		}

		switch choice {
		case "V":
			if isError || proposal == nil || !proposal.Success || strings.ToLower(proposal.Type) == "erreur" || proposal.Subject == "" {
				ui.PrintErrorCard("Validation Impossible", "Impossible de valider un message de commit en erreur ou incomplet.",
					"Modifiez manuellement le message avec l'option [M]",
					"Ou relancez la génération avec une consigne avec [R] ou [T]",
				)
				continue
			}

			finalMessage := formatCommit(proposal.Type, proposal.Scope, proposal.Subject, proposal.Body)
			spinnerCommit := ui.NewSpinner("Application du commit via Git...")
			spinnerCommit.Start()
			res, errCommit := client.ApplyCommit(finalMessage)
			spinnerCommit.Stop("")
			if errCommit == nil && (res == nil || !res.Success) {
				errCommit = fmt.Errorf("%s", actionError(res))
			}

			if errCommit != nil {
				ui.PrintErrorCard("Échec du Commit", fmt.Sprintf("Impossible d'appliquer le commit Git : %v", errCommit))
				waitForEnter(reader)
				return
			}

			ui.PrintSuccess(fmt.Sprintf("Commit créé avec succès ! [SHA: %s%s%s]", ui.Bold+ui.Green, res.Sha, ui.Reset))

			// Proposition de Push
			fmt.Printf("  %s👉 Voulez-vous pousser vos modifications vers le serveur distant (git push) ? [o/N] :%s ", ui.Bold+ui.Yellow, ui.Reset)
			pushAns, _ := reader.ReadString('\n')
			pushAns = strings.ToLower(strings.TrimSpace(pushAns))

			if pushAns == "o" || pushAns == "oui" {
				spinnerPush := ui.NewSpinner("Envoi des modifications en cours (git push)...")
				spinnerPush.Start()
				resPush, errPush := client.Push()
				spinnerPush.Stop("")
				if errPush == nil && (resPush == nil || !resPush.Success) {
					errPush = fmt.Errorf("%s", actionError(resPush))
				}

				if errPush != nil {
					ui.PrintErrorCard("Échec du Push", fmt.Sprintf("Impossible de pousser vers le dépôt distant : %v", errPush),
						"Vérifiez votre connexion réseau et vos droits d'accès sur le dépôt distant.",
					)
				} else {
					ui.PrintSuccess(resPush.Message)
				}
			}

			waitForEnter(reader)
			return

		case "R":
			fmt.Printf("\n  %s💬 Donnez votre consigne à l'IA pour ajuster le commit :%s\n", ui.Bold+ui.Yellow, ui.Reset)
			fmt.Printf("  %s💡 Astuce : vous pouvez imposer un type (ex: \"type: fix\", \"c'est un feat\")%s\n  > ", ui.Dim, ui.Reset)
			fb, _ := reader.ReadString('\n')
			feedback := strings.TrimSpace(fb)
			if feedback == "" {
				feedback = "Corrige et améliore la précision du message."
			}
			newProposal, isErr, cancelled := generateCommit(client, feedback)
			if cancelled {
				// Annulation d'une régénération : on garde la proposition précédente.
				ui.PrintInfo("Régénération annulée, proposition précédente conservée.")
			} else {
				proposal = newProposal
				isError = isErr
			}

		case "T":
			newProposal, isErr, canceled := promptForcedType(reader, client)
			if !canceled {
				proposal = newProposal
				isError = isErr
			}

		case "M":
			if proposal == nil {
				ui.PrintWarning("Aucune proposition à éditer.")
				continue
			}
			isError = promptManualEdit(reader, proposal)

		case "A":
			ui.PrintInfo("Opération abandonnée. Aucun commit n'a été créé.")
			waitForEnter(reader)
			return

		default:
			if isError {
				ui.PrintWarning("Choix non reconnu, veuillez choisir parmi R, T, M ou A.")
			} else {
				ui.PrintWarning("Choix non reconnu, veuillez choisir parmi V, R, T, M ou A.")
			}
		}
	}
}

// commitAsyncResult transporte le résultat d'une génération lancée en tâche de fond.
type commitAsyncResult struct {
	proposal *models.CommitProposal
	err      error
}

// generateCommitAsync lance l'inférence dans une goroutine : le panneau de
// progression tourne pendant que l'utilisateur peut annuler avec Ctrl+C. Le
// select sur Context().Done() rend l'attente réellement asynchrone : la vue
// n'est plus bloquée par l'appel Python (issue #83).
func generateCommitAsync(client bridge.BackendClient, run func() (*models.CommitProposal, error), progress *ui.LiveProgress) (*models.CommitProposal, error, bool) {
	progress.Start()
	resultCh := make(chan commitAsyncResult, 1)
	go func() {
		proposal, err := run()
		resultCh <- commitAsyncResult{proposal: proposal, err: err}
	}()

	var result commitAsyncResult
	select {
	case result = <-resultCh:
	case <-progress.Context().Done():
		client.CancelGeneration()
		result = <-resultCh
	}
	cancelled := progress.Cancelled()
	progress.Stop()

	return result.proposal, result.err, cancelled
}

// generateCommit encapsule l'appel au LLM avec affichage temps réel (tokens/durée) et gestion standardisée des erreurs.
// Renvoie (proposition, isError, cancelled). Si cancelled est true pour la génération initiale,
// l'appelant doit revenir au menu principal. Pour une régénération ([R]/[T]), la proposition
// précédente est conservée par l'appelant.
func generateCommit(client bridge.BackendClient, feedback string) (*models.CommitProposal, bool, bool) {
	actionLabel := "Génération du commit"
	if feedback != "" {
		actionLabel = "Régénération avec consigne"
	}

	progress := ui.NewLiveProgress(actionLabel)

	proposal, errGen, cancelled := generateCommitAsync(
		client,
		func() (*models.CommitProposal, error) {
			return client.GenerateCommitWithProgress(feedback, progress.Update)
		},
		progress,
	)

	if cancelled || errors.Is(errGen, bridge.ErrGenerationCanceled) {
		ui.PrintWarning("Génération annulée : aucun commit n'a été créé.")
		return nil, true, true
	}

	isError := (errGen != nil) || (proposal != nil && (!proposal.Success || proposal.Subject == "" || strings.ToLower(proposal.Type) == "erreur"))
	if isError {
		errMsg := "délai d'attente dépassé (timeout) ou aucune réponse du serveur LLM"
		if errGen != nil {
			errMsg = errGen.Error()
		} else if proposal != nil && proposal.Error != "" {
			errMsg = proposal.Error
		}

		ui.PrintErrorCard("Erreur de Génération du Commit", errMsg,
			"Vérifiez que le serveur Ollama est démarré et accessible (menu [5] Configuration)",
			"Réessayez avec une consigne [R] ou imposez un type [T]",
			"Ou saisissez manuellement votre message [M]",
			"Vous pouvez aussi annuler l'opération et revenir au menu principal [A]",
		)
		if proposal != nil && proposal.Metrics != nil && (proposal.Metrics.DurationMs > 0 || proposal.Metrics.TotalTokens > 0) {
			ui.PrintInfo(fmt.Sprintf("Durée avant échec : %s  •  Tokens consommés : %d",
				ui.FormatDurationMs(proposal.Metrics.DurationMs), proposal.Metrics.TotalTokens))
		}

		if proposal == nil {
			proposal = &models.CommitProposal{
				Success: false,
				Type:    "feat",
				Scope:   "",
				Subject: "",
				Body:    "",
				Error:   errMsg,
			}
		}

		ui.NotifyError(fmt.Sprintf("Échec de la génération du commit : %s", errMsg))
	} else {
		ui.NotifySuccess("Message de commit généré avec succès !")
	}

	return proposal, isError, false
}

// promptManualEdit guide l'utilisateur pour éditer manuellement les champs du message de commit
func promptManualEdit(reader *bufio.Reader, proposal *models.CommitProposal) bool {
	fmt.Println(ui.Bold + "\n  ✏️ Modification manuelle :" + ui.Reset)

	defaultType := proposal.Type
	if strings.ToLower(defaultType) == "erreur" {
		defaultType = "feat"
	}
	fmt.Printf("  Type [%s] : ", defaultType)
	newType, _ := reader.ReadString('\n')
	newType = strings.TrimSpace(newType)
	if newType != "" {
		proposal.Type = newType
	} else {
		proposal.Type = defaultType
	}

	fmt.Printf("  Scope [%s] : ", proposal.Scope)
	newScope, _ := reader.ReadString('\n')
	newScope = strings.TrimSpace(newScope)
	if newScope != "" {
		proposal.Scope = newScope
	}

	defaultSubject := proposal.Subject
	if strings.Contains(strings.ToLower(defaultSubject), "aucune réponse") || strings.Contains(strings.ToLower(defaultSubject), "erreur") {
		defaultSubject = ""
	}
	if defaultSubject != "" {
		fmt.Printf("  Sujet [%s] : ", defaultSubject)
	} else {
		fmt.Print("  Sujet : ")
	}
	newSubject, _ := reader.ReadString('\n')
	newSubject = strings.TrimSpace(newSubject)
	if newSubject != "" {
		proposal.Subject = newSubject
	} else if defaultSubject != "" {
		proposal.Subject = defaultSubject
	}

	fmt.Printf("  Description / Body [%s] : ", proposal.Body)
	newBody, _ := reader.ReadString('\n')
	newBody = strings.TrimSpace(newBody)
	if newBody != "" {
		proposal.Body = newBody
	}

	if proposal.Type != "erreur" && proposal.Subject != "" {
		proposal.Success = true
		return false
	}
	return true
}

func formatCommit(typeStr, scope, subject, body string) string {
	msg := typeStr
	if scope != "" {
		msg += "(" + scope + ")"
	}
	msg += ": " + subject
	if body != "" {
		msg += "\n\n" + body
	}
	return msg
}

func waitForEnter(reader *bufio.Reader) {
	fmt.Printf("\n  %s[Appuyez sur Entrée pour continuer...]%s", ui.Dim, ui.Reset)
	_, _ = reader.ReadString('\n')
}

// ReadChoice lit un choix utilisateur et absorbe les appuis sur Entrée à vide sur place sans saut de ligne
func ReadChoice(reader *bufio.Reader, prompt string) (string, error) {
	parts := strings.Split(prompt, "\n")
	prefix := ""
	lastLine := prompt
	if len(parts) > 1 {
		prefix = strings.Join(parts[:len(parts)-1], "\n") + "\n"
		lastLine = parts[len(parts)-1]
		fmt.Print(prefix)
	}
	fmt.Print(lastLine)
	for {
		input, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		trimmed := strings.ToUpper(strings.TrimSpace(input))
		if trimmed == "" {
			// L'utilisateur a appuyé sur Entrée à vide : on remonte le curseur et on réécrit la ligne du prompt sur place
			fmt.Print("\033[1A\r" + lastLine + "\033[K")
			continue
		}
		return trimmed, nil
	}
}

// CommitTypeOption structure un type Conventional Commits avec sa description pour le TUI
type CommitTypeOption struct {
	Type        string
	Description string
}

// ConventionalCommitTypes liste les 9 types standards supportés par le LLM (carte #58 / #42)
var ConventionalCommitTypes = []CommitTypeOption{
	{Type: "feat", Description: "Nouvelle fonctionnalité"},
	{Type: "fix", Description: "Correction d'un bug"},
	{Type: "chore", Description: "Maintenance générale, tâches courantes"},
	{Type: "docs", Description: "Documentation (README, docstrings...)"},
	{Type: "refactor", Description: "Refactorisation de code (sans changer le comportement)"},
	{Type: "perf", Description: "Amélioration des performances"},
	{Type: "test", Description: "Ajout ou modification de tests"},
	{Type: "build", Description: "Système de build ou dépendances externes"},
	{Type: "ci", Description: "Configuration CI/CD, pipelines et scripts"},
}

// ResolveForcedType valide et normalise le choix de type saisi par numéro (1-9) ou par nom
func ResolveForcedType(input string) (string, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(input))
	if trimmed == "" {
		return "", false
	}
	switch trimmed {
	case "1":
		return "feat", true
	case "2":
		return "fix", true
	case "3":
		return "chore", true
	case "4":
		return "docs", true
	case "5":
		return "refactor", true
	case "6":
		return "perf", true
	case "7":
		return "test", true
	case "8":
		return "build", true
	case "9":
		return "ci", true
	}
	for _, opt := range ConventionalCommitTypes {
		if trimmed == opt.Type {
			return opt.Type, true
		}
	}
	return "", false
}

// BuildForcedTypeFeedback construit la consigne de feedback respectant le motif attendu par le LLM (carte #58 / #42)
func BuildForcedTypeFeedback(chosenType, comment string) string {
	return bridge.BuildForcedTypeFeedback(chosenType, comment)
}

// promptForcedType guide l'utilisateur pour sélectionner explicitement un type Conventional Commits à imposer à l'IA
func promptForcedType(reader *bufio.Reader, client bridge.BackendClient) (*models.CommitProposal, bool, bool) {
	fmt.Println()
	fmt.Println(ui.Bold + ui.Cyan + "  🏷️  Imposer un type Conventional Commit :" + ui.Reset)
	fmt.Println()
	for i, opt := range ConventionalCommitTypes {
		fmt.Printf("    %s[%d]%s %-10s %s%s%s\n",
			ui.Bold+ui.Yellow, i+1, ui.Reset,
			opt.Type,
			ui.Dim, opt.Description, ui.Reset,
		)
	}
	fmt.Printf("    %s[A]%s Annuler et revenir aux choix\n\n", ui.Bold+ui.Red, ui.Reset)

	var chosenType string
	for {
		fmt.Printf("  %s👉 Choisissez un type (1-9 ou nom, [A] pour annuler) :%s ", ui.Bold+ui.Yellow, ui.Reset)
		input, err := reader.ReadString('\n')
		if err != nil {
			return nil, true, true
		}
		trimmed := strings.TrimSpace(input)
		if strings.ToUpper(trimmed) == "A" || strings.ToLower(trimmed) == "annuler" {
			ui.PrintInfo("Opération annulée, retour aux choix.")
			return nil, false, true
		}
		t, ok := ResolveForcedType(trimmed)
		if ok {
			chosenType = t
			break
		}
		ui.PrintWarning("Type non reconnu. Entrez un numéro entre 1 et 9 ou le nom du type (ex: feat, fix).")
	}

	fmt.Printf("\n  %s💬 Consigne additionnelle pour l'IA (optionnelle, [Entrée] pour passer) :%s\n  > ", ui.Bold+ui.Yellow, ui.Reset)
	comment, _ := reader.ReadString('\n')
	feedback := BuildForcedTypeFeedback(chosenType, comment)

	proposal, isErr, cancelled := generateCommit(client, feedback)
	return proposal, isErr, cancelled
}
