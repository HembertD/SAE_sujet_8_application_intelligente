package views

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ModelSource indique d'où vient le modèle configuré au démarrage.
type ModelSource int

const (
	// ModelFromDefault : ni --model ni OLLAMA_MODEL dans le .env (défaut gemma4:26b).
	ModelFromDefault ModelSource = iota
	// ModelFromEnvFile : OLLAMA_MODEL défini dans le .env.
	ModelFromEnvFile
	// ModelFromFlag : modèle imposé pour la session par --model.
	ModelFromFlag
)

// RecommendedModels sont proposés quand le serveur Ollama n'a aucun modèle installé.
var RecommendedModels = []string{"gemma4:26b", "gemma4:12b"}

// CheckModelAtStartup vérifie, une seule fois au lancement, que le modèle
// configuré est installé sur le serveur Ollama. S'il ne l'est pas (ou si aucun
// modèle n'est configuré), la liste des modèles du serveur est proposée.
//
// Renvoie false si l'utilisateur choisit de quitter l'application.
// Sans effet en mode mock (interface ou IA) : aucun serveur réel n'est interrogé.
func CheckModelAtStartup(reader *bufio.Reader, client bridge.BackendClient, source ModelSource) bool {
	cfg, err := client.GetConfig()
	if err != nil || cfg == nil || client.IsMock() || cfg.MockAI {
		return true
	}
	current := bridge.ActiveModel(cfg)
	provider := bridge.ActiveProvider(cfg)
	providerLabel := bridge.ProviderDisplayName(provider)

	spinner := ui.NewSpinner(fmt.Sprintf("Récupération des modèles disponibles (%s)...", providerLabel))
	spinner.Start()
	ping, pingErr := client.PingOllama()
	spinner.Stop("")

	if pingErr != nil || ping == nil || !ping.Reachable {
		if provider == "ollama" {
			ui.PrintWarning(fmt.Sprintf("Serveur Ollama injoignable (%s) : impossible de vérifier que le modèle %s est installé.", pingErrorDetail(ping, pingErr), current))
		} else {
			ui.PrintWarning(fmt.Sprintf("Fournisseur %s injoignable (%s) : impossible de vérifier que le modèle %s est disponible.", providerLabel, pingErrorDetail(ping, pingErr), current))
		}
		return true
	}

	if len(ping.InstalledModels) == 0 {
		printNoModelInstalled(bridge.EffectiveOllamaBaseURL(cfg))
		return true
	}

	if (source != ModelFromDefault || provider != "ollama") && findModel(ping.InstalledModels, current) != "" {
		ui.PrintSuccess(fmt.Sprintf("Modèle IA %s disponible (%s).", current, providerLabel))
		return true
	}

	switch source {
	case ModelFromFlag:
		ui.PrintErrorCard("Modèle Indisponible",
			fmt.Sprintf("Le modèle '%s' demandé avec --model n'est pas installé sur le serveur Ollama.", current),
			"Choisissez un des modèles installés ci-dessous.")
	case ModelFromEnvFile:
		ui.PrintErrorCard("Modèle Indisponible",
			fmt.Sprintf("Le modèle '%s' (OLLAMA_MODEL du .env) n'est pas installé sur le serveur Ollama.", current),
			"Choisissez un des modèles installés ci-dessous.")
	default:
		ui.PrintInfo("Aucun modèle n'est configuré (ni --model, ni OLLAMA_MODEL dans le .env).")
	}

	chosen, ok := PromptModelChoice(reader, bridge.EffectiveOllamaBaseURL(cfg), ping.InstalledModels, current, "quitter")
	if !ok {
		return false
	}

	// Un modèle imposé par --model reste un choix de session : le .env n'est
	// jamais modifié sans que l'utilisateur l'ait demandé.
	if source == ModelFromFlag || !askYesNo(reader, fmt.Sprintf("Enregistrer %s comme modèle par défaut dans le .env ? (O/n) :", chosen), true) {
		bridge.SetSessionModel(chosen)
		ui.PrintSuccess(fmt.Sprintf("Modèle %s utilisé pour cette session (.env inchangé).", chosen))
		return true
	}

	saveModel(client, cfg, chosen)
	return true
}

// chooseModelFromServer est l'action [L] de l'écran Configuration : elle liste
// les modèles du fournisseur actif et enregistre le modèle choisi dans le .env.
func chooseModelFromServer(reader *bufio.Reader, client bridge.BackendClient, cfg *models.ConfigResponse) {
	provider := bridge.ActiveProvider(cfg)
	providerLabel := bridge.ProviderDisplayName(provider)
	baseURL := bridge.ActiveBaseURL(cfg)
	currentModel := bridge.ActiveModel(cfg)

	spinner := ui.NewSpinner(fmt.Sprintf("Récupération des modèles %s (%s)...", providerLabel, baseURL))
	spinner.Start()
	ping, pingErr := client.PingOllama()
	spinner.Stop("")

	if pingErr != nil || ping == nil || !ping.Reachable {
		ui.PrintErrorCard("Liste des Modèles Indisponible",
			fmt.Sprintf("Le fournisseur %s (%s) est injoignable.", providerLabel, baseURL),
			fmt.Sprintf("Détail technique : %s", pingErrorDetail(ping, pingErr)),
			"Vérifiez les paramètres avec [F] Fournisseur LLM ou [M] Modifier")
		waitForEnter(reader)
		return
	}
	if len(ping.InstalledModels) == 0 {
		printNoModelInstalled(baseURL)
		waitForEnter(reader)
		return
	}

	chosen, ok := PromptModelChoice(reader, baseURL, ping.InstalledModels, currentModel, "annuler")
	if !ok {
		return
	}
	modelUnchanged := chosen == currentModel && bridge.SessionModel() == ""
	if modelUnchanged {
		ui.PrintInfo(fmt.Sprintf("%s est déjà le modèle configuré.", chosen))
	} else {
		saveModel(client, cfg, chosen)
	}

	currentEffort := bridge.NormalizeReasoningEffort(cfg.LLMReasoningEffort)
	chosenEffort := promptReasoningEffort(reader, currentEffort)
	if chosenEffort != currentEffort {
		if errEffort := bridge.WriteReasoningEffortSetting("", chosenEffort); errEffort != nil {
			ui.PrintErrorCard("Sauvegarde Impossible", fmt.Sprintf("Impossible d'enregistrer l'effort / réflexion dans le .env : %v", errEffort))
		} else {
			cfg.LLMReasoningEffort = chosenEffort
			ui.PrintSuccess(fmt.Sprintf("Effort / Réflexion enregistré dans le .env : %s.", bridge.ReasoningEffortDisplayName(chosenEffort)))
		}
	} else if modelUnchanged {
		ui.PrintInfo("Aucune modification enregistrée.")
	}
	waitForEnter(reader)
}

// PromptModelChoice affiche les modèles installés et lit un choix par numéro
// ou par nom. "0" (ou la fin de l'entrée standard) renvoie ok=false.
func PromptModelChoice(reader *bufio.Reader, baseURL string, installed []string, current, zeroLabel string) (string, bool) {
	fmt.Printf("\n  %s🤖 Modèles IA disponibles sur %s :%s\n\n", ui.Bold, baseURL, ui.Reset)
	for i, m := range installed {
		marker := ""
		if m == current {
			marker = fmt.Sprintf("  %s(actuel)%s", ui.Dim, ui.Reset)
		}
		fmt.Printf("    %s[%d]%s %s%s\n", ui.Cyan+ui.Bold, i+1, ui.Reset, m, marker)
	}
	fmt.Println()

	for {
		fmt.Printf("  %s👉 Modèle à utiliser (numéro ou nom, 0 pour %s) :%s ", ui.Bold+ui.Yellow, zeroLabel, ui.Reset)
		input, err := reader.ReadString('\n')
		answer := strings.TrimSpace(input)
		if answer == "" && err != nil {
			return "", false
		}
		if answer == "0" {
			return "", false
		}
		if n, errConv := strconv.Atoi(answer); errConv == nil {
			if n >= 1 && n <= len(installed) {
				return installed[n-1], true
			}
			ui.PrintWarning(fmt.Sprintf("Numéro invalide : choisissez entre 1 et %d.", len(installed)))
			continue
		}
		if found := findModel(installed, answer); found != "" {
			return found, true
		}
		if answer != "" {
			ui.PrintWarning(fmt.Sprintf("'%s' n'est pas installé sur ce serveur.", answer))
		}
	}
}

// findModel cherche un modèle par nom exact, puis en tolérant l'omission du
// tag ":latest" (Ollama nomme "llama3.2" et "llama3.2:latest" le même modèle).
func findModel(installed []string, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, m := range installed {
		if m == name {
			return m
		}
	}
	base := strings.TrimSuffix(name, ":latest")
	for _, m := range installed {
		if strings.TrimSuffix(m, ":latest") == base {
			return m
		}
	}
	return ""
}

// saveModel enregistre le modèle dans le .env en conservant les autres paramètres.
func saveModel(client bridge.BackendClient, cfg *models.ConfigResponse, model string) {
	provider := bridge.ActiveProvider(cfg)
	if provider != "ollama" {
		errSave := bridge.WriteLLMKeyConfig("", provider, "", model, "")
		if errSave == nil {
			cfg.LLMModel = model
		}
		if errSave != nil {
			bridge.SetSessionModel(model)
			ui.PrintErrorCard("Sauvegarde Impossible",
				fmt.Sprintf("Le modèle n'a pas pu être enregistré dans le .env : %v", errSave),
				fmt.Sprintf("%s est tout de même utilisé pour cette session.", model))
			return
		}
		ui.PrintSuccess(fmt.Sprintf("Modèle %s enregistré dans le .env (%s).", model, bridge.ProviderDisplayName(provider)))
		return
	}

	res, err := client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, model, cfg.TimeoutS, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
	if err != nil || res == nil || !res.Success {
		detail := "réponse vide du backend"
		if err != nil {
			detail = err.Error()
		} else if res != nil && res.Error != "" {
			detail = res.Error
		}
		bridge.SetSessionModel(model)
		ui.PrintErrorCard("Sauvegarde Impossible",
			fmt.Sprintf("Le modèle n'a pas pu être enregistré dans le .env : %s", detail),
			fmt.Sprintf("%s est tout de même utilisé pour cette session.", model))
		return
	}
	cfg.OllamaModel = model
	ui.PrintSuccess(fmt.Sprintf("Modèle %s enregistré dans le .env.", model))
}

// printNoModelInstalled explique quoi faire quand le serveur ne propose aucun modèle.
func printNoModelInstalled(baseURL string) {
	hints := []string{"Installez un modèle sur le serveur, par exemple :"}
	for _, m := range RecommendedModels {
		hints = append(hints, "  ollama pull "+m)
	}
	hints = append(hints, "Puis choisissez-le dans Configuration > [L].")
	ui.PrintErrorCard("Aucun Modèle Installé",
		fmt.Sprintf("Le serveur Ollama %s répond mais aucun modèle n'y est installé.", baseURL),
		hints...)
}

// pingErrorDetail extrait un message lisible d'un ping en échec.
func pingErrorDetail(ping *models.PingResponse, err error) string {
	if err != nil {
		return err.Error()
	}
	if ping != nil && ping.Error != "" {
		return ping.Error
	}
	return "délai d'attente dépassé ou serveur injoignable"
}

// askYesNo pose une question fermée ; Entrée seule renvoie defaultYes.
// Une entrée standard fermée (EOF) renvoie toujours false : rien n'est écrit
// sans réponse explicite.
func askYesNo(reader *bufio.Reader, question string, defaultYes bool) bool {
	fmt.Printf("  %s👉 %s%s ", ui.Bold+ui.Yellow, question, ui.Reset)
	input, err := reader.ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(input))
	if answer == "" && err != nil {
		return false
	}
	switch answer {
	case "":
		return defaultYes
	case "o", "oui", "y", "yes":
		return true
	default:
		return false
	}
}
