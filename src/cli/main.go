package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	bridge "gitelligence-bridge"
	"gitelligence-cli/flags"
	"gitelligence-cli/tui"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
)

func main() {
	// 1. Interception prioritaire et immédiate de l'aide et de la version.
	// --help prime sur --version si les deux sont fournis.
	// Cela garantit un code de retour 0 sans charger Python, ni TUI, ni Git.
	if ui.IsHelpRequested(os.Args[1:]) {
		ui.PrintHelp(os.Stdout)
		os.Exit(0)
	}
	if ui.IsVersionRequested(os.Args[1:]) {
		ui.PrintVersion(os.Stdout)
		os.Exit(0)
	}

	// 2. Options de la ligne de commande standard (l'aide d'erreur va sur stderr)
	flag.Usage = func() {
		ui.PrintHelp(os.Stderr)
	}

	devFlag := flags.Dev
	mockInterfaceFlag := flags.MockInterface
	mockIAFlag := flags.MockIA
	dockerLLMFlag := flags.DockerLLM
	repoFlag := flags.Repo
	appFlag := flags.AppDir
	pythonBinFlag := flags.PythonBin
	modelFlag := flags.Model
	flag.Parse()

	// Seuls les mocks sont réservés au développement. --python-bin est une
	// option d'utilisation normale : elle exécute le vrai backend Python.
	if !*devFlag && (*mockIAFlag || *mockInterfaceFlag) {
		flagName := "--mockIA"
		if *mockInterfaceFlag && *mockIAFlag {
			flagName = "--mockIA et --mockInterface"
		} else if *mockInterfaceFlag {
			flagName = "--mockInterface"
		}
		ui.PrintErrorCard(
			"Mode Développeur Requis",
			fmt.Sprintf("L'utilisation de %s nécessite obligatoirement le flag --dev.", flagName),
			fmt.Sprintf("Exemple d'exécution : ./git-generator --dev %s", flagName),
		)
		os.Exit(1)
	}

	// Appliquée après les contrôles bloquants : surcharge de l'interpréteur Python.
	if *pythonBinFlag != "" {
		_ = os.Setenv("PYTHON_BIN", *pythonBinFlag)
	}

	// Gestion centralisée des signaux OS : un seul abonnement pour tout le
	// programme. Le premier Ctrl+C annule une génération en cours, le second
	// quitte normalement le CLI.
	sigChan := make(chan os.Signal, 2)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)
	go handleSystemSignals(sigChan)
	defer func() {
		ui.RestoreTerminal()
		fmt.Print("\n")
	}()

	forceMockInterface := *mockInterfaceFlag
	forceMockIA := *mockIAFlag
	forceDockerLLM := *dockerLLMFlag

	// Détermination du répertoire racine du dépôt cible à analyser
	absRepoPath, err := filepath.Abs(*repoFlag)
	if err != nil {
		absRepoPath = "."
	}

	// Détermination de la racine de l'application (où réside le .env applicatif)
	appRoot := bridge.FindAppRoot(*appFlag)

	// Initialisation des notifications de bureau selon la configuration .env
	ui.SetNotificationsEnabled(bridge.ReadEnableNotificationsFromEnv(appRoot))

	// Vérification automatique et approfondie de l'environnement Python à chaque lancement.
	// Inutile en mode mock-interface : Python n'y est jamais appelé.
	mockInterfaceActive := forceMockInterface || bridge.ReadMockSettingFromEnv(appRoot)
	if !mockInterfaceActive {
		spinnerPy := ui.NewSpinner("Vérification de l'environnement Python et des dépendances...")
		spinnerPy.Start()
		report, pyErr := bridge.VerifyPythonEnvironment(appRoot)
		spinnerPy.Stop("")

		if pyErr != nil || (report != nil && !report.Success) {
			mainMsg := "Environnement Python invalide."
			var hints []string
			if pyErr != nil {
				mainMsg = fmt.Sprintf("Environnement Python invalide : %s", pyErr.Error())
			} else if report != nil {
				if len(report.MissingDeps) > 0 {
					mainMsg = fmt.Sprintf("Environnement Python invalide : dépendance(s) manquante(s) : %s", strings.Join(report.MissingDeps, ", "))
				} else if report.AppLoadError != "" {
					mainMsg = fmt.Sprintf("Environnement Python invalide : %s", report.AppLoadError)
				}
			}
			hints = append(hints, "Pour initialiser l'environnement et installer les dépendances : "+bridge.SetupEnvCommand())
			hints = append(hints, "Ou définissez PYTHON_BIN="+bridge.PythonBinExample()+" dans votre .env")

			ui.PrintErrorCard("Environnement Python Invalide", mainMsg, hints...)
			os.Exit(1)
		}

		ui.PrintSuccess(fmt.Sprintf("Environnement Python validé (%s, Python %s) : dépendances et backend opérationnels.", report.Mode, report.Version))
	}

	// Initialisation du client de pont (le .env reste prioritaire pour activer le mock même sans flag CLI)
	client := bridge.NewBackendClientWithAppRoot(absRepoPath, appRoot, forceMockInterface, forceMockIA, forceDockerLLM)
	reader := bufio.NewReader(os.Stdin)

	// Choix du modèle IA (#111) : --model prime sur le .env pour la session,
	// puis vérification unique que le modèle est bien installé sur le serveur.
	modelSource := views.ModelFromDefault
	if model := strings.TrimSpace(*modelFlag); model != "" {
		bridge.SetSessionModel(model)
		modelSource = views.ModelFromFlag
	} else if bridge.ReadModelFromEnvFile(appRoot) != "" {
		modelSource = views.ModelFromEnvFile
	}

	// Si --sprint est fourni, on génère le rapport et on quitte sans entrer dans le TUI.
	if *flags.Sprint {
		runSprintReport(client, appRoot)
		return
	}

	if !views.CheckModelAtStartup(reader, client, modelSource) {
		fmt.Printf("\n  %s👋 Aucun modèle sélectionné : arrêt de Gitelligence.%s\n\n", ui.Bold+ui.Cyan, ui.Reset)
		return
	}

	// Lancement de l'application TUI plein écran (Bubble Tea + Lipgloss + Bubbles)
	// en mode terminal interactif, avec repli automatique en mode classique hors TTY.
	if ui.IsInteractiveStdin() && os.Getenv("GITELLIGENCE_CLASSIC_CLI") != "1" {
		switcher := func(rawPath string) (bridge.BackendClient, error) {
			targetAbs, errResolve := tui.ResolveDirectoryPath(rawPath)
			if errResolve != nil {
				return nil, errResolve
			}
			return bridge.NewBackendClientWithAppRoot(targetAbs, appRoot, forceMockInterface, forceMockIA, forceDockerLLM), nil
		}
		if runErr := tui.RunWithOptions(client, *devFlag, appRoot, switcher); runErr != nil {
			ui.PrintErrorCard("Erreur Interface TUI", runErr.Error())
			os.Exit(1)
		}
		return
	}

	// Boucle classique de secours (pipelines / redirections non-TTY)
	for {
		status, errStatus := client.GetRepoStatus()
		if errStatus != nil {
			status = nil
		}

		choice := views.ShowMainMenu(reader, client, status)

		switch choice {
		case "1":
			views.ShowCommitFlow(reader, client, status)
		case "2":
			views.ShowReleaseNotesFlow(reader, client, status)
		case "3":
			views.ShowConflictFlow(reader, client, status)
		case "4":
			views.ShowIntegrationFlow(reader, client, status)
		case "5":
			views.ShowCreatePRFlow(reader, client, status)
		case "6":
			views.ShowPRReviewFlow(reader, client, status)
		case "7":
			views.ShowConfigFlow(reader, client, status, *devFlag)
		case "8", "q", "Q":
			ui.ClearTerminal()
			fmt.Printf("\n  %s👋 Merci d'avoir utilisé Gitelligence ! À bientôt.%s\n\n", ui.Bold+ui.Cyan, ui.Reset)
			return
		}
	}
}

// handleSystemSignals annule une génération au premier signal puis quitte
// proprement le CLI lorsqu'un signal survient sans génération active.
func handleSystemSignals(signals <-chan os.Signal) {
	for range signals {
		if ui.CancelActiveGeneration() {
			continue
		}
		fmt.Print(ui.ShowCursor + ui.Reset + "\n\n  👋 Arrêt de Gitelligence. À bientôt !\n\n")
		os.Exit(0)
	}
}

// runSprintReport génère et affiche/sauvegarde un compte-rendu de sprint.
func runSprintReport(client bridge.BackendClient, appRoot string) {
	sprintNumber := *flags.SprintNumber
	if sprintNumber <= 0 {
		sprintNumber = 1
	}
	outputFile := *flags.SprintOutput

	fmt.Printf("  Génération du sprint #%d (%s → %s)...\n", sprintNumber, *flags.SprintSince, *flags.SprintUntil)

	res, err := client.GetSprintReportSync(sprintNumber, *flags.SprintSince, *flags.SprintUntil)
	if err != nil {
		ui.PrintErrorCard("Échec Sprint Report", fmt.Sprintf("Impossible de générer le compte-rendu : %v", err),
			"Vérifiez que le serveur Ollama est démarré et accessible (menu [4] Configuration)",
			"Vérifiez la validité des dates --since et --until",
		)
		os.Exit(1)
	}

	if !res.Success {
		ui.PrintErrorCard("Échec Sprint Report", res.Error,
			"Vérifiez que le serveur Ollama est démarré et accessible (menu [4] Configuration)",
			"Vérifiez la validité des dates --since et --until",
		)
		os.Exit(1)
	}

	if res.Markdown == "" {
		ui.PrintWarning("Aucun contenu généré.")
		return
	}

	if outputFile != "" {
		err := os.WriteFile(outputFile, []byte(res.Markdown), 0644)
		if err != nil {
			ui.PrintErrorCard("Échec écriture fichier", fmt.Sprintf("Impossible d'écrire dans %s : %v", outputFile, err))
			os.Exit(1)
		}
		fmt.Printf("  ✓ Sprint report sauvegardé dans %s\n", outputFile)
	} else {
		fmt.Println(res.Markdown)
	}
}
