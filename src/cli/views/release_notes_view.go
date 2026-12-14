package views

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ReleaseNotesDir est le dossier, relatif à la racine du dépôt analysé, qui reçoit les release notes.
const ReleaseNotesDir = "release-notes"

var unsafeFileNameChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// ReleaseNotesFilePath renvoie le chemin relatif du fichier d'une génération :
// un fichier par intervalle, pour ne jamais écraser les release notes d'une
// autre version (ex: release-notes/v1.0.0_v1.1.0.md).
func ReleaseNotesFilePath(from, to models.CommitItem) string {
	return filepath.Join(ReleaseNotesDir, releaseRefLabel(from)+"_"+releaseRefLabel(to)+".md")
}

// releaseRefLabel nomme une borne par son tag (plus lisible), sinon par son SHA,
// en remplaçant les caractères interdits dans un nom de fichier ("/" de
// "release/1.0", ":" sous Windows...).
func releaseRefLabel(c models.CommitItem) string {
	label := c.Tag
	if label == "" {
		label = c.Sha
	}
	label = strings.Trim(unsafeFileNameChars.ReplaceAllString(label, "-"), "-.")
	if label == "" {
		return "inconnu"
	}
	return label
}

// ShowReleaseNotesFlow orchestre l'écran de génération de changelog / release notes avec sélection interactive des commits
// releaseNotesAsyncResult transporte le résultat d'une génération en tâche de fond.
type releaseNotesAsyncResult struct {
	notes *models.ReleaseNotesResponse
	err   error
}

// generateReleaseNotesAsync lance l'inférence dans une goroutine tout en
// laissant le panneau de progression animé et annulable (issue #83).
func generateReleaseNotesAsync(run func() (*models.ReleaseNotesResponse, error), progress *ui.LiveProgress) (*models.ReleaseNotesResponse, error, bool) {
	progress.Start()
	resultCh := make(chan releaseNotesAsyncResult, 1)
	go func() {
		notes, err := run()
		resultCh <- releaseNotesAsyncResult{notes: notes, err: err}
	}()

	var result releaseNotesAsyncResult
	select {
	case result = <-resultCh:
	case <-progress.Context().Done():
		result = <-resultCh
	}
	cancelled := progress.Cancelled()
	progress.Stop()
	return result.notes, result.err, cancelled
}

func ShowReleaseNotesFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) {
	ui.ClearTerminal()
	ui.PrintBanner(status)
	width := 72

	fmt.Println(ui.Bold + ui.Cyan + "📦 Génération de Release Notes (Changelog)" + ui.Reset)
	fmt.Println(ui.Dim + "Synthèse automatique de l'historique Git catégorisée par le LLM." + ui.Reset)
	fmt.Println()

	// 1. Récupération de l'historique complet des commits
	spinnerCommits := ui.NewSpinner("Chargement de l'historique complet des commits...")
	spinnerCommits.Start()
	commitsResp, errCommits := client.GetRecentCommits(0)
	spinnerCommits.Stop("")

	if errCommits != nil || commitsResp == nil || !commitsResp.Success || len(commitsResp.Commits) == 0 {
		errMsg := "Aucun commit trouvé dans ce dépôt Git."
		if errCommits != nil {
			errMsg = errCommits.Error()
		} else if commitsResp != nil && commitsResp.Error != "" {
			errMsg = commitsResp.Error
		}

		ui.PrintErrorCard("Historique Git Inaccessible", errMsg,
			"Assurez-vous que le dépôt Git contient au moins un commit",
			"Vous pouvez retourner au menu principal avec [R]",
		)
		waitForEnter(reader)
		return
	}

	commits := commitsResp.Commits

	// 2. Sélection interactive du commit de DÉPART
	fmt.Println(ui.Bold + "  Étape 1/2 : Sélection du point de départ" + ui.Reset)
	startCommit, cancelled, err := ui.SelectCommit(commits, "Sélection du commit de DÉPART", 0)
	if cancelled || err != nil {
		ui.PrintInfo("Opération annulée par l'utilisateur.")
		waitForEnter(reader)
		return
	}

	startTagBadge := ""
	if startCommit.Tag != "" {
		startTagBadge = fmt.Sprintf(" %s(%s)%s", ui.Magenta, startCommit.Tag, ui.Reset)
	}
	fmt.Printf("  %s✓ Point de départ sélectionné :%s %s[%s]%s%s %s\n\n",
		ui.Green+ui.Bold, ui.Reset, ui.Cyan+ui.Bold, startCommit.Sha, ui.Reset, startTagBadge, startCommit.Message)

	// 3. Sélection interactive du commit d'ARRIVÉE (pré-positionné sur le commit le plus récent / HEAD)
	fmt.Println(ui.Bold + "  Étape 2/2 : Sélection du point d'arrivée" + ui.Reset)
	arrivalCommit, cancelled, err := ui.SelectCommit(commits, "Sélection du commit d'ARRIVÉE", 0)
	if cancelled || err != nil {
		ui.PrintInfo("Opération annulée par l'utilisateur.")
		waitForEnter(reader)
		return
	}

	arrivalTagBadge := ""
	if arrivalCommit.Tag != "" {
		arrivalTagBadge = fmt.Sprintf(" %s(%s)%s", ui.Magenta, arrivalCommit.Tag, ui.Reset)
	}
	fmt.Printf("  %s✓ Point d'arrivée sélectionné :%s %s[%s]%s%s %s\n\n",
		ui.Green+ui.Bold, ui.Reset, ui.Cyan+ui.Bold, arrivalCommit.Sha, ui.Reset, arrivalTagBadge, arrivalCommit.Message)

	// 4. Génération des Release Notes par le LLM
	fromRef := startCommit.Sha
	toRef := arrivalCommit.Sha

	progress := ui.NewLiveProgress(fmt.Sprintf("Release Notes (%s ➔ %s)", fromRef, toRef))
	if cancellable, ok := client.(bridge.CancellableClient); ok {
		defer cancellable.ClearCancelContext()
	}
	notes, err, wasCancelled := generateReleaseNotesAsync(func() (*models.ReleaseNotesResponse, error) {
		if cancellable, ok := client.(bridge.CancellableClient); ok {
			cancellable.SetCancelContext(progress.Context(), progress.Cancel)
		}
		return client.GetReleaseNotesWithProgress(fromRef, toRef, progress.Update)
	}, progress)
	wasCancelled = wasCancelled || errors.Is(err, bridge.ErrCancelled) || (notes != nil && notes.Cancelled)

	if wasCancelled {
		ui.PrintWarning("Génération annulée : aucune release note n'a été générée.")
		return
	}

	isError := (err != nil) || (notes != nil && (!notes.Success || notes.Markdown == ""))
	if isError {
		errMsg := "délai d'attente dépassé (timeout) ou aucune réponse du serveur LLM"
		if err != nil {
			errMsg = err.Error()
		} else if notes != nil && notes.Error != "" {
			errMsg = notes.Error
		}

		ui.PrintErrorCard("Erreur de Génération des Release Notes", errMsg,
			"Vérifiez que le serveur Ollama est démarré et accessible (menu [4] Configuration)",
			fmt.Sprintf("Vérifiez la validité de l'intervalle '%s ➔ %s'", fromRef, toRef),
			"Vous pouvez retourner au menu principal avec [R]",
		)
		if notes != nil && notes.Metrics != nil && (notes.Metrics.DurationMs > 0 || notes.Metrics.TotalTokens > 0) {
			ui.PrintInfo(fmt.Sprintf("Durée avant échec : %s  •  Tokens consommés : %d",
				ui.FormatDurationMs(notes.Metrics.DurationMs), notes.Metrics.TotalTokens))
		}

		if notes == nil {
			notes = &models.ReleaseNotesResponse{
				Success: false,
				Error:   errMsg,
				FromTag: fromRef,
				ToTag:   toRef,
			}
		}

		ui.NotifyError(fmt.Sprintf("Échec de la génération des release notes : %s", errMsg))
	} else {
		ui.NotifySuccess("Release notes générées avec succès !")
		fmt.Println()
		var lines []string
		for _, l := range strings.Split(notes.Markdown, "\n") {
			lines = append(lines, l)
		}
		ui.PrintCard(fmt.Sprintf("Release Notes (%s ➔ %s)", fromRef, toRef), lines, width, ui.Magenta)
		if notes.Metrics != nil {
			ui.PrintGenerationMetricsCard(notes.Metrics, width)
		}
		fmt.Println()
	}

	// 5. Options utilisateur (Sauvegarde / Retour)
	for {
		fmt.Println(ui.Bold + "  Options :" + ui.Reset)
		if !isError {
			fmt.Printf("    %s[S]%s Sauvegarder dans %s\n", ui.Green+ui.Bold, ui.Reset, ReleaseNotesFilePath(startCommit, arrivalCommit))
		}
		fmt.Printf("    %s[R]%s Retourner au menu principal\n\n", ui.Yellow+ui.Bold, ui.Reset)

		promptChoices := "S/R"
		if isError {
			promptChoices = "R"
		}
		prompt := fmt.Sprintf("  %s👉 Votre choix (%s) :%s ", ui.Bold+ui.Yellow, promptChoices, ui.Reset)
		choice, err := ReadChoice(reader, prompt)
		if err != nil {
			return
		}

		if choice == "S" {
			if isError || notes == nil || !notes.Success || notes.Markdown == "" {
				ui.PrintErrorCard("Sauvegarde Impossible", "Impossible d'enregistrer des Release Notes en erreur.",
					"Assurez-vous qu'une génération valide a été effectuée avant d'enregistrer",
				)
				continue
			}
			outPath := ReleaseNotesFilePath(startCommit, arrivalCommit)
			saveErr := client.SaveMarkdownFile(outPath, notes.Markdown)
			if saveErr != nil {
				ui.PrintErrorCard("Échec d'Enregistrement", fmt.Sprintf("Erreur lors de l'enregistrement de %s : %v", outPath, saveErr))
			} else {
				ui.PrintSuccess(fmt.Sprintf("Release notes enregistrées dans %s (à la racine du dépôt analysé).", outPath))
			}
			waitForEnter(reader)
			return
		} else if choice == "R" {
			return
		} else {
			if isError {
				ui.PrintWarning("Choix non reconnu, appuyez sur R pour retourner au menu principal.")
			} else {
				ui.PrintWarning("Choix non reconnu, veuillez choisir parmi S ou R.")
			}
		}
	}
}
