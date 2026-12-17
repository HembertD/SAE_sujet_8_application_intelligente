package cli_test

import (
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-cli/tui"
	tea "github.com/charmbracelet/bubbletea"
)

func newReadyConfigApp(t *testing.T, devMode bool, w, h int) *tui.AppModel {
	t.Helper()
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), devMode, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: w, Height: h})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "6"), 0)
	return app
}

func TestConfigHubFourPathsAndCompactTerminal(t *testing.T) {
	// Petit terminal 72x22 + navigation dans les 4 parcours
	app := newReadyConfigApp(t, true, 72, 22)
	view := stripANSI(app.View())
	if !strings.Contains(view, "Configurer l'IA") || !strings.Contains(view, "Docker Ollama") {
		t.Fatalf("les 4 parcours doivent apparaître dans le hub Configuration :\n%s", view)
	}
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "up")
	// Clic souris sur le hub
	app.Update(tea.MouseMsg{X: 10, Y: 8, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	app.Update(tea.MouseMsg{X: 10, Y: 9, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	_ = app.View()
}

func TestConfigAIWizardOllamaAndCloudFullFlow(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Ouvrir parcours 1 : Configurer l'IA (étape 1 Mode)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "Assistant Configuration IA") {
		t.Fatalf("assistant IA attendu :\n%s", out)
	}

	// Basculer Mode Ollama -> Cloud -> Ollama puis étape 2 (Connexion)
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "enter")

	// Étape 2 : naviguer entre URL et Timeout puis passer à l'étape 3 (Modèle)
	sendKey(app, "tab")
	sendKey(app, "shift+tab")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// Étape 3 : naviguer dans la liste des modèles / effort IA puis sauvegarder avec Ctrl+S
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "tab")
	sendKey(app, "right")
	sendKey(app, "left")
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	_ = app.View()

	// Tester le parcours Cloud (Entrée sur parcours 1 -> Mode Cloud -> Clé API OpenAI sk-... -> détection auto -> étape 3 -> Ctrl+S)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "down")
	sendKey(app, "enter")
	sendKey(app, "ctrl+u")
	for _, r := range "sk-testkey1234567890" {
		sendKey(app, string(r))
	}
	if out := stripANSI(app.View()); !strings.Contains(out, "OpenAI") {
		t.Fatalf("détection automatique OpenAI attendue :\n%s", out)
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "esc")
}

func TestConfigModelPickerAndManualFallback(t *testing.T) {
	app := newReadyConfigApp(t, false, 120, 36)

	// Ouvrir le sélecteur de modèle unifié [L]
	runCmdDepth(t, app, sendKey(app, "l"), 0)
	view := stripANSI(app.View())
	if !strings.Contains(view, "Saisir manuellement") {
		t.Fatalf("option saisie manuelle attendue dans le sélecteur [L] :\n%s", view)
	}

	// Filtrer avec '/' puis valider
	sendKey(app, "/")
	sendKey(app, "g")
	sendKey(app, "esc")
	sendKey(app, "down")
	sendKey(app, "up")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// Rouvrir [L], sélectionner "Saisir manuellement", taper un modèle et valider
	runCmdDepth(t, app, sendKey(app, "l"), 0)
	for i := 0; i < 10; i++ {
		sendKey(app, "down")
	}
	sendKey(app, "enter")
	for _, r := range "qwen3:0.6b" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	_ = app.View()
}

func TestConfigDockerToggleVolumesAndLogsTerminal(t *testing.T) {
	app := newReadyConfigApp(t, false, 120, 36)

	// Ouvrir parcours 2 : Docker Ollama via raccourci [D]
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	view := stripANSI(app.View())
	if !strings.Contains(view, "Docker Ollama") {
		t.Fatalf("modale Docker Ollama attendue :\n%s", view)
	}

	// Ouvrir le Terminal Docker [T], scroller, rafraîchir [R], fermer [Esc]
	runCmdDepth(t, app, sendKey(app, "t"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "Terminal Docker") {
		t.Fatalf("vue Terminal Docker Ollama attendue :\n%s", out)
	}
	sendKey(app, "down")
	sendKey(app, "up")
	runCmdDepth(t, app, sendKey(app, "r"), 0)
	sendKey(app, "esc")

	// Activer et démarrer Docker ([O])
	runCmdDepth(t, app, sendKey(app, "o"), 0)

	// Rouvrir Docker (maintenant activé) : tester le choix Garder vs Supprimer les données (-v)
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	sendKey(app, "down")
	sendKey(app, "v")
	sendKey(app, " ")
	if out := stripANSI(app.View()); !strings.Contains(out, "docker compose down") {
		t.Fatalf("choix docker compose down / down -v attendu :\n%s", out)
	}
	runCmdDepth(t, app, sendKey(app, "o"), 0)
}

func TestConfigPythonAndPrefsAndPaletteQuickActions(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Parcours 3 : Environnement Python ([P]) -> vérifier [V] -> sauvegarder [Ctrl+S]
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	runCmdDepth(t, app, sendKey(app, "v"), 0)
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	sendKey(app, "esc")

	// Parcours 4 : Préférences & Dépôt (navigation curseur 3 -> Entrée)
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	// Basculer notifications + mock UI + mock IA puis enregistrer
	sendKey(app, " ")
	sendKey(app, "down")
	sendKey(app, " ")
	sendKey(app, "down")
	sendKey(app, " ")
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)

	// Tester toutes les actions rapides de la palette Ctrl+K
	for _, query := range []string{"Ping", "Mode IA", "Choisir le modèle", "Python", "paramètres", "Docker", "raccourcis"} {
		sendKey(app, "ctrl+k")
		for _, r := range query {
			sendKey(app, string(r))
		}
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		sendKey(app, "esc")
	}
}

func TestConfigAIWizardCloudAndValidationBranches(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Ouvrir l'assistant IA (élément 0 -> Entrée)
	sendKey(app, "enter")
	// Étape 1/3 : basculer vers Cloud (Clé API) puis valider
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, " ")
	sendKey(app, "enter")

	// Étape 2/3 (Cloud) : focus 0=Key, 1=URL API, 2=Timeout, 3=Suivant, 4=Précédent
	// Vider la clé API et tester l'erreur de validation
	sendKey(app, "ctrl+u")
	sendKey(app, "tab")   // 1: URL API
	sendKey(app, "tab")   // 2: Timeout
	sendKey(app, "tab")   // 3: Suivant
	sendKey(app, "right") // 4: Précédent
	sendKey(app, "left")  // 3: Suivant
	sendKey(app, "enter") // Erreur clé vide

	// Saisir une clé OpenAI + URL API invalide -> erreur URL
	for _, r := range "sk-test-1234567890" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab") // 1: URL API
	sendKey(app, "ctrl+u")
	for _, r := range "ftp://invalide" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab")   // 2: Timeout
	sendKey(app, "tab")   // 3: Suivant
	sendKey(app, "enter") // Erreur URL API

	// Vider URL API + saisir timeout invalide -> erreur timeout
	sendKey(app, "ctrl+u")
	sendKey(app, "tab") // 2: Timeout
	sendKey(app, "ctrl+u")
	for _, r := range "abc" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab")   // 3: Suivant
	sendKey(app, "enter") // Erreur timeout

	// Corriger le timeout puis passer à l'étape 3/3 (proceedToAIModelsStep)
	sendKey(app, "ctrl+u")
	for _, r := range "120" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab") // 3: Suivant
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// En étape 3/3 : tester navigation liste / effort / saisie manuelle
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "right")
	sendKey(app, "left")
	// Descendre jusqu'à "Saisir manuellement"
	for i := 0; i < 12; i++ {
		sendKey(app, "down")
	}
	sendKey(app, "enter") // Passe en mode manuel

	// En mode manuel : tester modèle vide -> erreur submitAIWizard
	sendKey(app, "ctrl+u")
	sendKey(app, "ctrl+s")

	// Saisir un modèle, naviguer sur Effort / Enregistrer / Précédent
	for _, r := range "gpt-4o-mini" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab") // 1: Effort
	sendKey(app, "right")
	sendKey(app, "left")
	sendKey(app, "tab")   // 2: Enregistrer
	sendKey(app, "right") // 3: Précédent
	sendKey(app, "left")  // 2: Enregistrer
	runCmdDepth(t, app, sendKey(app, " "), 0)
}

func TestConfigAIWizardOllamaNavigationAndBack(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Ouvrir l'assistant IA en mode Ollama
	sendKey(app, "enter")
	sendKey(app, "up")
	sendKey(app, "enter")

	// Étape 2/3 Ollama : 0=URL, 1=Timeout, 2=Suivant, 3=Précédent
	sendKey(app, "ctrl+u") // vide URL
	sendKey(app, "tab")    // 1: Timeout
	sendKey(app, "ctrl+u") // vide Timeout
	sendKey(app, "shift+tab")
	for _, r := range "http://127.0.0.1:11434" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter") // passe au champ suivant (Timeout)
	for _, r := range "300" {
		sendKey(app, string(r))
	}
	sendKey(app, "tab")   // 2: Suivant
	sendKey(app, "right") // 3: Précédent
	sendKey(app, "enter") // retour étape 0

	// Re-entrer en étape 2 puis aller en étape 3 et revenir avec backspace
	sendKey(app, "enter")
	sendKey(app, "tab")
	sendKey(app, "tab")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "backspace")
	sendKey(app, "esc")
}

func TestConfigModelPickerManualInputAndDockerKeyboard(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// 1. Model picker [L] : descendre jusqu'à "Saisir manuellement", tester vide puis valide
	runCmdDepth(t, app, sendKey(app, "l"), 0)
	for i := 0; i < 15; i++ {
		sendKey(app, "down")
	}
	sendKey(app, "enter") // ouvre saisie manuelle
	sendKey(app, "ctrl+u")
	sendKey(app, "enter") // modèle vide -> erreur
	for _, r := range "llama3.2:3b" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// 2. Docker modal [D] : navigation boutons (left/right/tab) + terminal [T] + retour
	runCmdDepth(t, app, sendKey(app, "d"), 0)
	for _, k := range []string{"tab", "right", "left", "down", "up"} {
		sendKey(app, k)
	}
	runCmdDepth(t, app, sendKey(app, "t"), 0)
	_ = app.View()
	sendKey(app, "esc")
	sendKey(app, "esc")

	// 3. Python [P] : chemin inexistant -> erreur, puis chemin vide -> auto .venv
	runCmdDepth(t, app, sendKey(app, "p"), 0)
	sendKey(app, "ctrl+u")
	for _, r := range "/chemin/inexistant/python999" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	sendKey(app, "ctrl+u")
	runCmdDepth(t, app, sendKey(app, "ctrl+s"), 0)
	sendKey(app, "esc")

	// 4. Préférences : navigation jusqu'au bouton Annuler puis Enregistrer via Entrée
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	for i := 0; i < 5; i++ {
		sendKey(app, "tab")
	}
	sendKey(app, "right")
	sendKey(app, "enter") // Annuler ou Enregistrer
	sendKey(app, "esc")
}
