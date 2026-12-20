package views

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// PRReviewExportFilePath retourne le chemin relatif du rapport Markdown dans review_pr/.
func PRReviewExportFilePath(review *models.PRReviewResult) string {
	if review == nil {
		return filepath.Join("review_pr", "review_branche.md")
	}
	label := review.HeadRef
	if review.PRNumber > 0 {
		label = fmt.Sprintf("pr_%d_%s", review.PRNumber, review.HeadRef)
	}
	safe := strings.Trim(unsafeFileNameChars.ReplaceAllString(label, "-"), "-.")
	if safe == "" {
		safe = "branche"
	}
	return filepath.Join("review_pr", filepath.Clean("review_"+safe+".md"))
}

// ShowPRReviewFlow orchestre la review dans le menu classique non-TTY.
func ShowPRReviewFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) {
	ui.ClearTerminal()
	ui.PrintAppHeader(status, "Accueil", "Review PR / Branche")

	targets, err := client.ListReviewTargets()
	if err != nil || targets == nil || !targets.Success {
		message := "Impossible de récupérer les cibles de review."
		if err != nil {
			message = err.Error()
		} else if targets != nil && targets.Error != "" {
			message = targets.Error
		}
		ui.PrintErrorCard("Cibles de Review Indisponibles", message)
		waitForEnter(reader)
		return
	}
	if targets.GHWarning != "" {
		ui.PrintInfo(targets.GHWarning)
	}

	opts, ok := selectPRReviewTarget(reader, targets)
	if !ok {
		return
	}
	opts.UseWorktree = true
	fmt.Print("Commande de vérification isolée [laisser vide pour ignorer] : ")
	checkCmd, readErr := reader.ReadString('\n')
	if readErr != nil {
		return
	}
	opts.CheckCmd = strings.TrimSpace(checkCmd)
	opts.RunChecks = opts.CheckCmd != ""

	progress := ui.NewLiveProgress("Génération de la review IA")
	progress.Start()
	review, reviewErr := client.GeneratePRReviewWithProgress(opts, progress.Update)
	progress.Stop()
	if errors.Is(reviewErr, bridge.ErrGenerationCanceled) {
		ui.PrintInfo("Analyse IA annulée.")
		waitForEnter(reader)
		return
	}
	if reviewErr != nil || review == nil || !review.Success || review.Markdown == "" {
		message := "Aucune réponse exploitable du serveur LLM."
		if reviewErr != nil {
			message = reviewErr.Error()
		} else if review != nil && review.Error != "" {
			message = review.Error
		}
		ui.PrintErrorCard("Erreur lors de la Review IA", message)
		waitForEnter(reader)
		return
	}

	ui.PrintCard(
		fmt.Sprintf("Review (%s...%s) — Verdict : %s", review.BaseRef, review.HeadRef, review.Verdict),
		ui.RenderMarkdownLines(review.Markdown, ui.LayoutWidth()-4),
		0,
		ui.Cyan,
	)
	for {
		items := []ui.MenuItem{
			{Key: "S", Label: "Exporter en Markdown", Detail: PRReviewExportFilePath(review), Color: ui.Green},
		}
		if review.PRNumber > 0 {
			items = append(items, ui.MenuItem{
				Key: "P", Label: fmt.Sprintf("Publier sur GitHub (PR #%d)", review.PRNumber),
				Detail: "Une confirmation explicite sera demandée.", Color: ui.Cyan,
			})
		}
		items = append(items, ui.MenuItem{Key: "R", Label: "Retour au menu principal", Color: ui.Yellow})
		choice, selErr := ui.SelectMenuItem(reader, "Actions Review PR", items, 0, "R")
		if selErr != nil || choice == "R" {
			return
		}

		switch choice {
		case "S":
			path := PRReviewExportFilePath(review)
			if err := client.SaveMarkdownFile(path, review.Markdown); err != nil {
				ui.PrintErrorCard("Échec d'Export", fmt.Sprintf("Impossible d'écrire %s : %v", path, err))
			} else {
				ui.PrintSuccess(fmt.Sprintf("Review exportée dans %s.", path))
			}
		case "P":
			confirm, readErr := ReadChoice(reader, fmt.Sprintf("Confirmer la publication sur la PR #%d ? [o/N] : ", review.PRNumber))
			if readErr != nil {
				return
			}
			confirm = strings.ToLower(strings.TrimSpace(confirm))
			if confirm != "o" && confirm != "oui" && confirm != "y" && confirm != "yes" {
				ui.PrintInfo("Publication GitHub annulée.")
				continue
			}
			result, publishErr := client.PublishPRReview(review.PRNumber, review.Verdict, review.Markdown)
			if publishErr != nil || result == nil || !result.Success {
				message := "Impossible de publier la review sur GitHub."
				if publishErr != nil {
					message = publishErr.Error()
				} else if result != nil && result.Error != "" {
					message = result.Error
				}
				ui.PrintErrorCard("Échec de Publication GitHub", message)
				waitForEnter(reader)
				continue
			}
			ui.PrintSuccess(result.Message)
			waitForEnter(reader)
			return
		}
	}
}

func selectPRReviewTarget(reader *bufio.Reader, targets *models.ReviewTargetsResponse) (models.PRReviewOptions, bool) {
	items := make([]ui.MenuItem, 0, len(targets.PRs)+2)
	for i, pr := range targets.PRs {
		items = append(items, ui.MenuItem{
			Key:    fmt.Sprintf("P%d", i+1),
			Label:  fmt.Sprintf("PR #%d — %s", pr.Number, pr.Title),
			Detail: fmt.Sprintf("%s → %s (par %s)", pr.HeadRef, pr.BaseRef, pr.Author),
			Color:  ui.Cyan,
		})
	}
	items = append(items,
		ui.MenuItem{Key: "B", Label: "Choisir les branches manuellement", Detail: "Sélectionner base et head.", Color: ui.Green},
		ui.MenuItem{Key: "R", Label: "Annuler", Color: ui.Yellow},
	)
	choice, err := ui.SelectMenuItem(reader, "Choisir une PR ou une branche", items, 0, "R")
	if err != nil || choice == "R" {
		return models.PRReviewOptions{}, false
	}
	for i, pr := range targets.PRs {
		if choice == fmt.Sprintf("P%d", i+1) {
			return models.PRReviewOptions{BaseRef: pr.BaseRef, HeadRef: pr.HeadRef, PRNumber: pr.Number}, true
		}
	}

	defaultBase := targets.RecommendedBase
	if defaultBase == "" {
		defaultBase = "dev"
	}
	fmt.Printf("Branche de base [Entrée = %s] : ", defaultBase)
	baseInput, err := reader.ReadString('\n')
	if err != nil {
		return models.PRReviewOptions{}, false
	}
	headDefault := targets.CurrentBranch
	if headDefault == "" {
		headDefault = "HEAD"
	}
	fmt.Printf("Branche cible [Entrée = %s] : ", headDefault)
	headInput, err := reader.ReadString('\n')
	if err != nil {
		return models.PRReviewOptions{}, false
	}
	baseRef := strings.ToUpper(strings.TrimSpace(baseInput))
	headRef := strings.ToUpper(strings.TrimSpace(headInput))
	if baseRef == "" {
		baseRef = defaultBase
	}
	if headRef == "" {
		headRef = headDefault
	}
	return models.PRReviewOptions{BaseRef: baseRef, HeadRef: headRef}, true
}
