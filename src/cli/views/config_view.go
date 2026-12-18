package views

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
	"golang.org/x/term"
)

// ShowConfigFlow orchestre l'écran modernisé de visualisation, diagnostic et
// modification de la configuration (tableau de bord par sections + menu interactif).
func ShowConfigFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus, isDev ...bool) {
	devMode := false
	if len(isDev) > 0 {
		devMode = isDev[0]
	}

	for {
		ui.ClearTerminal()
		ui.PrintAppHeader(status, "Accueil", "Configuration")

		cfg, err := client.GetConfig()
		if err != nil {
			ui.PrintErrorCard("Configuration Inaccessible", fmt.Sprintf("Impossible de charger la configuration : %v", err))
			waitForEnter(reader)
			return
		}
		dockerStatus, dockerStatusErr := client.DockerOllamaStatus()

		provider := bridge.ActiveProvider(cfg)
		providerLabel := bridge.ProviderDisplayName(provider)
		activeModel := bridge.ActiveModel(cfg)

		renderConfigDashboard(cfg, dockerStatus, dockerStatusErr, devMode)
		fmt.Println()

		dockerBadge := ui.Pill("Inactif", ui.Muted)
		if cfg.DockerLLM {
			dockerBadge = ui.Pill("Actif", ui.Green)
		}
		modelBadge := ""
		if activeModel != "" {
			modelBadge = ui.Pill(activeModel, ui.Yellow)
		}
		providerBadge := ui.Pill(providerLabel, ui.Magenta)

		actionItems := []ui.MenuItem{
			{IsSeparator: true, Label: "DIAGNOSTIC & MODÈLE IA"},
			{
				Key:    "T",
				Label:  fmt.Sprintf("📡 Tester la connexion %s", providerLabel),
				Detail: "Ping du fournisseur IA actif, mesure de latence et liste des modèles disponibles.",
				Color:  ui.Cyan,
			},
			{
				Key:    "F",
				Label:  "🔑 Mode IA : Par URL (Ollama) ou Par clé API",
				Detail: "Basculer entre Ollama local/distant et un fournisseur cloud (détection auto de la clé API).",
				Color:  ui.Magenta,
				Badge:  providerBadge,
			},
			{
				Key:    "L",
				Label:  "🤖 Choisir le modèle IA du serveur",
				Detail: "Parcourir les modèles disponibles et enregistrer le modèle par défaut.",
				Color:  ui.Cyan,
				Badge:  modelBadge,
			},
			{
				Key:    "P",
				Label:  "🐍 Vérifier l'environnement Python",
				Detail: "Contrôle approfondi de l'interpréteur, des dépendances (GitPython, PyYAML) et du backend.",
				Color:  ui.Yellow,
			},
			{IsSeparator: true, Label: "PARAMÈTRES & INFRASTRUCTURE"},
			{
				Key:    "M",
				Label:  "✏️  Modifier les paramètres (.env)",
				Detail: "Configurer l'URL Ollama, le modèle, le timeout, les notifications, Python et Docker.",
				Color:  ui.Green,
			},
			{
				Key:    "D",
				Label:  "🐳 Activer / Désactiver LLM via Docker",
				Detail: "Bascule USE_DOCKER_LLM et démarre ou arrête automatiquement le conteneur Ollama.",
				Color:  ui.Magenta,
				Badge:  dockerBadge,
			},
			{IsSeparator: true, Label: "NAVIGATION"},
			{
				Key:    "R",
				Label:  "🚪 Retour au menu principal",
				Detail: "Revenir au tableau de bord principal.",
				Color:  ui.Red,
			},
		}

		choice, selErr := ui.SelectMenuItem(reader, "Actions de Configuration", actionItems, 1, "R")
		if selErr != nil {
			return
		}

		switch choice {
		case "T":
			runOllamaPingDiagnostic(client, cfg)
			waitForEnter(reader)

		case "F":
			configureLLMProviderFlow(reader, cfg)
			waitForEnter(reader)

		case "L":
			chooseModelFromServer(reader, client, cfg)

		case "P":
			runPythonCheckDiagnostic()
			waitForEnter(reader)

		case "M":
			runConfigEditForm(reader, client, cfg, devMode)
			waitForEnter(reader)

		case "D":
			toggleDockerLLM(reader, client, cfg)
			waitForEnter(reader)

		case "R":
			return
		}
	}
}

// renderConfigDashboard affiche la configuration active organisée en sections claires.
func renderConfigDashboard(cfg *models.ConfigResponse, dockerStatus *models.DockerStatusResponse, dockerStatusErr error, devMode bool) {
	provider := bridge.ActiveProvider(cfg)
	providerLabel := bridge.ProviderDisplayName(provider)
	displayBaseURL := bridge.EffectiveOllamaBaseURL(cfg)
	activeBaseURL := bridge.ActiveBaseURL(cfg)
	activeModel := bridge.ActiveModel(cfg)

	modelValue := fmt.Sprintf("%s%s%s", ui.Bold+ui.Yellow, activeModel, ui.Reset)
	if bridge.SessionModel() != "" {
		modelValue += fmt.Sprintf(" %s(session uniquement, .env inchangé)%s", ui.Muted, ui.Reset)
	}

	var iaRows []ui.KVRow
	if provider == "ollama" {
		iaRows = []ui.KVRow{
			{Label: "Mode IA", Value: ui.Magenta + "Par URL (Ollama)" + ui.Reset},
			{Label: "URL Serveur Ollama", Value: ui.Cyan + displayBaseURL + ui.Reset},
			{Label: "Modèle LLM", Value: modelValue},
		}
	} else {
		iaRows = []ui.KVRow{
			{Label: "Mode IA", Value: ui.Magenta + "Par clé API — " + providerLabel + ui.Reset},
			{Label: "Clé API", Value: ui.Cyan + bridge.MaskAPIKey(bridge.ActiveAPIKey(cfg)) + ui.Reset},
			{Label: "Modèle LLM", Value: modelValue},
			{Label: "URL API", Value: ui.Cyan + activeBaseURL + ui.Reset},
		}
	}
	iaRows = append(iaRows,
		ui.KVRow{Label: "Effort / Réflexion", Value: ui.Cyan + bridge.ReasoningEffortDisplayName(cfg.LLMReasoningEffort) + ui.Reset},
		ui.KVRow{Label: "Timeout requête", Value: fmt.Sprintf("%s%.0fs%s", ui.White, cfg.TimeoutS, ui.Reset)},
	)

	dockerContainerValue := ui.StatusPill("Arrêté", false)
	if dockerStatusErr != nil || dockerStatus == nil || !dockerStatus.Success {
		dockerContainerValue = fmt.Sprintf("%s✗ Indisponible%s", ui.Red, ui.Reset)
	} else if dockerStatus.Running {
		dockerContainerValue = ui.StatusPill("En cours", true)
	}

	var dockerAlerts []string
	if dockerStatusErr == nil && dockerStatus != nil && dockerStatus.Success {
		if cfg.DockerLLM && !dockerStatus.Running {
			dockerAlerts = append(dockerAlerts,
				"",
				fmt.Sprintf("  %s⚠ LLM Docker activé mais conteneur arrêté.%s", ui.Red, ui.Reset),
				fmt.Sprintf("    %sModèle configuré : %s (modifiable avec [M])  •  Logs : docker compose logs -f ollama%s", ui.Muted, cfg.OllamaModel, ui.Reset),
			)
		} else if !cfg.DockerLLM && dockerStatus.Running {
			dockerAlerts = append(dockerAlerts,
				"",
				fmt.Sprintf("  %s⚠ Conteneur Docker actif mais LLM Docker désactivé.%s", ui.Yellow, ui.Reset),
				fmt.Sprintf("    %sSélectionnez [D] pour utiliser ce conteneur.%s", ui.Muted, ui.Reset),
			)
		}
	}

	pyInterpDisplay := ui.Muted + "Non détecté" + ui.Reset
	if cfg.PythonBin != "" {
		pyInterpDisplay = fmt.Sprintf("%s%s%s %s(PYTHON_BIN)%s", ui.Cyan, cfg.PythonBin, ui.Reset, ui.Muted, ui.Reset)
	} else if cfg.ResolvedPythonBin != "" {
		appRoot := bridge.FindAppRoot()
		displayPath := cfg.ResolvedPythonBin
		if strings.HasPrefix(displayPath, appRoot) {
			if rel, errRel := filepath.Rel(appRoot, displayPath); errRel == nil {
				displayPath = "./" + rel
			}
		}
		pyInterpDisplay = fmt.Sprintf("%s%s%s %s(auto .venv)%s", ui.Cyan, displayPath, ui.Reset, ui.Muted, ui.Reset)
	}

	sections := []ui.CardSection{
		{
			Title: "🤖 Intelligence Artificielle",
			Rows:  iaRows,
		},
		{
			Title: "🐳 Docker & Runtime Python",
			Rows: []ui.KVRow{
				{Label: "LLM via Docker", Value: ui.StatusPill(boolLabel(cfg.DockerLLM), cfg.DockerLLM)},
				{Label: "Conteneur Docker", Value: dockerContainerValue},
				{Label: "Interpréteur Python", Value: pyInterpDisplay},
			},
			Lines: dockerAlerts,
		},
		{
			Title: "🔔 Préférences",
			Rows: []ui.KVRow{
				{Label: "Notifications IA", Value: ui.StatusPill(boolLabel(cfg.EnableNotifications), cfg.EnableNotifications)},
			},
		},
	}

	if devMode {
		sections = append(sections, ui.CardSection{
			Title: "🛠️  Mode Développeur (--dev)",
			Rows: []ui.KVRow{
				{Label: "Mock Interface", Value: ui.StatusPill(boolLabel(cfg.MockInterface), cfg.MockInterface)},
				{Label: "Mock IA", Value: ui.StatusPill(boolLabel(cfg.MockAI), cfg.MockAI)},
			},
		})
	}

	ui.PrintSectionedCard("Configuration Active", sections, 0, ui.Yellow)
}

func boolLabel(b bool) string {
	if b {
		return "Activé"
	}
	return "Désactivé"
}

// runOllamaPingDiagnostic exécute le test de connexion Ollama [T] et affiche un rapport structuré.
func runOllamaPingDiagnostic(client bridge.BackendClient, cfg *models.ConfigResponse) {
	displayBaseURL := bridge.EffectiveOllamaBaseURL(cfg)
	spinner := ui.NewSpinner(fmt.Sprintf("Ping de %s...", displayBaseURL))
	spinner.Start()
	ping, pingErr := client.PingOllama()
	spinner.Stop("")

	if pingErr != nil || ping == nil || !ping.Reachable {
		errMsg := "délai d'attente dépassé (timeout) ou serveur injoignable"
		if pingErr != nil {
			errMsg = pingErr.Error()
		} else if ping != nil && ping.Error != "" {
			errMsg = ping.Error
		}
		ui.PrintErrorCard("Diagnostic Connexion Ollama", fmt.Sprintf("Le serveur Ollama à l'adresse %s est injoignable.", displayBaseURL),
			fmt.Sprintf("Détail technique : %s", errMsg),
			"Vérifiez l'URL du serveur et le port avec l'option [M] Modifier",
			"Assurez-vous qu'Ollama est bien démarré sur la machine hôte",
		)
		return
	}

	ui.PrintSuccess(fmt.Sprintf("Connexion réussie ! Latence : %d ms", ping.LatencyMs))
	if len(ping.InstalledModels) > 0 {
		var modelLines []string
		for _, m := range ping.InstalledModels {
			tag := ""
			if m == cfg.OllamaModel {
				tag = "  " + ui.Pill("actif", ui.Green)
			}
			modelLines = append(modelLines, fmt.Sprintf("  %s•%s %s%s%s%s", ui.Cyan, ui.Reset, ui.White, m, ui.Reset, tag))
		}
		ui.PrintCard(fmt.Sprintf("Modèles détectés sur le serveur (%d)", len(ping.InstalledModels)), modelLines, 0, ui.Green)
	}
}

// runPythonCheckDiagnostic exécute la vérification de l'environnement Python [P].
func runPythonCheckDiagnostic() {
	spinner := ui.NewSpinner("Vérification approfondie de l'environnement Python et des dépendances...")
	spinner.Start()
	report, errVerify := bridge.VerifyPythonEnvironment("")
	spinner.Stop("")

	if errVerify != nil || (report != nil && !report.Success) {
		mainMsg := "Environnement Python invalide."
		var hints []string
		if errVerify != nil {
			mainMsg = fmt.Sprintf("Environnement Python invalide : %s", errVerify.Error())
		} else if report != nil {
			if len(report.MissingDeps) > 0 {
				mainMsg = fmt.Sprintf("Environnement Python invalide : dépendance(s) manquante(s) : %s", strings.Join(report.MissingDeps, ", "))
			} else if report.AppLoadError != "" {
				mainMsg = fmt.Sprintf("Environnement Python invalide : %s", report.AppLoadError)
			}
		}
		hints = append(hints, "Pour installer les dépendances requises : "+bridge.SetupEnvCommand())
		hints = append(hints, "Pour modifier l'interpréteur ciblé : option [M] Modifier ou définir PYTHON_BIN dans le .env")
		ui.PrintErrorCard("Environnement Python Invalide", mainMsg, hints...)
		return
	}

	ui.PrintSuccess(fmt.Sprintf("Environnement Python opérationnel et complet (Python %s)", report.Version))
	sections := []ui.CardSection{
		{
			Title: "🐍 Diagnostic Python",
			Rows: []ui.KVRow{
				{Label: "Binaire exécutable", Value: ui.Cyan + report.Executable + ui.Reset},
				{Label: "Mode d'attribution", Value: ui.Yellow + report.Mode + ui.Reset},
				{Label: "Dépendances requises", Value: ui.Green + "✔ Toutes installées (GitPython, PyYAML)" + ui.Reset},
				{Label: "Chargement du backend", Value: ui.Green + "✔ Succès (git_commit_release_notes_generator)" + ui.Reset},
			},
		},
	}
	ui.PrintSectionedCard("Intégrité Environnement Python", sections, 0, ui.Green)
}

// runConfigEditForm guide l'utilisateur dans la modification structurée des paramètres [M].
func runConfigEditForm(reader *bufio.Reader, client bridge.BackendClient, cfg *models.ConfigResponse, devMode bool) {
	fmt.Println()
	ui.PrintInfo("Modification des paramètres — appuyez sur Entrée pour conserver la valeur actuelle.")
	fmt.Println()

	if cfg.DockerLLM {
		fmt.Printf("  %s(LLM via Docker actif : le backend utilisera %s)%s\n", ui.Muted, bridge.DockerOllamaBaseURL, ui.Reset)
	}
	fmt.Printf("  %sURL Serveur%s [%s] : ", ui.Bold, ui.Reset, cfg.OllamaBaseURL)
	newURL, _ := reader.ReadString('\n')
	if trimmed := strings.TrimSpace(newURL); trimmed != "" {
		cfg.OllamaBaseURL = trimmed
	}

	fmt.Printf("  %sModèle%s [%s] : ", ui.Bold, ui.Reset, cfg.OllamaModel)
	newModel, _ := reader.ReadString('\n')
	if trimmed := strings.TrimSpace(newModel); trimmed != "" {
		cfg.OllamaModel = trimmed
	}

	fmt.Printf("  %sTimeout (s)%s [%.0f] : ", ui.Bold, ui.Reset, cfg.TimeoutS)
	newTimeoutStr, _ := reader.ReadString('\n')
	if trimmed := strings.TrimSpace(newTimeoutStr); trimmed != "" {
		if t, errConv := strconv.ParseFloat(trimmed, 64); errConv == nil {
			cfg.TimeoutS = t
		}
	}

	fmt.Printf("  %sNotifications IA (true/false)%s [%t] : ", ui.Bold, ui.Reset, cfg.EnableNotifications)
	newNotifStr, _ := reader.ReadString('\n')
	if trimmed := strings.TrimSpace(newNotifStr); trimmed != "" {
		lower := strings.ToLower(trimmed)
		cfg.EnableNotifications = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
		ui.SetNotificationsEnabled(cfg.EnableNotifications)
		_ = bridge.WriteNotificationsSetting("", cfg.EnableNotifications)
	}

	currentPyBinDisplay := cfg.PythonBin
	if currentPyBinDisplay == "" {
		currentPyBinDisplay = "auto"
	}
	fmt.Printf("  %sInterpréteur Python (PYTHON_BIN, 'auto' pour .venv)%s [%s] : ", ui.Bold, ui.Reset, currentPyBinDisplay)
	newPyBin, _ := reader.ReadString('\n')
	newPyBin = strings.TrimSpace(newPyBin)
	pyBinUpdated := false
	if newPyBin != "" {
		isAuto := strings.ToLower(newPyBin) == "auto" || strings.ToLower(newPyBin) == "clear" || strings.ToLower(newPyBin) == "vide"
		candidateBin := newPyBin
		if isAuto {
			candidateBin = ""
		}

		if !isAuto && filepath.Base(candidateBin) == "activate" {
			companion := filepath.Join(filepath.Dir(candidateBin), "python")
			if runtime.GOOS == "windows" {
				companion = filepath.Join(filepath.Dir(candidateBin), "python.exe")
			}
			if fi, errStat := os.Stat(companion); errStat == nil && !fi.IsDir() {
				candidateBin = companion
			}
		}

		spinnerCheck := ui.NewSpinner("Vérification de l'interpréteur Python candidat...")
		spinnerCheck.Start()
		report, errCheck := bridge.VerifyPythonCandidate("", candidateBin, isAuto)
		spinnerCheck.Stop("")

		if errCheck != nil || (report != nil && !report.Success) {
			mainMsg := "Environnement Python invalide."
			if errCheck != nil {
				mainMsg = fmt.Sprintf("Environnement Python invalide : %s", errCheck.Error())
			} else if report != nil && len(report.MissingDeps) > 0 {
				mainMsg = fmt.Sprintf("Environnement Python invalide : dépendance(s) manquante(s) : %s", strings.Join(report.MissingDeps, ", "))
			} else if report != nil && report.AppLoadError != "" {
				mainMsg = fmt.Sprintf("Environnement Python invalide : %s", report.AppLoadError)
			}
			ui.PrintErrorCard("Modification Python Refusée", mainMsg,
				"L'interpréteur candidat ne respecte pas les prérequis applicatifs.",
				"La modification est annulée : l'ancienne configuration Python est conservée sans modification.",
			)
		} else {
			ui.PrintSuccess(fmt.Sprintf("Interpréteur candidat validé (Python %s) : prérequis satisfaits.", report.Version))
			if isAuto {
				if cfg.PythonBin != "" {
					cfg.PythonBin = ""
					pyBinUpdated = true
				}
			} else if candidateBin != cfg.PythonBin {
				cfg.PythonBin = candidateBin
				pyBinUpdated = true
			}
		}
	}

	if devMode {
		fmt.Printf("  %sMock Interface (true/false)%s [%t] : ", ui.Bold, ui.Reset, cfg.MockInterface)
		newMockInterfaceStr, _ := reader.ReadString('\n')
		if trimmed := strings.TrimSpace(newMockInterfaceStr); trimmed != "" {
			lower := strings.ToLower(trimmed)
			cfg.MockInterface = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
		}

		fmt.Printf("  %sMock IA (true/false)%s [%t] : ", ui.Bold, ui.Reset, cfg.MockAI)
		newMockAIStr, _ := reader.ReadString('\n')
		if trimmed := strings.TrimSpace(newMockAIStr); trimmed != "" {
			lower := strings.ToLower(trimmed)
			cfg.MockAI = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
		}
	}

	fmt.Printf("  %sLLM via Docker (true/false)%s [%t] : ", ui.Bold, ui.Reset, cfg.DockerLLM)
	newDockerLLMStr, _ := reader.ReadString('\n')
	if trimmed := strings.TrimSpace(newDockerLLMStr); trimmed != "" {
		lower := strings.ToLower(trimmed)
		cfg.DockerLLM = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
	}

	spinnerSave := ui.NewSpinner("Sauvegarde des paramètres dans le .env...")
	spinnerSave.Start()
	res, saveErr := client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, cfg.OllamaModel, cfg.TimeoutS, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
	if saveErr == nil && pyBinUpdated {
		_ = bridge.WritePythonBinSetting("", cfg.PythonBin)
	}
	spinnerSave.Stop("")

	if saveErr != nil || res == nil || !res.Success {
		detail := "réponse vide du backend"
		if saveErr != nil {
			detail = saveErr.Error()
		} else if res != nil && res.Error != "" {
			detail = res.Error
		}
		ui.PrintErrorCard("Sauvegarde Impossible", fmt.Sprintf("Échec de la sauvegarde dans le fichier .env : %s", detail))
		return
	}

	ui.PrintSuccess(res.Message)

	if cfg.DockerLLM {
		fmt.Println()
		if ui.Confirm(reader, "Le serveur Ollama via Docker est activé. Démarrer le conteneur maintenant ?", false) {
			spinnerDocker := ui.NewSpinner("Lancement du conteneur Ollama via docker compose...")
			spinnerDocker.Start()
			resDocker, dockerErr := client.StartDockerOllama()
			spinnerDocker.Stop("")
			if dockerErr != nil || resDocker == nil || !resDocker.Success {
				ui.PrintErrorCard("Erreur Docker", fmt.Sprintf("Impossible de démarrer le conteneur Ollama : %s", dockerErrorDetail(resDocker, dockerErr)))
			} else {
				ui.PrintSuccess(resDocker.Message)
				ui.PrintInfo(fmt.Sprintf("Premier lancement : le téléchargement du modèle %s peut prendre plusieurs minutes. Suivez la progression avec : docker compose logs -f ollama", cfg.OllamaModel))
			}
		}
	} else {
		fmt.Println()
		if ui.Confirm(reader, "Le serveur Ollama via Docker est désactivé. Arrêter le conteneur Ollama si actif ?", false) {
			spinnerDocker := ui.NewSpinner("Arrêt du conteneur Ollama via docker compose...")
			spinnerDocker.Start()
			resDocker, dockerErr := client.StopDockerOllama()
			spinnerDocker.Stop("")
			if dockerErr != nil || resDocker == nil || !resDocker.Success {
				ui.PrintErrorCard("Erreur Docker", fmt.Sprintf("Impossible d'arrêter le conteneur Ollama : %s", dockerErrorDetail(resDocker, dockerErr)))
			} else {
				ui.PrintSuccess(resDocker.Message)
			}
		}
	}
}

// toggleDockerLLM active ou désactive le mode Docker et synchronise l'état du
// conteneur Ollama sans passer par l'écran de modification [M].
func toggleDockerLLM(reader *bufio.Reader, client bridge.BackendClient, cfg *models.ConfigResponse) {
	targetEnabled := !cfg.DockerLLM

	fmt.Println()
	question := "Désactiver LLM via Docker et arrêter le conteneur Ollama ?"
	if targetEnabled {
		question = "Activer LLM via Docker et démarrer le conteneur Ollama ?"
	}
	if !ui.Confirm(reader, question, false) {
		return
	}

	status, statusErr := client.DockerOllamaStatus()
	statusKnown := statusErr == nil && status != nil && status.Success

	if targetEnabled {
		if !statusKnown {
			printDockerUnavailable(status, statusErr)
			return
		}
		if !status.Running {
			spinner := ui.NewSpinner("Lancement du conteneur Ollama via docker compose...")
			spinner.Start()
			res, dockerErr := client.StartDockerOllama()
			spinner.Stop("")
			if dockerErr != nil || res == nil || !res.Success {
				ui.PrintErrorCard("Erreur Docker", fmt.Sprintf("Impossible de démarrer le conteneur Ollama : %s", dockerErrorDetail(res, dockerErr)))
				return
			}
			if statusAfter, afterErr := client.DockerOllamaStatus(); afterErr == nil && statusAfter != nil && statusAfter.Success && !statusAfter.Running {
				ui.PrintErrorCard("Conteneur Arrêté",
					"Le conteneur s'est arrêté juste après son démarrage.",
					fmt.Sprintf("Modèle configuré : %s", cfg.OllamaModel),
					"Consultez les logs : docker compose logs -f ollama",
					"Vérifiez que OLLAMA_MODEL correspond à un modèle existant, puis réessayez avec [D].",
				)
				return
			}
			ui.PrintSuccess(res.Message)
		}
	} else {
		if statusKnown && status.Running {
			spinner := ui.NewSpinner("Arrêt du conteneur Ollama via docker compose...")
			spinner.Start()
			res, dockerErr := client.StopDockerOllama()
			spinner.Stop("")
			if dockerErr != nil || res == nil || !res.Success {
				ui.PrintErrorCard("Erreur Docker", fmt.Sprintf("Impossible d'arrêter le conteneur Ollama : %s", dockerErrorDetail(res, dockerErr)))
				ui.PrintWarning("Le mode LLM via Docker reste activé car le conteneur n'a pas pu être arrêté.")
				return
			}
			ui.PrintSuccess(res.Message)
		} else if !statusKnown {
			ui.PrintWarning("État du conteneur Docker indisponible : désactivation du mode sans arrêt du conteneur.")
		}
	}

	resSave, saveErr := client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, cfg.OllamaModel, cfg.TimeoutS, cfg.MockInterface, targetEnabled, cfg.MockAI)
	if saveErr != nil || resSave == nil || !resSave.Success {
		detail := "réponse vide du backend"
		if saveErr != nil {
			detail = saveErr.Error()
		} else if resSave != nil && resSave.Error != "" {
			detail = resSave.Error
		}
		ui.PrintErrorCard("Sauvegarde Impossible", fmt.Sprintf("Le conteneur a été mis à jour mais la configuration n'a pas pu être sauvegardée : %s", detail))
		return
	}
	ui.PrintSuccess(resSave.Message)
	if targetEnabled {
		ui.PrintInfo(fmt.Sprintf("Premier lancement : le téléchargement du modèle %s peut prendre plusieurs minutes. Suivez la progression avec : docker compose logs -f ollama", cfg.OllamaModel))
	}
}

// printDockerUnavailable affiche un diagnostic lorsque l'état du conteneur ne
// peut pas être interrogé (Docker arrêté, binaire absent, compose manquant...).
func printDockerUnavailable(status *models.DockerStatusResponse, statusErr error) {
	detail := "Docker est peut-être arrêté ou non installé."
	if statusErr != nil {
		detail = statusErr.Error()
	} else if status != nil && status.Error != "" {
		detail = status.Error
	}
	ui.PrintErrorCard("Docker Indisponible",
		"Impossible de vérifier l'état du conteneur Ollama.",
		fmt.Sprintf("Détail technique : %s", detail),
		"Vérifiez que Docker est installé et démarré : docker info",
		"Vérifiez la présence de docker-compose.yml à la racine du projet",
	)
}

// promptReasoningEffort propose à l'utilisateur de régler le niveau d'effort /
// réflexion (thinking) du modèle (Auto, Off, Low/Min, Medium, High, Max/Ultra).
// Appuyer sur Entrée conserve la valeur actuelle.
func promptReasoningEffort(reader *bufio.Reader, current string) string {
	normCurrent := bridge.NormalizeReasoningEffort(current)
	fmt.Println(ui.Bold + "\n  🧠 Effort / Réflexion (thinking) :" + ui.Reset)
	fmt.Printf("    %s[1]%s Auto (défaut du modèle)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[2]%s Off (désactivé — plus rapide)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[3]%s Low / Min (réflexion légère)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[4]%s Medium (équilibré)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[5]%s High (réflexion approfondie)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[6]%s Max / Ultra (effort maximal)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("  %s👉 Effort (1-6 ou nom, Entrée pour garder %s) :%s ", ui.Bold+ui.Yellow, normCurrent, ui.Reset)

	raw, _ := reader.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(raw))
	switch ans {
	case "":
		return normCurrent
	case "1":
		return "auto"
	case "2":
		return "off"
	case "3":
		return "low"
	case "4":
		return "medium"
	case "5":
		return "high"
	case "6":
		return "max"
	default:
		return bridge.NormalizeReasoningEffort(ans)
	}
}

// configureLLMProviderFlow permet de choisir simplement entre le mode "Par URL"
// (Ollama) et le mode "Par clé API" (détection automatique du fournisseur à partir
// de la clé collée : OpenAI, Anthropic, Google Gemini, Groq, OpenRouter, xAI,
// DeepSeek, Perplexity, Fireworks, Hugging Face, ou choix de secours pour Mistral).
func configureLLMProviderFlow(reader *bufio.Reader, cfg *models.ConfigResponse) {
	fmt.Println(ui.Bold + "\n  🔑 Mode de connexion IA :" + ui.Reset)
	fmt.Printf("    %s[1]%s 🌐 Par URL (Ollama — serveur IUT, local ou Docker)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[2]%s 🔑 Par clé API (collez votre clé : OpenAI, Claude, Gemini, Groq, OpenRouter, xAI, DeepSeek, Mistral...)\n", ui.Cyan+ui.Bold, ui.Reset)
	fmt.Printf("    %s[0]%s Annuler\n\n", ui.Red+ui.Bold, ui.Reset)

	currentMode := "Par URL (Ollama)"
	if p := bridge.ActiveProvider(cfg); p != "ollama" {
		currentMode = "Par clé — " + bridge.ProviderDisplayName(p)
	}
	fmt.Printf("  %s👉 Mode (1/2 ou 0 pour annuler) [%s] :%s ", ui.Bold+ui.Yellow, currentMode, ui.Reset)
	rawChoice, err := reader.ReadString('\n')
	if err != nil && strings.TrimSpace(rawChoice) == "" {
		return
	}
	choice := strings.ToLower(strings.TrimSpace(rawChoice))

	switch choice {
	case "", "0":
		return
	case "1", "url", "ollama":
		effort := promptReasoningEffort(reader, cfg.LLMReasoningEffort)
		if errSave := bridge.WriteLLMKeyConfig("", "ollama", "", "clear", "clear"); errSave != nil {
			ui.PrintErrorCard("Sauvegarde Impossible", fmt.Sprintf("Impossible d'enregistrer le mode Ollama dans le .env : %v", errSave))
			return
		}
		_ = bridge.WriteReasoningEffortSetting("", effort)
		ui.PrintSuccess(fmt.Sprintf("Mode IA basculé sur Par URL (Ollama — effort : %s) dans le fichier .env.", bridge.ReasoningEffortDisplayName(effort)))
		return
	case "2", "cle", "clé", "key", "api":
		// Suite ci-dessous
	default:
		ui.PrintWarning(fmt.Sprintf("Option non reconnue : '%s'.", choice))
		return
	}

	existingKey := bridge.ActiveAPIKey(cfg)
	fmt.Printf("\n  🔑 Collez votre clé API (saisie masquée, laisser vide pour conserver %s) : ", bridge.MaskAPIKey(existingKey))
	apiKey := ReadSecretLine(reader)
	if apiKey == "" {
		if existingKey == "" {
			ui.PrintWarning("Aucune clé API saisie : configuration inchangée.")
			return
		}
		apiKey = existingKey
	}

	detected := bridge.DetectProviderFromAPIKey(apiKey)
	if detected != "" {
		ui.PrintSuccess(fmt.Sprintf("Fournisseur détecté automatiquement : %s", bridge.ProviderDisplayName(detected)))
	} else {
		fmt.Println()
		ui.PrintInfo("Préfixe de clé non standard (ex: Mistral AI ou clé personnalisée). Choisissez le fournisseur :")
		for i, info := range bridge.CloudProviders {
			fmt.Printf("    %s[%d]%s %s\n", ui.Cyan+ui.Bold, i+1, ui.Reset, info.DisplayName)
		}
		fmt.Printf("    %s[0]%s Annuler\n\n", ui.Red+ui.Bold, ui.Reset)
		fmt.Printf("  %s👉 Fournisseur (1-%d, 0 pour annuler) :%s ", ui.Bold+ui.Yellow, len(bridge.CloudProviders), ui.Reset)
		rawProv, _ := reader.ReadString('\n')
		provChoice := strings.TrimSpace(rawProv)
		if provChoice == "" || provChoice == "0" {
			return
		}
		idx, errConv := strconv.Atoi(provChoice)
		if errConv != nil || idx < 1 || idx > len(bridge.CloudProviders) {
			ui.PrintWarning(fmt.Sprintf("Choix invalide : '%s'.", provChoice))
			return
		}
		detected = bridge.CloudProviders[idx-1].ID
	}

	ui.PrintWarning(fmt.Sprintf("Confidentialité : vos diffs (filtrés des secrets) seront envoyés à %s. Ne partagez pas votre fichier .env.", bridge.ProviderDisplayName(detected)))

	defaultModel := ""
	if info, ok := bridge.LookupCloudProvider(detected); ok {
		defaultModel = info.DefaultModel
	}
	fmt.Printf("  Modèle [%s] (Entrée pour garder le modèle par défaut) : ", defaultModel)
	rawModel, _ := reader.ReadString('\n')
	chosenModel := strings.TrimSpace(rawModel)
	if chosenModel == "" {
		chosenModel = defaultModel
	}

	effort := promptReasoningEffort(reader, cfg.LLMReasoningEffort)

	if errSave := bridge.WriteLLMKeyConfig("", detected, apiKey, chosenModel, "clear"); errSave != nil {
		ui.PrintErrorCard("Sauvegarde Impossible", fmt.Sprintf("Impossible d'enregistrer la clé API dans le .env : %v", errSave))
		return
	}
	_ = bridge.WriteReasoningEffortSetting("", effort)
	ui.PrintSuccess(fmt.Sprintf("Mode Par clé API activé (%s — modèle %s, effort : %s). Utilisez [L] pour changer de modèle.", bridge.ProviderDisplayName(detected), chosenModel, bridge.ReasoningEffortDisplayName(effort)))
}

// ReadSecretLine lit une ligne secrète (ex. clé API) sans écho terminal lorsque
// stdin est un terminal interactif (Windows via SetConsoleMode comme Unix/macOS
// via termios), afin que la clé n'apparaisse jamais en clair à l'écran ni dans
// l'historique. Hors terminal (tests, redirection) ou si des données sont déjà
// tamponnées dans reader, bascule sur une lecture normale sans échec.
func ReadSecretLine(reader *bufio.Reader) string {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) && reader.Buffered() == 0 {
		secret, err := term.ReadPassword(fd)
		fmt.Println()
		if err == nil {
			return strings.TrimSpace(string(secret))
		}
	}
	raw, _ := reader.ReadString('\n')
	return strings.TrimSpace(raw)
}

// dockerErrorDetail extrait le message d'erreur le plus utile d'une action Docker.
func dockerErrorDetail(res *models.ActionResult, err error) string {
	if res != nil && res.Error != "" {
		return res.Error
	}
	if err != nil {
		return err.Error()
	}
	return "erreur inconnue"
}
