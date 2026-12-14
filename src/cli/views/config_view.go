package views

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
)

// ShowConfigFlow orchestre l'écran de visualisation et modification de la configuration
func ShowConfigFlow(reader *bufio.Reader, client bridge.BackendClient, status *models.RepoStatus, isDev ...bool) {
	devMode := false
	if len(isDev) > 0 {
		devMode = isDev[0]
	}

	for {
		ui.ClearTerminal()
		ui.PrintBanner(status)
		width := 72

		cfg, err := client.GetConfig()
		if err != nil {
			ui.PrintErrorCard("Configuration Inaccessible", fmt.Sprintf("Impossible de charger la configuration : %v", err))
			waitForEnter(reader)
			return
		}
		dockerStatus, dockerStatusErr := client.DockerOllamaStatus()

		var lines []string
		lines = append(lines, "")
		provider := bridge.ActiveProvider(cfg)
		providerLabel := bridge.ProviderDisplayName(provider)
		displayBaseURL := bridge.EffectiveOllamaBaseURL(cfg)
		activeBaseURL := bridge.ActiveBaseURL(cfg)
		activeModel := bridge.ActiveModel(cfg)
		modelNote := ""
		if bridge.SessionModel() != "" {
			modelNote = fmt.Sprintf(" %s(session uniquement, .env inchangé)%s", ui.Dim, ui.Reset)
		}

		if provider == "ollama" {
			lines = append(lines, fmt.Sprintf("  • %sMode IA%s           : %sPar URL (Ollama)%s", ui.Bold, ui.Reset, ui.Magenta, ui.Reset))
			lines = append(lines, fmt.Sprintf("  • %sURL Serveur Ollama%s : %s%s%s", ui.Bold, ui.Reset, ui.Cyan, displayBaseURL, ui.Reset))
			lines = append(lines, fmt.Sprintf("  • %sModèle LLM%s        : %s%s%s%s", ui.Bold, ui.Reset, ui.Yellow, activeModel, ui.Reset, modelNote))
		} else {
			lines = append(lines, fmt.Sprintf("  • %sMode IA%s           : %sPar clé API — %s%s", ui.Bold, ui.Reset, ui.Magenta, providerLabel, ui.Reset))
			lines = append(lines, fmt.Sprintf("  • %sClé API%s           : %s%s%s", ui.Bold, ui.Reset, ui.Cyan, bridge.MaskAPIKey(bridge.ActiveAPIKey(cfg)), ui.Reset))
			lines = append(lines, fmt.Sprintf("  • %sModèle LLM%s        : %s%s%s%s", ui.Bold, ui.Reset, ui.Yellow, activeModel, ui.Reset, modelNote))
			lines = append(lines, fmt.Sprintf("  • %sURL API%s           : %s%s%s", ui.Bold, ui.Reset, ui.Cyan, activeBaseURL, ui.Reset))
		}
		lines = append(lines, fmt.Sprintf("  • %sEffort / Réflexion%s: %s%s%s", ui.Bold, ui.Reset, ui.Cyan, bridge.ReasoningEffortDisplayName(cfg.LLMReasoningEffort), ui.Reset))
		lines = append(lines, fmt.Sprintf("  • %sTimeout requête%s   : %.0fs", ui.Bold, ui.Reset, cfg.TimeoutS))

		dockerLLMColor := ui.Green
		dockerLLMStatus := "Désactivé"
		if cfg.DockerLLM {
			dockerLLMColor = ui.Yellow
			dockerLLMStatus = "Activé"
		}
		lines = append(lines, fmt.Sprintf("  • %sLLM via Docker%s      : %s%s%s", ui.Bold, ui.Reset, dockerLLMColor, dockerLLMStatus, ui.Reset))

		dockerContainerColor := ui.Dim
		dockerContainerStatus := "Arrêté"
		if dockerStatusErr != nil || dockerStatus == nil || !dockerStatus.Success {
			dockerContainerColor = ui.Red
			dockerContainerStatus = "Indisponible"
		} else if dockerStatus.Running {
			dockerContainerColor = ui.Green
			dockerContainerStatus = "En cours"
		}
		lines = append(lines, fmt.Sprintf("  • %sConteneur Docker%s   : %s%s%s", ui.Bold, ui.Reset, dockerContainerColor, dockerContainerStatus, ui.Reset))

		if dockerStatusErr == nil && dockerStatus != nil && dockerStatus.Success {
			if cfg.DockerLLM && !dockerStatus.Running {
				lines = append(lines, "")
				lines = append(lines, fmt.Sprintf("%s  ⚠ LLM Docker activé mais conteneur arrêté.%s", ui.Red, ui.Reset))
				lines = append(lines, fmt.Sprintf("%s    Modèle configuré : %s (modifiable avec [M])%s", ui.Dim, cfg.OllamaModel, ui.Reset))
				lines = append(lines, fmt.Sprintf("%s    Logs : docker compose logs -f ollama%s", ui.Dim, ui.Reset))
			} else if !cfg.DockerLLM && dockerStatus.Running {
				lines = append(lines, "")
				lines = append(lines, fmt.Sprintf("%s  ⚠ Conteneur Docker actif mais LLM Docker désactivé.%s", ui.Yellow, ui.Reset))
				lines = append(lines, fmt.Sprintf("%s    Appuyez sur [D] pour utiliser ce conteneur.%s", ui.Dim, ui.Reset))
			}
		}

		notifColor := ui.Green
		notifStatus := "Désactivé"
		if cfg.EnableNotifications {
			notifColor = ui.Yellow
			notifStatus = "Activé"
		}
		lines = append(lines, fmt.Sprintf("  • %sNotifications IA%s  : %s%s%s", ui.Bold, ui.Reset, notifColor, notifStatus, ui.Reset))

		pyInterpDisplay := "Non détecté"
		if cfg.PythonBin != "" {
			pyInterpDisplay = fmt.Sprintf("%s (PYTHON_BIN)", cfg.PythonBin)
		} else if cfg.ResolvedPythonBin != "" {
			appRoot := bridge.FindAppRoot()
			displayPath := cfg.ResolvedPythonBin
			if strings.HasPrefix(displayPath, appRoot) {
				if rel, errRel := filepath.Rel(appRoot, displayPath); errRel == nil {
					displayPath = "./" + rel
				}
			}
			pyInterpDisplay = fmt.Sprintf("%s (auto .venv)", displayPath)
		}
		lines = append(lines, fmt.Sprintf("  • %sInterpréteur Python%s: %s%s%s", ui.Bold, ui.Reset, ui.Cyan, pyInterpDisplay, ui.Reset))

		if devMode {
			mockInterfaceColor := ui.Green
			mockInterfaceStatus := "Désactivé"
			if cfg.MockInterface {
				mockInterfaceColor = ui.Yellow
				mockInterfaceStatus = "Activé"
			}
			lines = append(lines, fmt.Sprintf("  • %sMock Interface%s    : %s%s%s", ui.Bold, ui.Reset, mockInterfaceColor, mockInterfaceStatus, ui.Reset))

			mockAIColor := ui.Green
			mockAIStatus := "Désactivé"
			if cfg.MockAI {
				mockAIColor = ui.Yellow
				mockAIStatus = "Activé"
			}
			lines = append(lines, fmt.Sprintf("  • %sMock IA%s           : %s%s%s", ui.Bold, ui.Reset, mockAIColor, mockAIStatus, ui.Reset))
			lines = append(lines, "")
			lines = append(lines, ui.Green+"  🛠️  Mode Développeur actif (--dev)"+ui.Reset)
		}
		lines = append(lines, "")

		ui.PrintCard("Configuration Active", lines, width, ui.Yellow)
		fmt.Println()

		fmt.Println(ui.Bold + "  Actions disponibles :" + ui.Reset)
		fmt.Printf("    %s[T]%s 📡 Tester la connexion %s (Ping & modèles disponibles)\n", ui.Cyan+ui.Bold, ui.Reset, providerLabel)
		fmt.Printf("    %s[F]%s 🔑 Mode IA : Par URL (Ollama) ou Par clé API (détection auto)\n", ui.Magenta+ui.Bold, ui.Reset)
		fmt.Printf("    %s[L]%s 🤖 Choisir le modèle IA parmi ceux disponibles\n", ui.Cyan+ui.Bold, ui.Reset)
		fmt.Printf("    %s[P]%s 🐍 Vérification de l'environnement Python (dépendances & intégrité)\n", ui.Yellow+ui.Bold, ui.Reset)
		fmt.Printf("    %s[M]%s ✏️  Modifier les paramètres et sauvegarder dans le .env\n", ui.Green+ui.Bold, ui.Reset)
		fmt.Printf("    %s[D]%s 🐳 Activer/Désactiver LLM Docker (démarre/arrête le conteneur)\n", ui.Magenta+ui.Bold, ui.Reset)
		fmt.Printf("    %s[R]%s 🚪 Retour au menu principal\n\n", ui.Red+ui.Bold, ui.Reset)

		prompt := fmt.Sprintf("  %s👉 Votre choix (T/F/L/P/M/D/R) :%s ", ui.Bold+ui.Yellow, ui.Reset)
		choice, err := ReadChoice(reader, prompt)
		if err != nil {
			return
		}

		switch choice {
		case "T":
			targetDisplay := activeBaseURL
			spinner := ui.NewSpinner(fmt.Sprintf("Test de connexion %s (%s)...", providerLabel, targetDisplay))
			spinner.Start()
			ping, pingErr := client.PingOllama()
			spinner.Stop("")

			if pingErr != nil || ping == nil || !ping.Reachable {
				errMsg := "délai d'attente dépassé (timeout) ou fournisseur injoignable"
				if pingErr != nil {
					errMsg = pingErr.Error()
				} else if ping != nil && ping.Error != "" {
					errMsg = ping.Error
				}
				hint := "Vérifiez l'URL du serveur et le port avec l'option [M] Modifier"
				if provider != "ollama" {
					hint = "Vérifiez la clé API et le modèle avec l'option [F] Fournisseur LLM"
				}
				ui.PrintErrorCard(fmt.Sprintf("Diagnostic Connexion %s", providerLabel),
					fmt.Sprintf("Le fournisseur %s (%s) est injoignable ou mal configuré.", providerLabel, targetDisplay),
					fmt.Sprintf("Détail technique : %s", errMsg),
					hint,
				)
			} else {
				ui.PrintSuccess(fmt.Sprintf("Connexion réussie (%s) ! Latence : %d ms", providerLabel, ping.LatencyMs))
				if len(ping.InstalledModels) > 0 {
					fmt.Printf("    %sModèles détectés :%s\n", ui.Bold, ui.Reset)
					for _, m := range ping.InstalledModels {
						fmt.Printf("     - %s%s%s\n", ui.Cyan, m, ui.Reset)
					}
					fmt.Println()
				}
			}
			waitForEnter(reader)

		case "F":
			configureLLMProviderFlow(reader, cfg)
			waitForEnter(reader)

		case "L":
			chooseModelFromServer(reader, client, cfg)

		case "P":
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
			} else {
				ui.PrintSuccess(fmt.Sprintf("Environnement Python opérationnel et complet (Python %s)", report.Version))
				fmt.Printf("    %sBinaire exécutable :%s %s%s%s\n", ui.Bold, ui.Reset, ui.Cyan, report.Executable, ui.Reset)
				fmt.Printf("    %sMode d'attribution :%s %s%s%s\n", ui.Bold, ui.Reset, ui.Yellow, report.Mode, ui.Reset)
				fmt.Printf("    %sDépendances requises :%s %sToutes installées (GitPython, PyYAML)%s\n", ui.Bold, ui.Reset, ui.Green, ui.Reset)
				fmt.Printf("    %sChargement du backend :%s %sSuccès (git_commit_release_notes_generator)%s\n\n", ui.Bold, ui.Reset, ui.Green, ui.Reset)
			}
			waitForEnter(reader)

		case "M":
			fmt.Println(ui.Bold + "\n  ✏️ Modification des paramètres (laisser vide pour conserver) :" + ui.Reset)

			if cfg.DockerLLM {
				fmt.Printf("  %s(LLM via Docker actif : le backend utilisera %s)%s\n", ui.Dim, bridge.DockerOllamaBaseURL, ui.Reset)
			}
			fmt.Printf("  URL Serveur [%s] : ", cfg.OllamaBaseURL)
			newURL, _ := reader.ReadString('\n')
			newURL = strings.TrimSpace(newURL)
			if newURL != "" {
				cfg.OllamaBaseURL = newURL
			}

			fmt.Printf("  Modèle [%s] : ", cfg.OllamaModel)
			newModel, _ := reader.ReadString('\n')
			newModel = strings.TrimSpace(newModel)
			if newModel != "" {
				cfg.OllamaModel = newModel
			}

			fmt.Printf("  Timeout (s) [%.0f] : ", cfg.TimeoutS)
			newTimeoutStr, _ := reader.ReadString('\n')
			newTimeoutStr = strings.TrimSpace(newTimeoutStr)
			if newTimeoutStr != "" {
				if t, errConv := strconv.ParseFloat(newTimeoutStr, 64); errConv == nil {
					cfg.TimeoutS = t
				}
			}

			fmt.Printf("  Notifications IA (true/false) [%t] : ", cfg.EnableNotifications)
			newNotifStr, _ := reader.ReadString('\n')
			newNotifStr = strings.TrimSpace(newNotifStr)
			if newNotifStr != "" {
				lower := strings.ToLower(newNotifStr)
				cfg.EnableNotifications = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
				ui.SetNotificationsEnabled(cfg.EnableNotifications)
				_ = bridge.WriteNotificationsSetting("", cfg.EnableNotifications)
			}

			currentPyBinDisplay := cfg.PythonBin
			if currentPyBinDisplay == "" {
				currentPyBinDisplay = "auto"
			}
			fmt.Printf("  Interpréteur Python (PYTHON_BIN, 'auto' pour .venv) [%s] : ", currentPyBinDisplay)
			newPyBin, _ := reader.ReadString('\n')
			newPyBin = strings.TrimSpace(newPyBin)
			pyBinUpdated := false
			if newPyBin != "" {
				isAuto := strings.ToLower(newPyBin) == "auto" || strings.ToLower(newPyBin) == "clear" || strings.ToLower(newPyBin) == "vide"
				candidateBin := newPyBin
				if isAuto {
					candidateBin = ""
				}

				// Tolérance utilisateur : si le script d'activation 'activate' a été saisi
				if !isAuto && filepath.Base(candidateBin) == "activate" {
					companion := filepath.Join(filepath.Dir(candidateBin), "python")
					if runtime.GOOS == "windows" {
						companion = filepath.Join(filepath.Dir(candidateBin), "python.exe")
					}
					if fi, errStat := os.Stat(companion); errStat == nil && !fi.IsDir() {
						candidateBin = companion
					}
				}

				// Vérification préalable systématique avant acceptation de la modification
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
				fmt.Printf("  Mock Interface (true/false) [%t] : ", cfg.MockInterface)
				newMockInterfaceStr, _ := reader.ReadString('\n')
				newMockInterfaceStr = strings.TrimSpace(newMockInterfaceStr)
				if newMockInterfaceStr != "" {
					lower := strings.ToLower(newMockInterfaceStr)
					cfg.MockInterface = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
				}

				fmt.Printf("  Mock IA (true/false) [%t] : ", cfg.MockAI)
				newMockAIStr, _ := reader.ReadString('\n')
				newMockAIStr = strings.TrimSpace(newMockAIStr)
				if newMockAIStr != "" {
					lower := strings.ToLower(newMockAIStr)
					cfg.MockAI = (lower == "true" || lower == "1" || lower == "yes" || lower == "oui")
				}
			}

			fmt.Printf("  LLM via Docker (true/false) [%t] : ", cfg.DockerLLM)
			newDockerLLMStr, _ := reader.ReadString('\n')
			newDockerLLMStr = strings.TrimSpace(newDockerLLMStr)
			if newDockerLLMStr != "" {
				lower := strings.ToLower(newDockerLLMStr)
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
			} else {
				ui.PrintSuccess(res.Message)

				// Gestion du conteneur Ollama Docker selon l'option USE_DOCKER_LLM
				if cfg.DockerLLM {
					fmt.Println()
					fmt.Print(ui.Bold + "  🐳 Le serveur Ollama via Docker est activé." + ui.Reset)
					fmt.Printf("  %s👉 Démarrer le conteneur maintenant ? (o/N) :%s ", ui.Bold+ui.Yellow, ui.Reset)
					startAns, _ := reader.ReadString('\n')
					startAns = strings.ToLower(strings.TrimSpace(startAns))
					if startAns == "o" || startAns == "oui" {
						spinnerDocker := ui.NewSpinner("Lancement du conteneur Ollama via docker compose...")
						spinnerDocker.Start()
						resDocker, dockerErr := client.StartDockerOllama()
						spinnerDocker.Stop("")
						if dockerErr != nil || resDocker == nil || !resDocker.Success {
							detail := fmt.Sprintf("%v", dockerErr)
							if resDocker != nil && resDocker.Error != "" {
								detail = resDocker.Error
							}
							ui.PrintErrorCard("Erreur Docker", fmt.Sprintf("Impossible de démarrer le conteneur Ollama : %s", detail))
						} else {
							ui.PrintSuccess(resDocker.Message)
							ui.PrintInfo(fmt.Sprintf("Premier lancement : le téléchargement du modèle %s peut prendre plusieurs minutes. Suivez la progression avec : docker compose logs -f ollama", cfg.OllamaModel))
						}
					}
				} else {
					fmt.Println()
					fmt.Print(ui.Bold + "  🐳 Le serveur Ollama via Docker est désactivé." + ui.Reset)
					fmt.Printf("  %s👉 Arrêter le conteneur Ollama si actif ? (o/N) :%s ", ui.Bold+ui.Yellow, ui.Reset)
					stopAns, _ := reader.ReadString('\n')
					stopAns = strings.ToLower(strings.TrimSpace(stopAns))
					if stopAns == "o" || stopAns == "oui" {
						spinnerDocker := ui.NewSpinner("Arrêt du conteneur Ollama via docker compose...")
						spinnerDocker.Start()
						resDocker, dockerErr := client.StopDockerOllama()
						spinnerDocker.Stop("")
						if dockerErr != nil || resDocker == nil || !resDocker.Success {
							detail := fmt.Sprintf("%v", dockerErr)
							if resDocker != nil && resDocker.Error != "" {
								detail = resDocker.Error
							}
							ui.PrintErrorCard("Erreur Docker", fmt.Sprintf("Impossible d'arrêter le conteneur Ollama : %s", detail))
						} else {
							ui.PrintSuccess(resDocker.Message)
						}
					}
				}
			}
			waitForEnter(reader)

		case "D":
			toggleDockerLLM(reader, client, cfg)
			waitForEnter(reader)

		case "R":
			return

		default:
			ui.PrintWarning("Option non reconnue.")
			waitForEnter(reader)
		}
	}
}

// toggleDockerLLM active ou désactive le mode Docker et synchronise l'état du
// conteneur Ollama sans passer par l'écran de modification [M].
func toggleDockerLLM(reader *bufio.Reader, client bridge.BackendClient, cfg *models.ConfigResponse) {
	targetEnabled := !cfg.DockerLLM

	fmt.Println()
	if targetEnabled {
		fmt.Print(ui.Bold + "  🐳 Activer LLM via Docker et démarrer le conteneur Ollama ? (o/N) : " + ui.Reset)
	} else {
		fmt.Print(ui.Bold + "  🐳 Désactiver LLM via Docker et arrêter le conteneur Ollama ? (o/N) : " + ui.Reset)
	}
	answer, _ := reader.ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	if answer != "o" && answer != "oui" {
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

// disableEcho désactive l'écho du terminal (stty -echo) pendant la saisie
// d'un secret afin qu'il n'apparaisse pas en clair à l'écran ni dans
// l'historique du terminal. Retourne un no-op et false hors terminal ou si
// stty échoue (repli transparent).
func disableEcho() (func(), bool) {
	info, err := os.Stdin.Stat()
	if err != nil || (info.Mode()&os.ModeCharDevice) == 0 {
		return func() {}, false
	}
	cmd := exec.Command("stty", "-echo")
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return func() {}, false
	}
	return func() {
		restoreCmd := exec.Command("stty", "echo")
		restoreCmd.Stdin = os.Stdin
		_ = restoreCmd.Run()
	}, true
}

// ReadSecretLine lit une ligne depuis reader en désactivant l'écho terminal
// lorsque stdin est un terminal interactif, puis restaure l'écho et affiche
// un saut de ligne. Hors terminal (tests, redirection), bascule sur une
// lecture normale sans échec.
func ReadSecretLine(reader *bufio.Reader) string {
	restore, muted := disableEcho()
	defer func() {
		restore()
		if muted {
			fmt.Println()
		}
	}()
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
