package main

import (
	"embed"
	"flag"
	"fmt"
	"os"

	bridge "gitelligence-bridge"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Options de la ligne de commande
	devFlag := flag.Bool("dev", false, "Active le mode développement (débloque les options de mock et de simulation)")
	mockInterfaceFlag := flag.Bool("mockInterface", false, "Active le mockage complet de l'interface (mode autonome sans Git ni Python, requiert --dev)")
	mockIAFlag := flag.Bool("mockIA", false, "Active le mockage de l'IA (sans serveur Ollama, requiert --dev)")
	dockerLLMFlag := flag.Bool("docker-llm", false, "Force l'utilisation du conteneur Ollama local piloté par Docker Compose")
	repoFlag := flag.String("repo", ".", "Chemin du dépôt Git à analyser")
	appFlag := flag.String("app-dir", "", "Chemin vers l'application Gitelligence (dossier contenant le .env applicatif)")
	pythonBinFlag := flag.String("python-bin", "", "Chemin explicite vers l'interpréteur Python à utiliser (surcharge le .env et .venv)")
	serveFlag := flag.String("serve", "", "Lance un serveur HTTP local au lieu de la fenêtre native (ex: 127.0.0.1:0) pour tests E2E Playwright")
	flag.Parse()

	// Si un interpréteur Python est explicitement passé en argument, il surcharge l'environnement
	if *pythonBinFlag != "" {
		_ = os.Setenv("PYTHON_BIN", *pythonBinFlag)
	}

	// Contrôle de cohérence : les flags de mock nécessitent impérativement le mode --dev
	if (*mockInterfaceFlag || *mockIAFlag) && !*devFlag {
		fmt.Fprintf(os.Stderr, "Erreur : les options --mockInterface et --mockIA requièrent impérativement le flag --dev.\n")
		os.Exit(1)
	}

	repoRoot := *repoFlag
	appRoot := bridge.FindAppRoot(*appFlag)

	// Vérification de l'environnement Python au lancement (exactement comme le CLI)
	mockInterfaceActive := *mockInterfaceFlag || bridge.ReadMockSettingFromEnv(appRoot)
	if !mockInterfaceActive {
		report, pyErr := bridge.VerifyPythonEnvironment(appRoot)
		if pyErr != nil || (report != nil && !report.Success) {
			if pyErr != nil {
				fmt.Fprintf(os.Stderr, "⚠️ Attention (démarrage GUI) : environnement Python non validé : %s\n", pyErr.Error())
			} else if report != nil {
				if len(report.MissingDeps) > 0 {
					fmt.Fprintf(os.Stderr, "⚠️ Attention (démarrage GUI) : dépendance(s) Python manquante(s) : %v\n", report.MissingDeps)
				} else if report.AppLoadError != "" {
					fmt.Fprintf(os.Stderr, "⚠️ Attention (démarrage GUI) : erreur module backend : %s\n", report.AppLoadError)
				}
			}
			fmt.Fprintf(os.Stderr, "ℹ Vous pouvez ajuster ou vérifier votre configuration dans l'onglet 'Configuration' de la GUI.\n")
		} else if report != nil {
			fmt.Printf("✔ Environnement Python validé (%s, Python %s) : dépendances et backend opérationnels.\n", report.Mode, report.Version)
		}
	}

	// Instanciation de l'orchestrateur d'application Wails / HTTP
	app := NewApp(repoRoot, appRoot, *devFlag, *mockInterfaceFlag, *mockIAFlag, *dockerLLMFlag)

	if *serveFlag != "" {
		if err := runHTTPServer(app, assets, *serveFlag); err != nil {
			fmt.Fprintf(os.Stderr, "Erreur serveur HTTP GUI : %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := runDesktopApp(app, assets, *devFlag); err != nil {
		fmt.Fprintf(os.Stderr, "Erreur Wails : %v\n", err)
		os.Exit(1)
	}
}
