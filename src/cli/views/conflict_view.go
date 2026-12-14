package views

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// Nombre maximal de lignes affichées par bloc de code (ours / theirs / IA).
// Le fichier complet reste consultable et modifiable avec [E].
const maxConflictBlockLines = 25

// OpenEditor ouvre le fichier path dans l'éditeur de l'utilisateur et attend sa
// fermeture. C'est une variable pour que les tests puissent simuler l'édition.
var OpenEditor = openInEditor

// ShowConflictFlow orchestre l'écran de résolution des conflits : liste des
// fichiers, résolution fichier par fichier, puis fin ou annulation de l'opération.
// Rien n'est écrit dans le dépôt sans confirmation explicite de l'utilisateur.
func ShowConflictFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus) {
	for {
		ui.ClearTerminal()
		ui.PrintBanner(status)
		fmt.Println(ui.Bold + ui.Cyan + "⚔️  Résolution des conflits" + ui.Reset)
		fmt.Println(ui.Dim + "Proposition de résolution par le LLM, relue et validée fichier par fichier." + ui.Reset)
		fmt.Println()

		spinner := ui.NewSpinner("Recherche des fichiers en conflit...")
		spinner.Start()
		list, err := client.ListConflicts()
		spinner.Stop("")
		if err != nil || list == nil {
			msg := "réponse vide du backend"
			if err != nil {
				msg = err.Error()
			}
			ui.PrintErrorCard("Conflits Inaccessibles", fmt.Sprintf("Impossible de lister les conflits : %s", msg),
				"Vérifiez que le répertoire cible est un dépôt Git valide.")
			waitForEnter(reader)
			return
		}
		if !list.InProgress && len(list.Conflicts) == 0 {
			ui.PrintInfo("Aucun merge, rebase, cherry-pick ou revert en cours : il n'y a rien à résoudre.")
			waitForEnter(reader)
			return
		}

		printConflictList(list)
		isRebase := list.Operation == "rebase"
		canFinish := len(list.Conflicts) == 0 && !isRebase
		canContinue := len(list.Conflicts) == 0 && isRebase

		var items []ui.MenuItem
		for i, f := range list.Conflicts {
			items = append(items, ui.MenuItem{
				Key:    strconv.Itoa(i + 1),
				Label:  "📄 " + f.Path,
				Detail: conflictSummary(f),
				Color:  ui.Yellow,
			})
		}
		if canFinish {
			items = append(items, ui.MenuItem{Key: "F", Label: fmt.Sprintf("✅ Terminer %s (créer le commit)", operationLabel(list.Operation)),
				Detail: "Crée le commit qui clôt l'opération, après confirmation.", Color: ui.Green})
		}
		if canContinue {
			items = append(items, ui.MenuItem{Key: "C", Label: "▶️  Continuer le rebase (git rebase --continue)",
				Detail: "Rejoue le commit suivant, après confirmation ; ses éventuels conflits s'afficheront ici.", Color: ui.Green})
		}
		items = append(items,
			ui.MenuItem{Key: "X", Label: fmt.Sprintf("🛑 Annuler %s (revenir à l'état d'avant)", operationLabel(list.Operation)),
				Detail: "Les résolutions déjà faites seront perdues, après confirmation.", Color: ui.Red},
			ui.MenuItem{Key: "R", Label: "🚪 Retour au menu principal", Detail: "Rien n'est modifié.", Color: ui.Cyan},
		)

		choice, err := ui.SelectMenuItem(reader, "Fichiers et actions", items, 0, "R")
		if err != nil {
			return
		}

		if n, errNum := strconv.Atoi(choice); errNum == nil {
			showConflictFile(reader, client, list.Conflicts[n-1], list.Operation)
			continue
		}

		switch choice {
		case "F":
			if finishOperation(reader, client, list) {
				return
			}
		case "C":
			if continueRebase(reader, client) {
				return
			}
		case "X":
			if abortOperation(reader, client, list.Operation) {
				return
			}
		case "R":
			return
		}
	}
}

// printConflictList affiche l'opération en cours et le résumé de ses fichiers en conflit.
func printConflictList(list *models.ConflictListResponse) {
	width := 72
	lines := []string{"",
		fmt.Sprintf("  Opération en cours : %s%s%s", ui.Bold+ui.Yellow, list.Operation, ui.Reset),
		fmt.Sprintf("  Fichiers en conflit : %s%d%s", ui.Bold, len(list.Conflicts), ui.Reset),
		""}
	if len(list.Conflicts) == 0 {
		lines = append(lines, fmt.Sprintf("  %s✔ Tous les conflits sont résolus.%s", ui.Green+ui.Bold, ui.Reset), "")
	}
	for _, f := range list.Conflicts {
		lines = append(lines, fmt.Sprintf("  📄 %s%s%s", ui.Bold, f.Path, ui.Reset))
		lines = append(lines, fmt.Sprintf("     %s%s%s", ui.Dim, conflictSummary(f), ui.Reset))
	}
	if len(list.Conflicts) > 0 {
		lines = append(lines, "")
	}
	ui.PrintCard("Conflits Git", lines, width, ui.Magenta)
	if list.Operation == "rebase" {
		ui.PrintWarning("Pendant un rebase, Git inverse « ma version » et « la version entrante » : seule la proposition de l'IA est disponible ici. Une fois les conflits résolus, [C] poursuit le rebase (git rebase --continue).")
	}
	fmt.Println()
}

// conflictSummary décrit en une ligne le type de conflit et la résolution possible.
func conflictSummary(f models.ConflictFile) string {
	kind := conflictTypeLabel(f.ConflictType)
	switch {
	case f.ResolutionSupported:
		return fmt.Sprintf("%s · %d section(s) · proposition IA disponible", kind, f.SectionCount)
	case f.IsBinary:
		return fmt.Sprintf("%s · fichier binaire : garder une des deux versions", kind)
	default:
		reason := f.Reason
		if reason == "" {
			reason = "résolution assistée non disponible"
		}
		return fmt.Sprintf("%s · %s : garder une des deux versions", kind, reason)
	}
}

func conflictTypeLabel(conflictType string) string {
	switch conflictType {
	case "both_modified":
		return "modifié des deux côtés"
	case "both_added":
		return "ajouté des deux côtés"
	case "deleted_by_us":
		return "supprimé de votre côté, modifié en entrée"
	case "deleted_by_them":
		return "modifié de votre côté, supprimé en entrée"
	case "added_by_us":
		return "ajouté de votre côté"
	case "added_by_them":
		return "ajouté en entrée"
	case "both_deleted":
		return "supprimé des deux côtés"
	default:
		if conflictType == "" {
			return "conflit"
		}
		return conflictType
	}
}

func operationLabel(operation string) string {
	switch operation {
	case "merge":
		return "le merge"
	case "rebase":
		return "le rebase"
	case "cherry-pick":
		return "le cherry-pick"
	case "revert":
		return "le revert"
	default:
		return "l'opération"
	}
}

// showConflictFile affiche les choix de résolution d'un fichier. Revient à la
// liste dès que le fichier est résolu ou sur [R].
func showConflictFile(reader *bufio.Reader, client bridge.BackendClient, file models.ConflictFile, operation string) {
	canTakeSide := operation != "rebase"
	fmt.Println()
	ui.PrintCard("Fichier en conflit", []string{
		"",
		fmt.Sprintf("  📄 %s%s%s", ui.Bold, file.Path, ui.Reset),
		fmt.Sprintf("  %s%s%s", ui.Dim, conflictSummary(file), ui.Reset),
		"",
	}, 72, ui.Magenta)
	fmt.Println()

	if !file.ResolutionSupported && !canTakeSide {
		ui.PrintWarning("Ce fichier ne peut pas être résolu ici pendant un rebase : résolvez-le dans votre éditeur, puis « git add ».")
		waitForEnter(reader)
		return
	}

	for {
		var items []ui.MenuItem
		if file.ResolutionSupported {
			items = append(items, ui.MenuItem{Key: "I", Label: "🤖 Demander une proposition de résolution à l'IA",
				Detail: "La proposition est affichée pour relecture : rien n'est écrit sans votre validation.", Color: ui.Green})
		}
		if canTakeSide {
			items = append(items, takeSideItems(file)...)
		}
		items = append(items, ui.MenuItem{Key: "R", Label: "↩️  Retour à la liste", Detail: "Rien n'est modifié.", Color: ui.Cyan})

		choice, err := ui.SelectMenuItem(reader, "Résoudre "+file.Path, items, 0, "R")
		if err != nil {
			return
		}
		switch choice {
		case "I":
			proposal := requestProposal(client, file)
			if proposal != nil && reviewProposal(reader, client, file, proposal, canTakeSide) {
				return
			}
		case "O", "T":
			if takeSide(reader, client, file, choice) {
				return
			}
		case "R":
			return
		}
	}
}

// takeSideItems renvoie les entrées « garder ma version » / « garder la version entrante ».
func takeSideItems(file models.ConflictFile) []ui.MenuItem {
	ours := "⬅️  Garder ma version"
	theirs := "➡️  Garder la version entrante"
	if file.ConflictType == "deleted_by_us" {
		ours = "⬅️  Garder ma version (supprimer le fichier)"
	}
	if file.ConflictType == "deleted_by_them" {
		theirs = "➡️  Garder la version entrante (supprimer le fichier)"
	}
	return []ui.MenuItem{
		{Key: "O", Label: ours, Detail: "Remplace tout le fichier par votre version, après confirmation.", Color: ui.Yellow},
		{Key: "T", Label: theirs, Detail: "Remplace tout le fichier par la version entrante, après confirmation.", Color: ui.Magenta},
	}
}

// conflictAsyncResult transporte le résultat d'une proposition en tâche de fond.
type conflictAsyncResult struct {
	proposal *models.ConflictResolution
	err      error
}

// resolveConflictAsync lance l'inférence dans une goroutine tout en laissant
// le panneau de progression animé et annulable (issue #83).
func resolveConflictAsync(client bridge.BackendClient, run func() (*models.ConflictResolution, error), progress *ui.LiveProgress) (*models.ConflictResolution, error, bool) {
	progress.Start()
	resultCh := make(chan conflictAsyncResult, 1)
	go func() {
		proposal, err := run()
		resultCh <- conflictAsyncResult{proposal: proposal, err: err}
	}()

	var result conflictAsyncResult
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

// requestProposal interroge l'IA en affichant la progression en temps réel
// (tokens, durée), comme pour un commit. Renvoie nil après avoir affiché l'erreur.
func requestProposal(client bridge.BackendClient, file models.ConflictFile) *models.ConflictResolution {
	progress := ui.NewLiveProgress(fmt.Sprintf("Résolution de %s (%d section(s))", file.Path, file.SectionCount))
	proposal, err, cancelled := resolveConflictAsync(client, func() (*models.ConflictResolution, error) {
		return client.ResolveConflictWithProgress(file.Path, progress.Update)
	}, progress)
	cancelled = cancelled || errors.Is(err, bridge.ErrGenerationCanceled)

	if cancelled {
		ui.PrintWarning("Génération annulée : le fichier reste en conflit.")
		return nil
	}

	if err != nil || proposal == nil || !proposal.Success {
		msg := "aucune réponse du backend"
		if err != nil {
			msg = err.Error()
		} else if proposal != nil && proposal.Error != "" {
			msg = proposal.Error
		}
		ui.PrintErrorCard("Proposition IA Indisponible", msg,
			"Vérifiez que le serveur Ollama est démarré et accessible (menu [5] Configuration)",
			"Vous pouvez aussi garder une des deux versions [O] / [T]",
		)
		if proposal != nil && proposal.Metrics != nil && (proposal.Metrics.DurationMs > 0 || proposal.Metrics.TotalTokens > 0) {
			ui.PrintInfo(fmt.Sprintf("Durée avant échec : %s  •  Tokens consommés : %d",
				ui.FormatDurationMs(proposal.Metrics.DurationMs), proposal.Metrics.TotalTokens))
		}
		ui.NotifyError(fmt.Sprintf("Échec de la proposition de résolution : %s", msg))
		return nil
	}
	if proposal.Metrics != nil {
		ui.PrintGenerationMetricsCard(proposal.Metrics, 72)
	}
	ui.NotifySuccess("Proposition de résolution prête : relisez-la avant de l'appliquer.")
	return proposal
}

// reviewProposal affiche la proposition section par section et laisse
// l'utilisateur l'appliquer, la modifier ou la refuser. Renvoie true si le
// fichier a été résolu.
func reviewProposal(reader *bufio.Reader, client bridge.BackendClient, file models.ConflictFile, proposal *models.ConflictResolution, canTakeSide bool) bool {
	printProposal(proposal)
	content := proposal.ResolvedFullContent
	edited := false

	for {
		label := "✅ Appliquer la proposition de l'IA"
		if edited {
			label = "✅ Appliquer votre version modifiée"
		}
		items := []ui.MenuItem{
			{Key: "V", Label: label, Detail: "Écrit le fichier et le marque comme résolu, après confirmation.", Color: ui.Green},
			{Key: "E", Label: "✏️  Modifier le fichier complet dans un éditeur",
				Detail: "Éditeur : " + strings.Join(EditorCommand(), " ") + " (GIT_EDITOR, VISUAL ou EDITOR).", Color: ui.Cyan},
		}
		if canTakeSide {
			items = append(items, takeSideItems(file)...)
		}
		items = append(items, ui.MenuItem{Key: "R", Label: "❌ Refuser et revenir", Detail: "Rien n'est modifié : le fichier reste en conflit.", Color: ui.Red})

		choice, err := ui.SelectMenuItem(reader, "Proposition pour "+file.Path, items, 0, "R")
		if err != nil {
			return false
		}
		switch choice {
		case "V":
			if hasConflictMarkers(content) {
				ui.PrintErrorCard("Marqueurs de Conflit Restants", "Le contenu contient encore des lignes <<<<<<< ou >>>>>>>.",
					"Modifiez-le avec [E] pour les retirer.")
				continue
			}
			if !confirm(reader, fmt.Sprintf("Écrire cette résolution dans %s et le marquer comme résolu ?", file.Path)) {
				ui.PrintInfo("Rien n'a été écrit.")
				continue
			}
			res, errApply := client.ApplyConflict(file.Path, content)
			if errApply = actionFailure(res, errApply); errApply != nil {
				ui.PrintErrorCard("Échec de la Résolution", fmt.Sprintf("Impossible d'appliquer la résolution : %v", errApply))
				continue
			}
			ui.PrintSuccess(res.Message)
			waitForEnter(reader)
			return true
		case "E":
			newContent, errEdit := editContent(reader, file.Path, content)
			if errEdit != nil {
				ui.PrintErrorCard("Éditeur Indisponible", fmt.Sprintf("Impossible d'ouvrir l'éditeur : %v", errEdit),
					"Définissez la variable d'environnement EDITOR (ex : EDITOR=nano, ou EDITOR=\"code --wait\")")
				continue
			}
			if newContent == content {
				ui.PrintInfo("Aucune modification : la proposition est inchangée.")
				continue
			}
			content = newContent
			edited = true
			ui.PrintSuccess(fmt.Sprintf("Version modifiée prise en compte (%d ligne(s)). Validez-la avec [V].", countLines(content)))
			if hasConflictMarkers(content) {
				ui.PrintWarning("Le contenu contient encore des marqueurs de conflit : il sera refusé tant qu'ils restent.")
			}
		case "O", "T":
			if takeSide(reader, client, file, choice) {
				return true
			}
		case "R":
			ui.PrintInfo("Proposition refusée : le fichier reste en conflit.")
			return false
		}
	}
}

// printProposal affiche chaque section : les deux versions, la proposition et son explication.
func printProposal(proposal *models.ConflictResolution) {
	total := len(proposal.Sections)
	for i, s := range proposal.Sections {
		fmt.Println()
		fmt.Printf("  %s── Section %d/%d (lignes %d à %d) ──%s\n", ui.Bold+ui.Cyan, i+1, total, s.StartLine, s.EndLine, ui.Reset)
		printCodeBlock("Ma version", s.Ours, ui.Yellow)
		printCodeBlock("Version entrante", s.Theirs, ui.Magenta)
		printCodeBlock("Proposition de l'IA", s.ResolvedCode, ui.Green)
		if strings.TrimSpace(s.Explanation) != "" {
			fmt.Printf("  %s💡 %s%s\n", ui.Dim, strings.TrimSpace(s.Explanation), ui.Reset)
		}
	}
	fmt.Println()
}

func printCodeBlock(title, code, color string) {
	fmt.Printf("  %s%s :%s\n", color+ui.Bold, title, ui.Reset)
	code = strings.TrimRight(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	if code == "" {
		fmt.Printf("    %s│%s %s(vide)%s\n", color, ui.Reset, ui.Dim, ui.Reset)
		return
	}
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		if i == maxConflictBlockLines {
			fmt.Printf("    %s│%s %s… %d ligne(s) de plus, visibles avec [E]%s\n", color, ui.Reset, ui.Dim, len(lines)-i, ui.Reset)
			break
		}
		fmt.Printf("    %s│%s %s\n", color, ui.Reset, line)
	}
}

// takeSide garde une version entière après confirmation. Renvoie true si le fichier est résolu.
func takeSide(reader *bufio.Reader, client bridge.BackendClient, file models.ConflictFile, choice string) bool {
	side, lost := "ours", "les modifications entrantes"
	if choice == "T" {
		side, lost = "theirs", "vos modifications"
	}
	question := fmt.Sprintf("Garder %s de %s ? %s de ce fichier seront perdues.",
		map[string]string{"ours": "votre version", "theirs": "la version entrante"}[side], file.Path, capitalize(lost))
	if !confirm(reader, question) {
		ui.PrintInfo("Rien n'a été modifié.")
		return false
	}
	res, err := client.TakeSide(file.Path, side)
	if err = actionFailure(res, err); err != nil {
		ui.PrintErrorCard("Échec de la Résolution", fmt.Sprintf("Impossible de garder cette version : %v", err))
		return false
	}
	ui.PrintSuccess(res.Message)
	waitForEnter(reader)
	return true
}

// finishOperation crée le commit qui termine le merge / cherry-pick / revert.
// Renvoie true si l'opération est terminée.
func finishOperation(reader *bufio.Reader, client bridge.BackendClient, list *models.ConflictListResponse) bool {
	defaultMsg := strings.TrimSpace(list.MergeMessage)
	if defaultMsg == "" {
		defaultMsg = fmt.Sprintf("chore: résolution des conflits (%s)", list.Operation)
	}
	fmt.Printf("\n  %sMessage du commit%s [%s] : ", ui.Bold, ui.Reset, defaultMsg)
	input, _ := reader.ReadString('\n')
	message := strings.TrimSpace(input)
	if message == "" {
		message = defaultMsg
	}
	if !confirm(reader, fmt.Sprintf("Créer le commit « %s » qui termine %s ?", message, operationLabel(list.Operation))) {
		ui.PrintInfo("Aucun commit n'a été créé.")
		waitForEnter(reader)
		return false
	}

	spinner := ui.NewSpinner("Création du commit...")
	spinner.Start()
	res, err := client.ApplyCommit(message)
	spinner.Stop("")
	if err = actionFailure(res, err); err != nil {
		ui.PrintErrorCard("Échec du Commit", fmt.Sprintf("Impossible de terminer %s : %v", operationLabel(list.Operation), err))
		waitForEnter(reader)
		return false
	}
	ui.PrintSuccess(fmt.Sprintf("%s terminé ! [SHA: %s%s%s]", capitalize(operationLabel(list.Operation)), ui.Bold+ui.Green, res.Sha, ui.Reset))
	ui.NotifySuccess(fmt.Sprintf("%s terminé.", capitalize(operationLabel(list.Operation))))
	waitForEnter(reader)
	return true
}

// continueRebase poursuit le rebase après confirmation. Renvoie true s'il est
// terminé ; false s'il est refusé ou si l'étape suivante est à son tour en
// conflit (l'écran des conflits affiche alors les nouveaux fichiers).
func continueRebase(reader *bufio.Reader, client bridge.BackendClient) bool {
	if !confirm(reader, "Poursuivre le rebase avec le commit suivant ?") {
		ui.PrintInfo("Le rebase reste en pause.")
		waitForEnter(reader)
		return false
	}
	spinner := ui.NewSpinner("Poursuite du rebase...")
	spinner.Start()
	res, err := client.ContinueRebase()
	spinner.Stop("")
	if err != nil || res == nil {
		msg := "réponse vide du backend"
		if err != nil {
			msg = err.Error()
		}
		ui.PrintErrorCard("Échec du Rebase", fmt.Sprintf("Impossible de poursuivre le rebase : %s", msg))
		waitForEnter(reader)
		return false
	}
	if res.Status == "conflicts" {
		ui.PrintWarning(res.Message)
		waitForEnter(reader)
		return false
	}
	ui.PrintSuccess(fmt.Sprintf("Rebase terminé ! [SHA: %s%s%s]", ui.Bold+ui.Green, res.Sha, ui.Reset))
	ui.NotifySuccess("Rebase terminé.")
	waitForEnter(reader)
	return true
}

// abortOperation annule l'opération en cours après confirmation. Renvoie true si elle est annulée.
func abortOperation(reader *bufio.Reader, client bridge.BackendClient, operation string) bool {
	question := fmt.Sprintf("Annuler %s ? Les résolutions déjà faites seront perdues et le dépôt reviendra à l'état d'avant.", operationLabel(operation))
	if !confirm(reader, question) {
		ui.PrintInfo("Rien n'a été annulé.")
		waitForEnter(reader)
		return false
	}
	res, err := client.AbortOperation()
	if err = actionFailure(res, err); err != nil {
		ui.PrintErrorCard("Échec de l'Annulation", fmt.Sprintf("Impossible d'annuler %s : %v", operationLabel(operation), err))
		waitForEnter(reader)
		return false
	}
	ui.PrintSuccess(res.Message)
	waitForEnter(reader)
	return true
}

// actionFailure ramène un refus métier du backend (res == nil ou
// res.Success == false, sans erreur Go) à une erreur : une action d'écriture
// n'est jamais annoncée comme réussie sur la seule absence d'erreur Go.
func actionFailure(res *models.ActionResult, err error) error {
	if err != nil {
		return err
	}
	if res == nil || !res.Success {
		return fmt.Errorf("%s", actionError(res))
	}
	return nil
}

// confirm pose une question fermée. Seul « o » / « oui » vaut accord : par
// défaut (Entrée, autre saisie, fin d'entrée), rien n'est modifié.
func confirm(reader *bufio.Reader, question string) bool {
	fmt.Printf("  %s👉 %s [o/N] :%s ", ui.Bold+ui.Yellow, question, ui.Reset)
	ans, err := reader.ReadString('\n')
	if err != nil && ans == "" {
		return false
	}
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "o" || ans == "oui"
}

// editContent ouvre content dans l'éditeur de l'utilisateur (fichier temporaire
// avec l'extension d'origine, pour la coloration) et renvoie le texte enregistré.
func editContent(reader *bufio.Reader, filePath, content string) (string, error) {
	tmp, err := os.CreateTemp("", "gitelligence-conflict-*"+filepath.Ext(filePath))
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	ui.PrintInfo(fmt.Sprintf("Ouverture de %s dans l'éditeur (%s). Enregistrez puis fermez-le pour revenir ici.",
		filepath.Base(filePath), strings.Join(EditorCommand(), " ")))
	if err := OpenEditor(tmpPath); err != nil {
		return "", err
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}
	// Un éditeur graphique lancé sans option d'attente (ex : « code » sans
	// --wait) rend la main tout de suite : on laisse le temps d'enregistrer.
	if string(data) == content {
		fmt.Printf("  %sAucune modification détectée. Si l'éditeur est encore ouvert, enregistrez puis appuyez sur Entrée :%s ", ui.Dim, ui.Reset)
		_, _ = reader.ReadString('\n')
		if data, err = os.ReadFile(tmpPath); err != nil {
			return "", err
		}
	}
	return string(data), nil
}

// EditorCommand renvoie la commande de l'éditeur, dans l'ordre de priorité de
// Git : GIT_EDITOR, VISUAL, EDITOR, puis notepad sous Windows et nano (ou vi) ailleurs.
func EditorCommand() []string {
	for _, name := range []string{"GIT_EDITOR", "VISUAL", "EDITOR"} {
		if parts := SplitCommandLine(os.Getenv(name)); len(parts) > 0 {
			return parts
		}
	}
	if runtime.GOOS == "windows" {
		return []string{"notepad"}
	}
	if _, err := exec.LookPath("nano"); err == nil {
		return []string{"nano"}
	}
	return []string{"vi"}
}

// SplitCommandLine découpe une commande en arguments en respectant les
// guillemets, pour accepter par exemple EDITOR="C:\Program Files\...\code.exe" --wait.
func SplitCommandLine(cmdline string) []string {
	var parts []string
	var current strings.Builder
	inQuotes := false
	hasToken := false
	for _, r := range cmdline {
		switch {
		case r == '"':
			inQuotes = !inQuotes
			hasToken = true
		case (r == ' ' || r == '\t') && !inQuotes:
			if hasToken {
				parts = append(parts, current.String())
				current.Reset()
				hasToken = false
			}
		default:
			current.WriteRune(r)
			hasToken = true
		}
	}
	if hasToken {
		parts = append(parts, current.String())
	}
	return parts
}

func openInEditor(path string) error {
	command := EditorCommand()
	cmd := exec.Command(command[0], append(command[1:], path)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// conflictMarkerLine reprend la règle du backend (git_wrapper._CONFLICT_MARKER_LINE) :
// seules les lignes <<<<<<< et >>>>>>> comptent. Une ligne "=======" est légitime
// ailleurs (titre Markdown souligné, par exemple) et ne doit pas bloquer.
var conflictMarkerLine = regexp.MustCompile(`(?m)^(<<<<<<<|>>>>>>>)(\s|$)`)

// hasConflictMarkers détecte un marqueur de conflit Git restant.
func hasConflictMarkers(content string) bool {
	return conflictMarkerLine.MatchString(content)
}

func countLines(content string) int {
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return 0
	}
	return strings.Count(content, "\n") + 1
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// actionError extrait le message d'erreur d'un ActionResult en échec.
func actionError(res *models.ActionResult) string {
	if res != nil && res.Error != "" {
		return res.Error
	}
	if res != nil && res.Message != "" {
		return res.Message
	}
	return "le backend a refusé l'opération sans préciser la raison"
}
