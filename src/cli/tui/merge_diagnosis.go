package tui

import (
	"errors"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type mergeFixAction struct {
	id    string
	label string
	desc  string
}

type mergeDiagnosis struct {
	title    string
	cause    string
	solution string
	actions  []mergeFixAction
}

// diagnoseMergeIssue analyse un message d'erreur ou de blocage Git et retourne
// une explication claire en français ainsi que les actions proposées à l'utilisateur.
func diagnoseMergeIssue(raw string) mergeDiagnosis {
	low := strings.ToLower(raw)

	switch {
	case strings.Contains(low, "would be overwritten by merge") && strings.Contains(low, "untracked"):
		return mergeDiagnosis{
			title:    "Fichiers non suivis en conflit",
			cause:    "Un fichier local non suivi par Git (untracked) porte le même chemin qu'un fichier ajouté dans la branche à merger.",
			solution: "Sauvegardez le fichier avec « git stash -u », ou commitez-le avant de relancer.",
			actions: []mergeFixAction{
				{id: "stash_u", label: "Sauvegarder (git stash -u)", desc: "Met de côté les fichiers non suivis et relance l'analyse."},
				{id: "commit", label: "Commiter les modifications", desc: "Bascule vers le studio Commit IA."},
			},
		}

	case strings.Contains(low, "would be overwritten by merge") ||
		strings.Contains(low, "local changes") ||
		strings.Contains(low, "modifications locales") ||
		strings.Contains(low, "non commitées") ||
		strings.Contains(low, "working tree"):
		return mergeDiagnosis{
			title:    "Modifications locales non commitées",
			cause:    "Des fichiers suivis (tracked) modifiés localement seraient écrasés par les changements entrants.",
			solution: "Mettez de côté avec « git stash », commitez avec « git commit », ou restaurez les fichiers.",
			actions: []mergeFixAction{
				{id: "commit", label: "Commiter les modifications", desc: "Bascule directement vers le studio Commit IA."},
				{id: "stash", label: "Mettre de côté (git stash)", desc: "Sauvegarde temporairement vos modifications locales."},
				{id: "restore", label: "Annuler les modifications (git restore .)", desc: "Restaure l'état propre du dépôt (irréversible)."},
			},
		}

	case strings.Contains(low, "conflict"):
		return mergeDiagnosis{
			title:    "Conflits de fusion",
			cause:    "Les deux branches ont modifié les mêmes lignes d'un fichier, ou l'une a supprimé/renommé un fichier modifié par l'autre.",
			solution: "Résolvez les conflits dans le studio Conflits Git ou annulez l'opération.",
			actions: []mergeFixAction{
				{id: "conflicts", label: "Résoudre les conflits (IA)", desc: "Ouvre le studio Conflits Git."},
				{id: "abort", label: "Annuler l'opération (abort)", desc: "Revient à l'état précédent."},
			},
		}

	case strings.Contains(low, "unrelated histories"):
		return mergeDiagnosis{
			title:    "Historiques sans ancêtre commun",
			cause:    "Les deux branches proviennent de deux historiques distincts sans aucun commit parent en commun.",
			solution: "Autorisez explicitement la fusion avec « --allow-unrelated-histories ».",
			actions: []mergeFixAction{
				{id: "unrelated", label: "Fusionner (--allow-unrelated-histories)", desc: "Lance git merge avec l'option --allow-unrelated-histories."},
			},
		}

	case strings.Contains(low, "not possible to fast-forward") || strings.Contains(low, "fast-forward"):
		return mergeDiagnosis{
			title:    "Fast-forward impossible",
			cause:    "L'option --ff-only (ou merge.ff=only) est active alors que les deux branches ont divergé.",
			solution: "Créez un commit de merge (--no-ff) ou réalignez l'historique via rebase.",
			actions: []mergeFixAction{
				{id: "merge_noff", label: "Créer un commit de merge (--no-ff)", desc: "Relance l'intégration avec la stratégie merge --no-ff."},
				{id: "rebase", label: "Rebaser la branche", desc: "Relance l'intégration avec la stratégie rebase."},
			},
		}

	case strings.Contains(low, "merge_head exists") ||
		strings.Contains(low, "not concluded your merge") ||
		strings.Contains(low, "opération") && strings.Contains(low, "en cours"):
		return mergeDiagnosis{
			title:    "Opération précédente inachevée",
			cause:    "Un merge, un rebase ou un cherry-pick précédent a été interrompu et n'a jamais été finalisé ni annulé.",
			solution: "Terminez l'opération en cours dans Conflits Git ou annulez-la.",
			actions: []mergeFixAction{
				{id: "conflicts", label: "Terminer dans Conflits Git", desc: "Ouvre le studio Conflits Git."},
				{id: "abort", label: "Annuler l'opération (abort)", desc: "Annule le merge/rebase en cours."},
			},
		}

	case strings.Contains(low, "not something we can merge") || strings.Contains(low, "introuvable"):
		return mergeDiagnosis{
			title:    "Référence ou branche introuvable",
			cause:    "Nom de branche erroné, branche inexistante en local ou pas encore récupérée depuis le dépôt distant.",
			solution: "Mettez à jour les références distantes avec « git fetch --all ».",
			actions: []mergeFixAction{
				{id: "fetch", label: "Actualiser les branches (git fetch --all)", desc: "Récupère les références distantes et recharge la liste."},
			},
		}

	case strings.Contains(low, "gpg failed") || strings.Contains(low, "verify-signatures"):
		return mergeDiagnosis{
			title:    "Échec de signature GPG / SSH",
			cause:    "L'agent GPG/SSH est verrouillé ou expiré pour signer le commit de merge, ou la vérification des signatures échoue.",
			solution: "Déverrouillez votre agent GPG/SSH, vérifiez « git config user.signingkey », puis réessayez.",
		}

	case strings.Contains(low, "pre-merge-commit") || strings.Contains(low, "commit-msg") || strings.Contains(low, "hook"):
		return mergeDiagnosis{
			title:    "Hook Git en échec",
			cause:    "Un script local (Husky, linter, Commitlint) renvoie une erreur et bloque la création du commit de merge.",
			solution: "Corrigez l'erreur remontée par le hook, ou contournez ponctuellement avec « git merge --no-verify ».",
		}

	case strings.Contains(low, "must be run in a work tree") || strings.Contains(low, "bare"):
		return mergeDiagnosis{
			title:    "Dépôt nu (bare repository)",
			cause:    "Exécution de git merge dans un dépôt sans répertoire de travail.",
			solution: "Clonez le dépôt dans un répertoire standard, effectuez le merge localement, puis poussez.",
		}

	case strings.Contains(low, "merging is blocked"):
		return mergeDiagnosis{
			title:    "Blocage sur forge (GitHub / GitLab)",
			cause:    "Règles de protection de branche : pipelines CI rouges, approbations manquantes, discussions non résolues ou branche en retard.",
			solution: "Corrigez la CI, obtenez les reviews requises, clorez les discussions et mettez à jour la branche source.",
		}

	default:
		return mergeDiagnosis{
			title:    "Intégration refusée",
			cause:    raw,
			solution: "Vérifiez l'état du dépôt et réessayez.",
		}
	}
}

func runMergeQuickFixCmd(repoPath, action, target string) tea.Cmd {
	return func() tea.Msg {
		var args []string
		switch action {
		case "stash":
			args = []string{"stash"}
		case "stash_u":
			args = []string{"stash", "-u"}
		case "restore":
			args = []string{"restore", "."}
		case "unrelated":
			args = []string{"merge", target, "--allow-unrelated-histories"}
		case "fetch":
			args = []string{"fetch", "--all"}
		default:
			return mergeQuickFixDoneMsg{action: action}
		}

		if strings.TrimSpace(repoPath) == "" {
			return mergeQuickFixDoneMsg{
				action: action,
				err:    errors.New("chemin du dépôt Git non défini"),
			}
		}

		cmd := exec.Command("git", args...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		return mergeQuickFixDoneMsg{
			action: action,
			output: strings.TrimSpace(string(out)),
			err:    err,
		}
	}
}
