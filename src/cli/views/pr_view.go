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

// prAsyncResult transporte le résultat d'une génération de Pull Request en tâche de fond.
type prAsyncResult struct {
	proposal *models.PRProposal
	err      error
}

// generatePRAsync lance la génération de PR dans une goroutine tout en laissant
// le panneau de progression animé et annulable (Ctrl+C).
func generatePRAsync(client bridge.BackendClient, run func() (*models.PRProposal, error), progress *ui.LiveProgress) (*models.PRProposal, error, bool) {
	progress.Start()
	resultCh := make(chan prAsyncResult, 1)
	go func() {
		proposal, err := run()
		resultCh <- prAsyncResult{proposal: proposal, err: err}
	}()

	var result prAsyncResult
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

// generatePRProposal encapsule l'appel LLM pour générer le titre et le corps de la PR.
func generatePRProposal(client bridge.BackendClient, baseBranch, feedback string) (*models.PRProposal, bool, bool) {
	label := fmt.Sprintf("Génération de la Pull Request (base : %s)", baseBranch)
	if strings.TrimSpace(feedback) != "" {
		label = "Régénération de la Pull Request avec consigne"
	}

	progress := ui.NewLiveProgress(label)
	proposal, errGen, cancelled := generatePRAsync(
		client,
		func() (*models.PRProposal, error) {
			return client.GeneratePRWithProgress(baseBranch, feedback, progress.Update)
		},
		progress,
	)

	if cancelled || errors.Is(errGen, bridge.ErrGenerationCanceled) {
		ui.PrintWarning("Génération annulée : aucune Pull Request n'a été créée.")
		return nil, true, true
	}

	isError := errGen != nil || proposal == nil || !proposal.Success || strings.TrimSpace(proposal.Title) == ""
	if isError {
		errMsg := "aucune réponse exploitable du serveur LLM"
		if errGen != nil {
			errMsg = errGen.Error()
		} else if proposal != nil && proposal.Error != "" {
			errMsg = proposal.Error
		}
		ui.PrintErrorCard("Erreur de Génération de la Pull Request", errMsg,
			"Vérifiez que le serveur Ollama est démarré et accessible (menu Configuration).",
			"Assurez-vous que la branche courante comporte au moins un commit d'écart avec la cible.",
		)
		ui.NotifyError("Échec de la génération de la Pull Request : " + errMsg)
		return proposal, true, false
	}

	ui.NotifySuccess("Description de Pull Request générée avec succès !")
	return proposal, false, false
}

// selectPRBaseBranch propose la liste des branches cibles disponibles,
// avec DefaultBase (ex. dev) en premier choix.
func selectPRBaseBranch(reader *bufio.Reader, info *models.PRBranchesResponse) (string, bool) {
	if info == nil || len(info.BaseBranches) == 0 {
		return "", false
	}

	items := make([]ui.MenuItem, 0, len(info.BaseBranches)+1)
	for i, branch := range info.BaseBranches {
		detail := "Branche cible de la Pull Request"
		if branch == info.DefaultBase {
			detail = "Branche cible recommandée par défaut"
		}
		items = append(items, ui.MenuItem{
			Key:    fmt.Sprintf("%d", i+1),
			Label:  branch,
			Detail: detail,
			Color:  ui.Cyan,
		})
	}
	items = append(items, ui.MenuItem{
		Key:    "A",
		Label:  "❌ Annuler et revenir au menu principal",
		Detail: "Abandonne la création de la Pull Request.",
		Color:  ui.Red,
	})

	choice, err := ui.SelectMenuItem(reader, "Branche cible de la Pull Request", items, 0, "A")
	if err != nil || choice == "A" {
		return "", false
	}
	for i, branch := range info.BaseBranches {
		if choice == fmt.Sprintf("%d", i+1) || choice == strings.ToUpper(branch) {
			return branch, true
		}
	}
	return info.DefaultBase, info.DefaultBase != ""
}

// ShowCreatePRFlow orchestre le flux classique non-TTY de génération et création de Pull Request.
func ShowCreatePRFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) {
	ui.ClearTerminal()
	ui.PrintAppHeader(status, "Accueil", "Créer une Pull Request")

	prSteps := []string{"Branche cible", "Génération IA", "Prévisualisation", "Création"}
	ui.PrintStepBar(prSteps, 0)

	spinner := ui.NewSpinner("Analyse des branches et de l'état de GitHub CLI (gh)...")
	spinner.Start()
	info, err := client.ListPRBranches()
	spinner.Stop("")

	if err != nil || info == nil || !info.Success {
		errMsg := "Impossible de récupérer les branches candidates pour la Pull Request."
		if err != nil {
			errMsg = err.Error()
		} else if info != nil && info.Error != "" {
			errMsg = info.Error
		}
		ui.PrintErrorCard("Branches PR Indisponibles", errMsg)
		waitForEnter(reader)
		return
	}

	if len(info.BaseBranches) == 0 {
		ui.PrintErrorCard("Aucune branche cible", "Aucune autre branche cible n'a été trouvée pour créer une Pull Request.")
		waitForEnter(reader)
		return
	}

	if !info.GHAvailable || !info.GHAuthenticated {
		warnMsg := info.GHError
		if warnMsg == "" {
			warnMsg = "GitHub CLI (`gh`) n'est pas disponible ou pas authentifié : la création finale pourra être bloquée."
		}
		ui.PrintWarning(warnMsg)
	}

	baseBranch, ok := selectPRBaseBranch(reader, info)
	if !ok {
		ui.PrintInfo("Création de Pull Request annulée.")
		return
	}

	// Si la branche locale n'est pas encore poussée sur origin, proposer de la pousser.
	isPushed := info.IsPushed
	if !isPushed {
		ui.PrintWarning(fmt.Sprintf("La branche locale '%s' n'est pas encore poussée sur origin.", info.CurrentBranch))
		if ui.Confirm(reader, fmt.Sprintf("Voulez-vous pousser '%s' maintenant avant de créer la PR ?", info.CurrentBranch), true) {
			spPush := ui.NewSpinner("Envoi de la branche vers origin (git push)...")
			spPush.Start()
			pushRes, pushErr := client.Push()
			spPush.Stop("")
			if pushErr == nil && (pushRes == nil || !pushRes.Success) {
				pushErr = fmt.Errorf("%s", actionError(pushRes))
			}
			if pushErr != nil {
				ui.PrintErrorCard("Échec du Push", fmt.Sprintf("Impossible de pousser la branche : %v", pushErr))
				waitForEnter(reader)
				return
			}
			isPushed = true
			ui.PrintSuccess(pushRes.Message)
		}
	}

	ui.PrintStepBar(prSteps, 1)
	proposal, isError, cancelled := generatePRProposal(client, baseBranch, "")
	if cancelled {
		return
	}

	// Boucle de prévisualisation et d'ajustement avant création explicite.
	for {
		if !isError && proposal != nil {
			fmt.Println()
			ui.PrintStepBar(prSteps, 2)
			header := fmt.Sprintf("PR : %s → %s", info.CurrentBranch, baseBranch)
			if proposal.CommitCount > 0 {
				header += fmt.Sprintf(" (%d commit(s))", proposal.CommitCount)
			}
			lines := []string{
				fmt.Sprintf("%sTitre :%s %s", ui.Bold+ui.Cyan, ui.Reset, proposal.Title),
				"",
			}
			lines = append(lines, ui.RenderMarkdownLines(proposal.Body, ui.LayoutWidth()-4)...)
			ui.PrintCard(header, lines, 0, ui.Cyan)
			if proposal.Metrics != nil {
				ui.PrintGenerationMetricsCard(proposal.Metrics, 0)
			}
			fmt.Println()
		}

		var items []ui.MenuItem
		if !isError && proposal != nil {
			items = append(items,
				ui.MenuItem{
					Key:    "V",
					Label:  "✅ Valider et créer la Pull Request",
					Detail: "Une confirmation explicite sera demandée avant la création sur GitHub.",
					Color:  ui.Green,
				},
				ui.MenuItem{
					Key:    "D",
					Label:  "📝 Créer en brouillon (draft)",
					Detail: "Ouvre la Pull Request en mode brouillon après confirmation.",
					Color:  ui.Cyan,
				},
			)
		}
		items = append(items,
			ui.MenuItem{
				Key:    "R",
				Label:  "🔄 Régénérer avec une consigne (feedback)",
				Detail: "Demander à l'IA d'ajuster le titre ou la description.",
				Color:  ui.Yellow,
			},
			ui.MenuItem{
				Key:    "T",
				Label:  "✏️  Éditer le titre",
				Detail: "Modifier manuellement le titre de la Pull Request.",
				Color:  ui.Magenta,
			},
			ui.MenuItem{
				Key:    "A",
				Label:  "❌ Annuler et revenir au menu principal",
				Detail: "Aucune Pull Request ne sera créée.",
				Color:  ui.Red,
			},
		)

		choice, selErr := ui.SelectMenuItem(reader, "Actions Pull Request", items, 0, "A")
		if selErr != nil || choice == "A" {
			ui.PrintInfo("Opération annulée. Aucune Pull Request n'a été créée.")
			waitForEnter(reader)
			return
		}

		switch choice {
		case "V", "D":
			if isError || proposal == nil || strings.TrimSpace(proposal.Title) == "" {
				ui.PrintErrorCard("Création Impossible", "Impossible de créer une Pull Request sans titre valide.")
				continue
			}
			draft := choice == "D"
			if !isPushed {
				ui.PrintWarning(fmt.Sprintf("La branche '%s' n'est pas encore poussée sur origin.", info.CurrentBranch))
				if !ui.Confirm(reader, "Pousser la branche maintenant pour pouvoir créer la PR ?", true) {
					ui.PrintInfo("Création annulée : la branche doit être poussée sur origin.")
					continue
				}
				spPush := ui.NewSpinner("Envoi de la branche vers origin (git push)...")
				spPush.Start()
				pushRes, pushErr := client.Push()
				spPush.Stop("")
				if pushErr == nil && (pushRes == nil || !pushRes.Success) {
					pushErr = fmt.Errorf("%s", actionError(pushRes))
				}
				if pushErr != nil {
					ui.PrintErrorCard("Échec du Push", fmt.Sprintf("Impossible de pousser la branche : %v", pushErr))
					waitForEnter(reader)
					return
				}
				isPushed = true
				ui.PrintSuccess(pushRes.Message)
			}

			confirmLabel := fmt.Sprintf("Confirmer la création de la Pull Request '%s' vers '%s' ?", proposal.Title, baseBranch)
			if draft {
				confirmLabel = fmt.Sprintf("Confirmer la création en brouillon (draft) de la PR '%s' vers '%s' ?", proposal.Title, baseBranch)
			}
			if !ui.Confirm(reader, confirmLabel, false) {
				ui.PrintInfo("Création sur GitHub annulée.")
				continue
			}

			ui.PrintStepBar(prSteps, 3)
			spCreate := ui.NewSpinner("Création de la Pull Request sur GitHub via gh...")
			spCreate.Start()
			res, createErr := client.CreatePR(models.CreatePRRequest{
				BaseBranch: baseBranch,
				Title:      proposal.Title,
				Body:       proposal.Body,
				Draft:      draft,
			})
			spCreate.Stop("")

			if createErr != nil || res == nil || !res.Success {
				msg := "Impossible de créer la Pull Request sur GitHub."
				if createErr != nil {
					msg = createErr.Error()
				} else if res != nil && res.Error != "" {
					msg = res.Error
				}
				ui.PrintErrorCard("Échec de Création de la Pull Request", msg)
				waitForEnter(reader)
				continue
			}

			if res.URL != "" {
				ui.PrintSuccess(fmt.Sprintf("Pull Request créée : %s", res.URL))
			} else if res.Message != "" {
				ui.PrintSuccess(res.Message)
			} else {
				ui.PrintSuccess("Pull Request créée avec succès !")
			}
			waitForEnter(reader)
			return

		case "R":
			fmt.Printf("\n  %s💬 Consigne pour régénérer la Pull Request :%s\n  %s❯%s ", ui.Bold+ui.Yellow, ui.Reset, ui.Cyan, ui.Reset)
			fb, _ := reader.ReadString('\n')
			feedback := strings.TrimSpace(fb)
			if feedback == "" {
				feedback = "Améliore la clarté et la précision du titre et de la description."
			}
			newProp, newErr, wasCancelled := generatePRProposal(client, baseBranch, feedback)
			if wasCancelled {
				ui.PrintInfo("Régénération annulée, proposition précédente conservée.")
			} else {
				proposal = newProp
				isError = newErr
			}

		case "T":
			if proposal == nil {
				proposal = &models.PRProposal{Success: true, BaseBranch: baseBranch, HeadBranch: info.CurrentBranch}
			}
			fmt.Printf("\n  %sNouveau titre%s [%s] : ", ui.Bold, ui.Reset, proposal.Title)
			newTitle, _ := reader.ReadString('\n')
			newTitle = strings.TrimSpace(newTitle)
			if newTitle != "" {
				proposal.Title = newTitle
				proposal.Success = true
				isError = false
			}
		}
	}
}
