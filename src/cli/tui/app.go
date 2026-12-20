package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	"gitelligence-cli/version"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// RepoSwitcherFunc instancie un nouveau BackendClient ciblant un autre répertoire (--repo).
type RepoSwitcherFunc func(repoPath string) (bridge.BackendClient, error)

// AppModel est le modèle racine Bubble Tea de Gitelligence (style OpenCode / Antigravity).
// Il orchestre une barre de statut supérieure minimale, un workbench d'accueil centré,
// les studios métier en onglets, une palette de commandes flottante (Ctrl+K),
// le changement de dépôt à chaud (Ctrl+O) et une télémétrie Git/IA en continu.
type AppModel struct {
	client       bridge.BackendClient
	devMode      bool
	appRoot      string
	repoSwitcher RepoSwitcherFunc

	width  int
	height int

	theme  theme.Theme
	styles theme.Styles

	status        *models.RepoStatus
	cfg           *models.ConfigResponse
	dockerStatus  *models.DockerStatusResponse
	ollamaPing    *models.PingResponse
	recentCommits []models.CommitItem

	homeCursor    int // 0:Commit, 1:ReleaseNotes, 2:Conflicts, 3:MergeRebase, 4:Sprint, 5:CreatePR, 6:ReviewPR, 7:Config
	activeTab     int // -1 = accueil workbench, 0..7 = studio actif
	showHelp      bool
	showRepoModal bool
	repoInput     textinput.Model
	repoModalErr  string
	quitting      bool

	palette components.PaletteModel

	toastText    string
	toastIsErr   bool
	busyPopupMsg string
	genSpinTick  int

	commitView   CommitModel
	rnView       ReleaseNotesModel
	conflictView ConflictModel
	configView   ConfigModel
	mergeView    MergeModel
	sprintView   SprintReportModel
	prView       PRModel
	prReviewView PRReviewModel
}

// NewApp initialise l'application TUI complète avec la palette Antigravity Cobalt.
func NewApp(client bridge.BackendClient, devMode bool) *AppModel {
	return NewAppWithAppRoot(client, devMode, "")
}

// NewAppWithAppRoot initialise l'application TUI en propageant la racine applicative (--app-dir).
func NewAppWithAppRoot(client bridge.BackendClient, devMode bool, appRoot string) *AppModel {
	th := theme.Default()
	st := theme.NewStyles(th)

	cfgView := newConfigModel(client, devMode, st)
	cfgView.SetAppRoot(appRoot)

	ri := textinput.New()
	ri.Placeholder = "/chemin/vers/depot/git (ou ~/projet)"
	ri.CharLimit = 260
	ri.Width = 56
	ri.Prompt = "› "

	app := &AppModel{
		client:       client,
		devMode:      devMode,
		appRoot:      appRoot,
		width:        120,
		height:       36,
		theme:        th,
		styles:       st,
		homeCursor:   0,
		activeTab:    -1,
		repoInput:    ri,
		palette:      components.NewPalette(buildPaletteCommands()),
		commitView:   newCommitModel(client, st),
		rnView:       newReleaseNotesModel(client, st),
		conflictView: newConflictModel(client, st),
		configView:   cfgView,
		mergeView:    newMergeModel(client, st),
		sprintView:   newSprintReportModel(client, st),
		prView:       newPRModel(client, st),
		prReviewView: newPRReviewModel(client, st),
	}
	app.repoSwitcher = app.defaultRepoSwitcher
	app.commitView.SetGenerationBusyCheck(app.isAnyGenerating)
	app.rnView.SetGenerationBusyCheck(app.isAnyGenerating)
	app.conflictView.SetGenerationBusyCheck(app.isAnyGenerating)
	app.configView.SetGenerationBusyCheck(app.isAnyGenerating)
	app.sprintView.SetGenerationBusyCheck(app.isAnyGenerating)
	app.prView.SetGenerationBusyCheck(app.isAnyGenerating)
	app.prReviewView.SetGenerationBusyCheck(app.isAnyGenerating)
	return app
}

var genSpinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (a *AppModel) genSpinnerFrame() string {
	return genSpinnerFrames[a.genSpinTick%len(genSpinnerFrames)]
}

func (a *AppModel) activeGeneratingTab() int {
	if a.commitView.IsGenerating() {
		return 0
	}
	if a.rnView.IsGenerating() {
		return 1
	}
	if a.conflictView.IsGenerating() {
		return 2
	}
	if a.sprintView.IsGenerating() {
		return 4
	}
	if a.prReviewView.IsGenerating() {
		return 6
	}
	if a.prView.IsGenerating() {
		return 7
	}
	return -1
}

func (a *AppModel) isTabGenerating(idx int) bool {
	switch idx {
	case 0:
		return a.commitView.IsGenerating()
	case 1:
		return a.rnView.IsGenerating()
	case 2:
		return a.conflictView.IsGenerating()
	case 4:
		return a.sprintView.IsGenerating()
	case 6:
		return a.prReviewView.IsGenerating()
	case 7:
		return a.prView.IsGenerating()
	default:
		return false
	}
}

func (a *AppModel) isAnyGenerating() bool {
	return a.activeGeneratingTab() >= 0
}

// SetRepoSwitcher configure le fournisseur de BackendClient utilisé lors du changement de dépôt (Ctrl+O).
func (a *AppModel) SetRepoSwitcher(fn RepoSwitcherFunc) {
	if fn != nil {
		a.repoSwitcher = fn
	}
}

// Run démarre l'application plein écran Bubble Tea (Alt-Screen + souris).
func Run(client bridge.BackendClient, devMode bool) error {
	return RunWithAppRoot(client, devMode, "")
}

// RunWithAppRoot démarre l'application plein écran en conservant le chemin appRoot.
func RunWithAppRoot(client bridge.BackendClient, devMode bool, appRoot string) error {
	return RunWithOptions(client, devMode, appRoot, nil)
}

// RunWithOptions démarre l'application plein écran avec appRoot et un switcher de dépôt personnalisé.
func RunWithOptions(client bridge.BackendClient, devMode bool, appRoot string, switcher RepoSwitcherFunc) error {
	app := NewAppWithAppRoot(client, devMode, appRoot)
	if switcher != nil {
		app.SetRepoSwitcher(switcher)
	}
	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err := p.Run()
	return err
}

// ResolveDirectoryPath normalise un chemin saisi (supporte ~) et vérifie qu'il pointe vers un dossier.
func ResolveDirectoryPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("veuillez saisir un chemin de dossier")
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if trimmed == "~" {
				trimmed = home
			} else {
				trimmed = filepath.Join(home, trimmed[2:])
			}
		}
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("chemin invalide : %w", err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return "", fmt.Errorf("dossier introuvable : %s", absPath)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("ce chemin n'est pas un dossier : %s", absPath)
	}
	return absPath, nil
}

func (a *AppModel) defaultRepoSwitcher(raw string) (bridge.BackendClient, error) {
	absPath, err := ResolveDirectoryPath(raw)
	if err != nil {
		return nil, err
	}
	mockUI := a.client != nil && a.client.IsMock()
	dockerLLM := a.client != nil && a.client.IsDockerLLM()
	mockAI := a.cfg != nil && a.cfg.MockAI
	return bridge.NewBackendClientWithAppRoot(absPath, a.appRoot, mockUI, mockAI, dockerLLM), nil
}

// ActiveThemeID retourne l'identifiant du thème actif.
func (a *AppModel) ActiveThemeID() string {
	return a.theme.ID
}

// SetTheme applique immédiatement un nouveau thème TrueColor à toute l'application et ses studios.
func (a *AppModel) SetTheme(id string) {
	a.theme = theme.ByID(id)
	a.styles = theme.NewStyles(a.theme)
	a.commitView.SetStyles(a.styles)
	a.rnView.SetStyles(a.styles)
	a.conflictView.SetStyles(a.styles)
	a.configView.SetStyles(a.styles)
	a.mergeView.SetStyles(a.styles)
	a.sprintView.SetStyles(a.styles)
	a.prView.SetStyles(a.styles)
	a.prReviewView.SetStyles(a.styles)
}

func buildPaletteCommands() []components.Command {
	cmds := []components.Command{
		{ID: "nav:commit", Category: "Navigation", Title: "Ouvrir Commit IA", Description: "Analyser le diff et générer un message", Shortcut: "1"},
		{ID: "nav:release", Category: "Navigation", Title: "Ouvrir Release Notes", Description: "Explorer les commits et générer un changelog", Shortcut: "2"},
		{ID: "nav:conflicts", Category: "Navigation", Title: "Ouvrir Conflits Git", Description: "Résoudre les conflits section par section", Shortcut: "3"},
		{ID: "nav:merge", Category: "Navigation", Title: "Ouvrir Merge / Rebase", Description: "Fusionner ou rebaser une branche avec diagnostic", Shortcut: "4"},
		{ID: "nav:sprint", Category: "Navigation", Title: "Ouvrir Compte-rendu Sprint", Description: "Générer un compte-rendu Scrum sur une période Git", Shortcut: "5"},
		{ID: "nav:pr-create", Category: "Navigation", Title: "Ouvrir Créer une PR", Description: "Générer et créer une Pull Request via gh", Shortcut: "6"},
		{ID: "nav:pr-review", Category: "Navigation", Title: "Ouvrir Review PR", Description: "Analyser une PR ou une comparaison de branches", Shortcut: "7"},
		{ID: "nav:config", Category: "Navigation", Title: "Ouvrir Configuration", Description: "Modèles IA, .env, Docker, Python et thèmes", Shortcut: "8"},
		{ID: "nav:home", Category: "Navigation", Title: "Revenir à l'accueil Workbench", Description: "Afficher le tableau de bord principal", Shortcut: "Esc"},
		{ID: "repo:change", Category: "Git", Title: "Changer de dossier / dépôt (--repo)", Description: "Cibler un autre répertoire Git à chaud", Shortcut: "Ctrl+O"},
		{ID: "cfg:ping", Category: "IA & Modèles", Title: "Tester connexion IA (Ping)", Description: "Mesurer la latence et lister les modèles", Shortcut: "T"},
		{ID: "cfg:provider", Category: "IA & Modèles", Title: "Mode IA : Ollama ou Clé API Cloud", Description: "Basculer Ollama / OpenAI / Anthropic / Gemini…", Shortcut: "F"},
		{ID: "cfg:models", Category: "IA & Modèles", Title: "Choisir le modèle IA", Description: "Sélecteur flou des modèles disponibles", Shortcut: "L"},
		{ID: "cfg:python", Category: "Runtime", Title: "Vérifier l'environnement Python", Description: "Contrôler .venv, dépendances et backend", Shortcut: "P"},
		{ID: "cfg:env", Category: "Configuration", Title: "Éditer les paramètres (.env)", Description: "URL Ollama, modèle, timeout, notifications", Shortcut: "M"},
		{ID: "cfg:docker", Category: "Infra", Title: "Gérer le conteneur Docker Ollama", Description: "Activer, démarrer ou arrêter le LLM local", Shortcut: "D"},
		{ID: "app:help", Category: "Aide", Title: "Afficher les raccourcis clavier", Description: "Ouvrir l'aide contextuelle", Shortcut: "?"},
		{ID: "app:quit", Category: "Session", Title: "Quitter Gitelligence", Description: "Fermer proprement le TUI", Shortcut: "q"},
	}
	return cmds
}

func (a *AppModel) Init() tea.Cmd {
	return tea.Batch(
		loadRepoStatusCmd(a.client),
		loadConfigCmd(a.client),
		loadDockerStatusCmd(a.client),
		probeOllamaCmd(a.client),
		loadRecentCommitsCmd(a.client, 4),
	)
}

func (a *AppModel) syncSizes() {
	// Laisse 1 ligne top bar, 1 ligne onglets éventuelle (2 lignes) et 1 ligne footer
	tabRows := 0
	if a.activeTab >= 0 {
		tabRows = 2
	}
	bodyH := maxInt(14, a.height-4-tabRows)
	contentW := maxInt(48, a.width-4)
	contentH := maxInt(10, bodyH-2)

	a.commitView.SetSize(contentW, contentH)
	a.rnView.SetSize(contentW, contentH)
	a.conflictView.SetSize(contentW, contentH)
	a.configView.SetSize(contentW, contentH)
	a.mergeView.SetSize(contentW, contentH)
	a.sprintView.SetSize(contentW, contentH)
	a.prView.SetSize(contentW, contentH)
	a.prReviewView.SetSize(contentW, contentH)
}

func (a *AppModel) openTab(idx int) tea.Cmd {
	if idx < 0 || idx > 7 {
		return nil
	}
	if a.activeTab == idx {
		return nil
	}
	a.homeCursor = homePositionForTab(idx)
	a.activeTab = idx
	a.syncSizes()

	switch idx {
	case 0:
		if a.commitView.HasActiveSession() {
			return nil
		}
		return a.commitView.Start(a.status)
	case 1:
		if a.rnView.HasActiveSession() {
			return nil
		}
		return a.rnView.Start()
	case 2:
		if a.status != nil {
			a.conflictView.SetRepoPath(a.status.RepoPath)
		}
		if a.conflictView.HasActiveSession() {
			return nil
		}
		return a.conflictView.Start()
	case 3:
		if a.mergeView.HasActiveSession() {
			return nil
		}
		return a.mergeView.Start(a.status)
	case 4:
		if a.sprintView.HasActiveSession() {
			return nil
		}
		return a.sprintView.Start()
	case 5:
		a.configView.SetInitialState(a.cfg, a.dockerStatus)
		a.configView.SetOllamaPing(a.ollamaPing)
		return a.configView.Init()
	case 6:
		if a.prReviewView.HasActiveSession() {
			return nil
		}
		return a.prReviewView.Start()
	case 7:
		if a.prView.HasActiveSession() {
			return nil
		}
		return a.prView.Start()
	}
	return nil
}

// homeTabIndex associe une position visuelle de la grille (0..7, avec Configuration en dernier)
// à l'indice interne de l'onglet correspondant.
func homeTabIndex(position int) int {
	switch position {
	case 5:
		return 7 // Créer une PR
	case 6:
		return 6 // Review PR
	case 7:
		return 5 // Configuration (toujours dernier)
	default:
		return position
	}
}

func homePositionForTab(tab int) int {
	switch tab {
	case 5:
		return 7
	case 6:
		return 6
	case 7:
		return 5
	default:
		return tab
	}
}

func (a *AppModel) goHome() tea.Cmd {
	a.activeTab = -1
	a.syncSizes()
	return tea.Batch(
		loadRepoStatusCmd(a.client),
		loadConfigCmd(a.client),
		loadDockerStatusCmd(a.client),
		probeOllamaCmd(a.client),
		loadRecentCommitsCmd(a.client, 4),
	)
}

func (a *AppModel) showToast(text string, isErr bool) tea.Cmd {
	a.toastText = text
	a.toastIsErr = isErr
	return clearToastAfterCmd(4 * time.Second)
}

func (a *AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		a.syncSizes()
		return a, nil

	case repoStatusMsg:
		if msg.err == nil {
			a.status = msg.status
			if msg.status != nil {
				a.conflictView.SetRepoPath(msg.status.RepoPath)
			}
		}
		return a, nil

	case configLoadedMsg:
		if msg.err == nil && msg.cfg != nil {
			a.cfg = msg.cfg
		}
		cmd, _ := a.configView.Update(msg)
		return a, cmd

	case dockerStatusMsg:
		if msg.err == nil {
			a.dockerStatus = msg.status
		}
		cmd, _ := a.configView.Update(msg)
		return a, cmd

	case startupPingMsg:
		if msg.err == nil && msg.ping != nil {
			a.ollamaPing = msg.ping
			a.configView.SetOllamaPing(msg.ping)
		}
		return a, nil

	case pingOllamaDoneMsg:
		if msg.err == nil && msg.ping != nil {
			a.ollamaPing = msg.ping
		} else if msg.err != nil {
			a.ollamaPing = &models.PingResponse{Reachable: false, Error: msg.err.Error()}
		}
		cmd, _ := a.configView.Update(msg)
		return a, cmd

	case recentCommitsMsg:
		if msg.err == nil && msg.resp != nil && msg.resp.Success {
			a.recentCommits = msg.resp.Commits
		}
		return a, nil

	case openRepoModalMsg:
		if a.isAnyGenerating() {
			a.busyPopupMsg = "Impossible de changer de dépôt tant qu'une génération IA est en cours."
			return a, nil
		}
		a.openRepoModal()
		return a, nil

	case generationBusyPopupMsg:
		a.busyPopupMsg = msg.detail
		return a, nil

	case animTickMsg:
		if genTab := a.activeGeneratingTab(); genTab >= 0 {
			a.genSpinTick++
			var cmd tea.Cmd
			switch genTab {
			case 0:
				cmd, _ = a.commitView.Update(msg)
			case 1:
				cmd, _ = a.rnView.Update(msg)
			case 2:
				cmd, _ = a.conflictView.Update(msg)
			case 4:
				cmd, _ = a.sprintView.Update(msg)
			case 6:
				cmd, _ = a.prReviewView.Update(msg)
			case 7:
				cmd, _ = a.prView.Update(msg)
			}
			return a, cmd
		}
		return a, nil

	case core.StreamEvent[models.GenerationProgress]:
		if genTab := a.activeGeneratingTab(); genTab >= 0 {
			var cmd tea.Cmd
			switch genTab {
			case 0:
				cmd, _ = a.commitView.Update(msg)
			case 1:
				cmd, _ = a.rnView.Update(msg)
			case 2:
				cmd, _ = a.conflictView.Update(msg)
			case 4:
				cmd, _ = a.sprintView.Update(msg)
			case 6:
				cmd, _ = a.prReviewView.Update(msg)
			case 7:
				cmd, _ = a.prView.Update(msg)
			}
			return a, cmd
		}
		return a, nil

	case commitGeneratedMsg:
		cmd, _ := a.commitView.Update(msg)
		if a.activeTab != 0 && !isGenerationCanceledErr(msg.err) {
			if msg.err == nil && msg.proposal != nil && msg.proposal.Success {
				return a, tea.Batch(cmd, a.showToast("✓ Message de commit IA prêt ([1] Commit IA)", false))
			}
			return a, tea.Batch(cmd, a.showToast("Erreur lors de la génération du commit ([1] Commit IA)", true))
		}
		return a, cmd

	case releaseNotesGeneratedMsg:
		cmd, _ := a.rnView.Update(msg)
		if a.activeTab != 1 && !isGenerationCanceledErr(msg.err) {
			if msg.err == nil && msg.resp != nil && msg.resp.Success {
				return a, tea.Batch(cmd, a.showToast("✓ Release Notes prêtes ([2] Release Notes)", false))
			}
			return a, tea.Batch(cmd, a.showToast("Erreur lors de la génération des Release Notes ([2])", true))
		}
		return a, cmd

	case sprintReportGeneratedMsg:
		cmd, _ := a.sprintView.Update(msg)
		if a.activeTab != 4 && !isGenerationCanceledErr(msg.err) {
			if msg.err == nil && msg.resp != nil && msg.resp.Success {
				return a, tea.Batch(cmd, a.showToast("✓ Compte-rendu de sprint prêt ([5] Sprint)", false))
			}
			return a, tea.Batch(cmd, a.showToast("Erreur lors de la génération du sprint ([5])", true))
		}
		return a, cmd

	case sprintReportSavedMsg:
		cmd, _ := a.sprintView.Update(msg)
		return a, cmd

	case reviewTargetsLoadedMsg:
		cmd, _ := a.prReviewView.Update(msg)
		return a, cmd

	case prReviewGeneratedMsg:
		cmd, _ := a.prReviewView.Update(msg)
		if a.activeTab != 6 && !isGenerationCanceledErr(msg.err) {
			if msg.err == nil && msg.review != nil && msg.review.Success {
				return a, tea.Batch(cmd, a.showToast("✓ Review PR prête ([7] Review PR)", false))
			}
			return a, tea.Batch(cmd, a.showToast("Échec de la review PR ([7] Review PR)", true))
		}
		return a, cmd

	case prReviewSavedMsg:
		cmd, _ := a.prReviewView.Update(msg)
		return a, cmd

	case prReviewPublishedMsg:
		cmd, _ := a.prReviewView.Update(msg)
		return a, cmd

	case prBranchesLoadedMsg, prPushDoneMsg, prCreatedMsg:
		cmd, _ := a.prView.Update(msg)
		return a, cmd

	case prGeneratedMsg:
		cmd, _ := a.prView.Update(msg)
		if a.activeTab != 7 && !isGenerationCanceledErr(msg.err) {
			if msg.err == nil && msg.proposal != nil && msg.proposal.Success {
				return a, tea.Batch(cmd, a.showToast("✓ Pull Request prête ([6] Créer une PR)", false))
			}
			return a, tea.Batch(cmd, a.showToast("Échec de la génération PR ([6] Créer une PR)", true))
		}
		return a, cmd

	case conflictResolvedMsg:
		cmd, _ := a.conflictView.Update(msg)
		if a.activeTab != 2 && !isGenerationCanceledErr(msg.err) {
			if msg.err == nil && msg.proposal != nil && msg.proposal.Success {
				return a, tea.Batch(cmd, a.showToast("✓ Proposition de résolution prête ([3] Conflits)", false))
			}
			return a, tea.Batch(cmd, a.showToast("Erreur lors de la résolution IA ([3] Conflits)", true))
		}
		return a, cmd

	case toastMsg:
		return a, a.showToast(msg.text, msg.isError)

	case clearToastMsg:
		a.toastText = ""
		a.toastIsErr = false
		return a, nil

	case tea.MouseMsg:
		return a.handleMouse(msg)

	case openConflictsFromMergeMsg:
		a.activeTab = 2
		a.homeCursor = 2
		a.syncSizes()
		if a.status != nil {
			a.conflictView.SetRepoPath(a.status.RepoPath)
		}
		return a, a.conflictView.Start()

	case openCommitFromMergeMsg:
		a.activeTab = 0
		a.homeCursor = 0
		a.syncSizes()
		return a, a.commitView.Start(a.status)

	case tea.KeyMsg:
		return a.handleKey(msg)
	}

	// Routage des messages asynchrones vers le studio actif
	var cmd tea.Cmd
	var back bool
	switch a.activeTab {
	case 0:
		cmd, back = a.commitView.Update(msg)
	case 1:
		cmd, back = a.rnView.Update(msg)
	case 2:
		cmd, back = a.conflictView.Update(msg)
	case 3:
		cmd, back = a.mergeView.Update(msg)
	case 4:
		cmd, back = a.sprintView.Update(msg)
	case 5:
		cmd, back = a.configView.Update(msg)
	case 6:
		cmd, back = a.prReviewView.Update(msg)
	case 7:
		cmd, back = a.prView.Update(msg)
	}
	if back {
		return a, tea.Batch(cmd, a.goHome())
	}
	return a, cmd
}

func (a *AppModel) openRepoModal() {
	a.showRepoModal = true
	a.repoModalErr = ""
	cur := ""
	if a.status != nil && a.status.RepoPath != "" {
		cur = a.status.RepoPath
	}
	a.repoInput.SetValue(cur)
	a.repoInput.CursorEnd()
	a.repoInput.Focus()
}

func (a *AppModel) applyRepoChange(raw string) tea.Cmd {
	if a.repoSwitcher == nil {
		a.repoModalErr = "Changement de dépôt indisponible."
		return nil
	}
	newClient, err := a.repoSwitcher(raw)
	if err != nil {
		a.repoModalErr = err.Error()
		return nil
	}
	a.client = newClient
	a.commitView.SetClient(newClient)
	a.rnView.SetClient(newClient)
	a.conflictView.SetClient(newClient)
	a.configView.SetClient(newClient)
	a.mergeView.SetClient(newClient)
	a.sprintView.SetClient(newClient)
	a.prView.SetClient(newClient)
	a.prReviewView.SetClient(newClient)

	a.status = nil
	a.recentCommits = nil
	a.showRepoModal = false
	a.repoModalErr = ""
	a.repoInput.Blur()

	label := filepath.Base(strings.TrimSpace(raw))
	if label == "" || label == "." {
		label = strings.TrimSpace(raw)
	}
	return tea.Batch(a.goHome(), a.showToast("Dépôt cible : "+label, false))
}

func (a *AppModel) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if a.busyPopupMsg != "" {
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			a.busyPopupMsg = ""
		}
		return a, nil
	}
	if a.palette.IsOpen() || a.showHelp || a.showRepoModal {
		return a, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		// Clic sur le badge ⌘K Palette en haut à droite
		if msg.Y == 0 && msg.X >= maxInt(0, a.width-16) {
			a.palette.Open()
			return a, nil
		}
		// Clic sur la barre d'onglets en haut d'un studio (ligne 2)
		if a.activeTab >= 0 && msg.Y == 2 {
			if idx, ok := a.hitTestTabStrip(msg.X); ok {
				if idx == len(tabStripItems()) {
					return a, a.goHome()
				}
				return a, a.openTab(idx)
			}
		}
		// Clic sur les cartes de l'accueil
		if a.activeTab < 0 {
			if idx, ok := a.hitTestHomeCard(msg.X, msg.Y); ok {
				return a, a.openTab(homeTabIndex(idx))
			}
		}
	}

	// Propagation des événements souris (molette / clic) au studio actif
	if a.activeTab >= 0 {
		var cmd tea.Cmd
		switch a.activeTab {
		case 0:
			cmd, _ = a.commitView.Update(msg)
		case 1:
			cmd, _ = a.rnView.Update(msg)
		case 2:
			cmd, _ = a.conflictView.Update(msg)
		case 3:
			cmd, _ = a.mergeView.Update(msg)
		case 4:
			cmd, _ = a.sprintView.Update(msg)
		case 5:
			cmd, _ = a.configView.Update(msg)
		case 6:
			cmd, _ = a.prReviewView.Update(msg)
		case 7:
			cmd, _ = a.prView.Update(msg)
		}
		return a, cmd
	}
	return a, nil
}

func (a *AppModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if k == "ctrl+c" {
		cancelBackendGeneration(a.client)
		a.quitting = true
		return a, tea.Quit
	}

	// Popup modale d'erreur : génération IA en cours
	if a.busyPopupMsg != "" {
		if k == "esc" || k == "enter" || k == " " || k == "q" {
			a.busyPopupMsg = ""
		}
		return a, nil
	}

	// Modale de changement de dépôt (Ctrl+O)
	if a.showRepoModal {
		switch k {
		case "esc":
			a.showRepoModal = false
			a.repoModalErr = ""
			a.repoInput.Blur()
			return a, nil
		case "enter":
			return a, a.applyRepoChange(a.repoInput.Value())
		}
		var cmd tea.Cmd
		a.repoInput, cmd = a.repoInput.Update(msg)
		return a, cmd
	}

	// Modale d'aide flottante
	if a.showHelp {
		if k == "?" || k == "esc" || k == "enter" || k == "q" {
			a.showHelp = false
		}
		return a, nil
	}

	// Palette de commandes flottante (Ctrl+K)
	if a.palette.IsOpen() {
		selectedID, closed, cmd := a.palette.Update(msg)
		if closed && selectedID != "" {
			return a, tea.Batch(cmd, a.executePaletteCommand(selectedID))
		}
		return a, cmd
	}

	// Raccourcis globaux disponibles hors saisie bloquante
	isBlocking := a.isActiveStudioBlocking()
	if !isBlocking {
		switch k {
		case "ctrl+k":
			a.palette.Open()
			return a, nil
		case "ctrl+o":
			if a.isAnyGenerating() {
				a.busyPopupMsg = "Impossible de changer de dépôt tant qu'une génération IA est en cours."
				return a, nil
			}
			a.openRepoModal()
			return a, nil
		case "?":
			a.showHelp = true
			return a, nil
		}
	}

	// Navigation sur l'écran d'accueil Workbench
	if a.activeTab < 0 {
		switch k {
		case "q", "Q":
			a.quitting = true
			return a, tea.Quit
		case "/":
			a.palette.Open()
			return a, nil
		case "1":
			return a, a.openTab(0)
		case "2":
			return a, a.openTab(1)
		case "3":
			return a, a.openTab(2)
		case "4":
			return a, a.openTab(3)
		case "5":
			return a, a.openTab(4)
		case "6":
			return a, a.openTab(7)
		case "7":
			return a, a.openTab(6)
		case "8":
			return a, a.openTab(5)
		case "up", "k":
			if !a.isHomeCompact() && a.homeCursor >= 2 {
				a.homeCursor -= 2
			} else if a.homeCursor > 0 {
				a.homeCursor--
			}
		case "down", "j":
			if !a.isHomeCompact() && a.homeCursor <= 5 {
				a.homeCursor += 2
			} else if a.homeCursor < 7 {
				a.homeCursor++
			}
		case "left", "h":
			if a.homeCursor > 0 {
				a.homeCursor--
			}
		case "right", "l":
			if a.homeCursor < 7 {
				a.homeCursor++
			}
		case "tab":
			a.homeCursor = (a.homeCursor + 1) % 8
		case "enter":
			return a, a.openTab(homeTabIndex(a.homeCursor))
		}
		return a, nil
	}

	// Navigation rapide entre onglets depuis un studio (si pas dans une modale/champ)
	if !isBlocking {
		switch k {
		case "1", "alt+1":
			return a, a.openTab(0)
		case "2", "alt+2":
			return a, a.openTab(1)
		case "3", "alt+3":
			return a, a.openTab(2)
		case "4", "alt+4":
			return a, a.openTab(3)
		case "5", "alt+5":
			return a, a.openTab(4)
		case "6", "alt+6":
			return a, a.openTab(7)
		case "7", "alt+7":
			return a, a.openTab(6)
		case "8", "alt+8":
			return a, a.openTab(5)
		case "alt+0":
			return a, a.goHome()
		}
	}

	var cmd tea.Cmd
	var back bool
	switch a.activeTab {
	case 0:
		cmd, back = a.commitView.Update(msg)
	case 1:
		cmd, back = a.rnView.Update(msg)
	case 2:
		cmd, back = a.conflictView.Update(msg)
	case 3:
		cmd, back = a.mergeView.Update(msg)
	case 4:
		cmd, back = a.sprintView.Update(msg)
	case 5:
		cmd, back = a.configView.Update(msg)
	case 6:
		cmd, back = a.prReviewView.Update(msg)
	case 7:
		cmd, back = a.prView.Update(msg)
	}
	if back {
		return a, tea.Batch(cmd, a.goHome())
	}
	return a, cmd
}

func (a *AppModel) isActiveStudioBlocking() bool {
	switch a.activeTab {
	case 0:
		return a.commitView.IsBlockingModal()
	case 1:
		return a.rnView.IsBlockingModal()
	case 2:
		return a.conflictView.IsBlockingModal()
	case 3:
		return a.mergeView.IsBlockingModal()
	case 4:
		return a.sprintView.IsBlockingModal()
	case 5:
		return a.configView.IsBlockingModal()
	case 6:
		return a.prReviewView.IsBlockingModal()
	case 7:
		return a.prView.IsBlockingModal()
	default:
		return false
	}
}

func (a *AppModel) executePaletteCommand(id string) tea.Cmd {
	switch id {
	case "nav:home":
		return a.goHome()
	case "nav:commit":
		return a.openTab(0)
	case "nav:release":
		return a.openTab(1)
	case "nav:conflicts":
		return a.openTab(2)
	case "nav:merge":
		return a.openTab(3)
	case "nav:sprint":
		return a.openTab(4)
	case "nav:config":
		return a.openTab(5)
	case "nav:pr-review":
		return a.openTab(6)
	case "nav:pr-create":
		return a.openTab(7)
	case "repo:change":
		if a.isAnyGenerating() {
			a.busyPopupMsg = "Impossible de changer de dépôt tant qu'une génération IA est en cours."
			return nil
		}
		a.openRepoModal()
		return nil
	case "cfg:ping":
		cmd := a.openTab(5)
		trig, _ := a.configView.TriggerQuickAction("ping")
		return tea.Batch(cmd, trig)
	case "cfg:provider":
		cmd := a.openTab(5)
		trig, _ := a.configView.TriggerQuickAction("provider")
		return tea.Batch(cmd, trig)
	case "cfg:models":
		cmd := a.openTab(5)
		trig, _ := a.configView.TriggerQuickAction("models")
		return tea.Batch(cmd, trig)
	case "cfg:python":
		cmd := a.openTab(5)
		trig, _ := a.configView.TriggerQuickAction("python")
		return tea.Batch(cmd, trig)
	case "cfg:env":
		cmd := a.openTab(5)
		trig, _ := a.configView.TriggerQuickAction("env")
		return tea.Batch(cmd, trig)
	case "cfg:docker":
		cmd := a.openTab(5)
		trig, _ := a.configView.TriggerQuickAction("docker")
		return tea.Batch(cmd, trig)
	case "app:help":
		a.showHelp = true
		return nil
	case "app:quit":
		a.quitting = true
		return tea.Quit
	}
	return nil
}

func (a *AppModel) View() string {
	if a.quitting {
		return "\n  ◆ Merci d'avoir utilisé Gitelligence. À bientôt.\n\n"
	}

	w := maxInt(72, a.width)
	h := maxInt(20, a.height)

	topBar := a.renderTopBar(w)
	footer := a.renderFooterBar(w)

	var tabStrip string
	if a.activeTab >= 0 {
		tabStrip = a.renderTabStrip(w)
	}

	usedH := lipgloss.Height(topBar) + lipgloss.Height(footer) + lipgloss.Height(tabStrip)
	bodyH := maxInt(10, h-usedH)

	var body string
	if a.activeTab < 0 {
		body = a.renderHomeWorkbench(w, bodyH)
	} else {
		body = a.renderActiveStudio(w, bodyH)
	}

	var frame string
	if tabStrip != "" {
		frame = lipgloss.JoinVertical(lipgloss.Left, topBar, tabStrip, body, footer)
	} else {
		frame = lipgloss.JoinVertical(lipgloss.Left, topBar, body, footer)
	}

	// Superposition ANSI flottante pour la popup bloquante, la palette, la modale dépôt ou l'aide
	if a.busyPopupMsg != "" {
		return components.CompositeOverlay(frame, a.renderBusyPopupModal(w), w, h)
	}
	if a.palette.IsOpen() {
		return components.CompositeOverlay(frame, a.palette.View(w, a.styles), w, h)
	}
	if a.showRepoModal {
		return components.CompositeOverlay(frame, a.renderRepoModal(w), w, h)
	}
	if a.showHelp {
		return components.CompositeOverlay(frame, a.renderHelpModal(w), w, h)
	}
	return frame
}

func (a *AppModel) renderTopBar(w int) string {
	st := a.styles
	brand := st.Accent.Render("◆ ") + st.Wordmark("GITELLIGENCE") + " " + st.Muted.Render("v"+version.Number)

	var gitTokens []string
	if a.status != nil && a.status.IsGitRepo {
		repoName := filepath.Base(a.status.RepoPath)
		gitTokens = append(gitTokens, st.Secondary.Render(repoName))
		gitTokens = append(gitTokens, st.Success.Render("⎇ "+a.status.Branch))
		if a.status.StagedCount > 0 {
			gitTokens = append(gitTokens, st.Pill(fmt.Sprintf("+%d staged", a.status.StagedCount), a.theme.Success))
		}
		if a.status.UnstagedCount > 0 {
			gitTokens = append(gitTokens, st.Pill(fmt.Sprintf("~%d modif", a.status.UnstagedCount), a.theme.Warning))
		}
		if a.status.HasOperationInProgress() {
			gitTokens = append(gitTokens, st.Pill(fmt.Sprintf("⚠ %d conflit(s)", a.status.ConflictCount), a.theme.Danger))
		}
	} else {
		gitTokens = append(gitTokens, st.Danger.Render("Hors dépôt Git"))
	}

	var rightTokens []string
	if a.cfg != nil {
		activeModel := bridge.ActiveModel(a.cfg)
		if activeModel != "" {
			dot := st.Muted.Render("○")
			lat := ""
			if a.ollamaPing != nil && a.ollamaPing.Reachable {
				dot = st.Success.Render("●")
				lat = st.Muted.Render(fmt.Sprintf(" %dms", a.ollamaPing.LatencyMs))
			}
			rightTokens = append(rightTokens, dot+" "+st.Secondary.Render(activeModel)+lat)
		}
		if prov := bridge.ActiveProvider(a.cfg); prov != "ollama" {
			rightTokens = append(rightTokens, st.Pill(strings.ToUpper(bridge.ProviderDisplayName(prov)), a.theme.AccentSecondary))
		}
	}
	if a.cfg != nil && a.cfg.DockerLLM {
		rightTokens = append(rightTokens, st.Pill("DOCKER", a.theme.Info))
	}
	if a.client.IsMock() || (a.cfg != nil && a.cfg.MockInterface) {
		rightTokens = append(rightTokens, st.Pill("MOCK UI", a.theme.Gold))
	}
	if a.cfg != nil && a.cfg.MockAI {
		rightTokens = append(rightTokens, st.Pill("MOCK IA", a.theme.AccentSecondary))
	}
	rightTokens = append(rightTokens, st.KeyCap.Render("⌘K Palette"))

	sep := st.Muted.Render(" · ")
	left := brand + "   " + strings.Join(gitTokens, sep)
	right := strings.Join(rightTokens, "  ")
	gap := maxInt(2, w-4-lipgloss.Width(left)-lipgloss.Width(right))
	line := left + strings.Repeat(" ", gap) + right
	if lipgloss.Width(line) > w-4 {
		line = ansi.Truncate(line, w-4, "…")
	}
	return st.TopBar.Width(w).Render(line)
}

func tabStripItems() []struct {
	key   string
	glyph string
	label string
} {
	return []struct {
		key   string
		glyph string
		label string
	}{
		{"1", "◆", "Commit IA"},
		{"2", "◇", "Release Notes"},
		{"3", "⇄", "Conflits"},
		{"4", "🔀", "Merge / Rebase"},
		{"5", "📋", "Sprint"},
		{"6", "⎇", "Créer PR"},
		{"7", "🔍", "Review PR"},
		{"8", "⚙", "Configuration"},
	}
}

func (a *AppModel) hitTestTabStrip(x int) (int, bool) {
	pos := 2 // Padding(0, 2)
	for i, t := range tabStripItems() {
		txt := fmt.Sprintf("[%s] %s %s", t.key, t.glyph, t.label)
		w := lipgloss.Width(txt) + 4 // st.Button Padding(0, 2)
		if x >= pos && x < pos+w {
			return homeTabIndex(i), true
		}
		pos += w + 1 // " " séparateur
	}
	homeLabel := "  [Esc] Accueil"
	if x >= pos && x <= pos+lipgloss.Width(homeLabel)+2 {
		return len(tabStripItems()), true
	}
	return -1, false
}

func (a *AppModel) hitTestHomeCard(x, y int) (int, bool) {
	w := maxInt(72, a.width)
	h := maxInt(20, a.height)
	bodyH := maxInt(10, h-4)
	compact := bodyH < 24 || w < 100
	if compact {
		// En mode compact : topBar (2) + wordmark (1) + "" + cmdBar (3) + "" = y >= 8
		if y >= 8 && y <= 23 {
			idx := (y - 8) / 2
			if idx >= 0 && idx <= 7 {
				return idx, true
			}
		}
		return -1, false
	}
	// En mode large : grille de deux colonnes centrée verticalement
	gridTop := 2 + maxInt(0, (bodyH-30)/2) + 8
	if y >= gridTop && y <= gridTop+26 {
		col := 0
		if x >= w/2 {
			col = 1
		}
		row := 0
		if y >= gridTop+21 {
			row = 3
		} else if y >= gridTop+14 {
			row = 2
		} else if y >= gridTop+7 {
			row = 1
		}
		idx := row*2 + col
		if idx >= 0 && idx <= 7 {
			return idx, true
		}
	}
	return -1, false
}

func (a *AppModel) renderTabStrip(w int) string {
	st := a.styles
	tabs := tabStripItems()

	parts := make([]string, 0, len(tabs)+1)
	for i, t := range tabs {
		tabIndex := homeTabIndex(i)
		glyph := t.glyph
		if a.isTabGenerating(tabIndex) {
			glyph = a.genSpinnerFrame()
		}
		txt := fmt.Sprintf("[%s] %s %s", t.key, glyph, t.label)
		if w < 86 {
			if a.isTabGenerating(tabIndex) {
				txt = fmt.Sprintf("[%s] %s %s", t.key, glyph, t.label)
			} else {
				txt = fmt.Sprintf("[%s] %s", t.key, t.label)
			}
		}
		if a.activeTab == tabIndex {
			parts = append(parts, st.ButtonActive.Render(txt))
		} else if a.isTabGenerating(tabIndex) {
			parts = append(parts, st.Button.Foreground(a.theme.Warning).Render(txt))
		} else {
			parts = append(parts, st.Button.Render(txt))
		}
	}
	if w >= 98 {
		parts = append(parts, st.Muted.Render("  [Esc] Accueil"))
	}

	row := ansi.Truncate(strings.Join(parts, " "), maxInt(20, w-4), "…")
	return lipgloss.NewStyle().
		Width(w).
		Padding(0, 2).
		BorderBottom(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(a.theme.Border).
		Render(row)
}

func (a *AppModel) renderActiveStudio(w, bodyH int) string {
	var content string
	switch a.activeTab {
	case 0:
		content = a.commitView.View()
	case 1:
		content = a.rnView.View()
	case 2:
		content = a.conflictView.View()
	case 3:
		content = a.mergeView.View()
	case 4:
		content = a.sprintView.View()
	case 5:
		content = a.configView.View()
	case 6:
		content = a.prReviewView.View()
	case 7:
		content = a.prView.View()
	}
	vPad := 1
	if bodyH < 20 {
		vPad = 0
	}
	return lipgloss.NewStyle().
		Width(w).
		Height(bodyH).
		MaxHeight(bodyH).
		Padding(vPad, 2).
		Render(content)
}

func (a *AppModel) isHomeCompact() bool {
	bodyH := a.height - 4
	if bodyH < 12 {
		bodyH = 12
	}
	return bodyH < 30 || a.width < 100
}

func (a *AppModel) renderHomeWorkbench(w, bodyH int) string {
	st := a.styles
	contentW := minInt(112, maxInt(60, w-8))
	compact := a.isHomeCompact()

	// En-tête éditorial centré façon OpenCode / Antigravity
	wordmark := st.Wordmark("G I T E L L I G E N C E")
	subtitle := st.Secondary.Render("Workbench Git & IA locale")
	heroHeader := wordmark + "   " + subtitle
	if !compact && bodyH >= 24 {
		logoLines := []string{
			st.Wordmark("▄▀▀▀ ▀ ▀█▀ █▀▀ █   █   ▀ ▄▀▀▀ █▀▀ █▄ █ ▄▀▀ █▀▀"),
			st.Wordmark("█ ▀█ █  █  ██▄ █   █   █ █ ▀█ ██▄ █ ▀█ █   ██▄"),
			st.Wordmark("▀▄▄▀ ▀  ▀  ▀▀▀ ▀▀▀ ▀▀▀ ▀ ▀▄▄▀ ▀▀▀ ▀  ▀ ▀▀▀ ▀▀▀") + "   " + st.Muted.Render("Workbench Git & IA locale"),
		}
		heroHeader = strings.Join(logoLines, "\n")
	}

	// Barre de commande interactive façon OpenCode (sans fond noir)
	cmdLeft := st.Accent.Render("› ") +
		st.Secondary.Render("Tapez ") + st.KeyCap.Render("/") +
		st.Secondary.Render(" ou ") + st.KeyCap.Render("Ctrl+K") +
		st.Secondary.Render(" pour ouvrir la palette, ou choisissez un espace")
	cmdRight := st.Muted.Render("[1–8]")
	cmdGap := maxInt(1, contentW-6-lipgloss.Width(cmdLeft)-lipgloss.Width(cmdRight))
	cmdBar := lipgloss.NewStyle().
		Width(contentW).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(a.theme.BorderActive).
		Padding(0, 2).
		Render(cmdLeft + strings.Repeat(" ", cmdGap) + cmdRight)

	// Grille des espaces de travail
	type workspaceCard struct {
		key   string
		glyph string
		title string
		desc  string
		badge string
		fg    lipgloss.Color
	}

	commitBadge := "prêt"
	if a.status != nil && a.status.IsGitRepo {
		commitBadge = fmt.Sprintf("+%d staged", a.status.StagedCount)
	}
	conflictBadge := "0 conflit"
	conflictFg := a.theme.Success
	if a.status.HasOperationInProgress() {
		conflictBadge = fmt.Sprintf("⚠ %d conflit(s)", a.status.ConflictCount)
		conflictFg = a.theme.Danger
	}

	cardsData := []workspaceCard{
		{
			key: "1", glyph: "◆", title: "Commit IA",
			desc:  "Analyse du diff coloré, masquage des secrets et Conventional Commit.",
			badge: commitBadge, fg: a.theme.Success,
		},
		{
			key: "2", glyph: "◇", title: "Release Notes",
			desc:  "Recherche floue sur l'historique Git et changelog Markdown exportable.",
			badge: "changelog", fg: a.theme.AccentSecondary,
		},
		{
			key: "3", glyph: "⇄", title: "Conflits Git",
			desc:  "Résolution section par section avec proposition IA et éditeur natif.",
			badge: conflictBadge, fg: conflictFg,
		},
		{
			key: "4", glyph: "🔀", title: "Merge / Rebase",
			desc:  "Intégrer une branche avec analyse préalable et gestion des conflits.",
			badge: "branches", fg: a.theme.AccentSecondary,
		},
		{
			key: "5", glyph: "📋", title: "Compte-rendu Sprint",
			desc:  "Générer un compte-rendu de sprint Scrum factuel sur une période Git.",
			badge: "markdown", fg: a.theme.AccentSecondary,
		},
		{
			key: "6", glyph: "⎇", title: "Créer une PR",
			desc:  "Générer titre et description IA puis créer la Pull Request via gh.",
			badge: "github", fg: a.theme.Info,
		},
		{
			key: "7", glyph: "🔍", title: "Review PR",
			desc:  "Analyser une Pull Request ou une comparaison de branches avec l'IA.",
			badge: "review", fg: a.theme.AccentSecondary,
		},
		{
			key: "8", glyph: "⚙", title: "Configuration",
			desc:  "Modèles Ollama, diagnostic réseau, .env, Docker LLM et runtime Python.",
			badge: "studio", fg: a.theme.AccentPrimary,
		},
	}

	for i := range cardsData {
		if a.isTabGenerating(homeTabIndex(i)) {
			spin := a.genSpinnerFrame()
			cardsData[i].glyph = spin
			cardsData[i].badge = spin + " Génération…"
			cardsData[i].fg = a.theme.Warning
		}
	}

	renderCard := func(i int, c workspaceCard, cardW int) string {
		selected := a.homeCursor == i
		borderColor := a.theme.Border
		prefix := "  "
		titleColor := a.theme.TextSecondary
		if selected {
			borderColor = c.fg
			titleColor = a.theme.TextPrimary
			prefix = lipgloss.NewStyle().Bold(true).Foreground(c.fg).Render("▎ ")
		}

		topLeft := prefix + st.KeyCap.Render("["+c.key+"]") + " " +
			lipgloss.NewStyle().Bold(true).Foreground(titleColor).Render(c.glyph+" "+c.title)
		topRight := st.Pill(c.badge, c.fg)
		gap := maxInt(1, cardW-6-lipgloss.Width(topLeft)-lipgloss.Width(topRight))
		topLine := topLeft + strings.Repeat(" ", gap) + topRight

		if compact {
			return lipgloss.NewStyle().
				Width(cardW).
				Padding(0, 1).
				BorderLeft(true).
				BorderStyle(lipgloss.Border{Left: "│"}).
				BorderForeground(borderColor).
				Render(topLine)
		}

		descLine := lipgloss.NewStyle().
			Foreground(a.theme.TextSecondary).
			Width(maxInt(20, cardW-6)).
			PaddingLeft(2).
			Render(c.desc)

		return lipgloss.NewStyle().
			Width(cardW).
			Height(4).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderColor).
			Padding(0, 1).
			Render(lipgloss.JoinVertical(lipgloss.Left, topLine, descLine))
	}

	if compact {
		var rows []string
		for i, c := range cardsData {
			rows = append(rows, renderCard(i, c, contentW))
		}
		telemetryLine := a.renderCompactTelemetryLine(contentW)
		stack := lipgloss.JoinVertical(lipgloss.Left,
			heroHeader,
			cmdBar,
			"",
			strings.Join(rows, "\n"),
			"",
			telemetryLine,
		)
		return lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Top, stack)
	}

	var grid string
	halfW := (contentW - 2) / 2
	r1 := lipgloss.JoinHorizontal(lipgloss.Top,
		renderCard(0, cardsData[0], halfW),
		"  ",
		renderCard(1, cardsData[1], halfW),
	)
	r2 := lipgloss.JoinHorizontal(lipgloss.Top,
		renderCard(2, cardsData[2], halfW),
		"  ",
		renderCard(3, cardsData[3], halfW),
	)
	r3 := lipgloss.JoinHorizontal(lipgloss.Top,
		renderCard(4, cardsData[4], halfW),
		"  ",
		renderCard(5, cardsData[5], halfW),
	)
	r4 := lipgloss.JoinHorizontal(lipgloss.Top,
		renderCard(6, cardsData[6], halfW),
		"  ",
		renderCard(7, cardsData[7], halfW),
	)
	grid = lipgloss.JoinVertical(lipgloss.Left, r1, "", r2, "", r3, "", r4)

	// Bande de télémétrie en 2 colonnes
	telemetry := a.renderHomeTelemetry(contentW)

	stack := lipgloss.JoinVertical(lipgloss.Left,
		heroHeader,
		"",
		cmdBar,
		"",
		grid,
		"",
		telemetry,
	)

	if lipgloss.Height(stack) > bodyH {
		lines := strings.Split(stack, "\n")
		maxOffset := len(lines) - bodyH
		offset := 0
		if a.homeCursor >= 6 {
			offset = maxOffset
		} else if a.homeCursor >= 2 && maxOffset > 0 {
			offset = minInt(maxOffset, maxOffset/2)
		}
		visible := strings.Join(lines[offset:offset+bodyH], "\n")
		return lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Top, visible)
	}

	return lipgloss.Place(w, bodyH, lipgloss.Center, lipgloss.Center, stack)
}

func (a *AppModel) renderCompactTelemetryLine(contentW int) string {
	st := a.styles
	repoPart := st.Danger.Render("Hors dépôt Git")
	if a.status != nil && a.status.IsGitRepo {
		repoPart = st.Success.Render("⎇ "+a.status.Branch) + " " +
			st.Secondary.Render(fmt.Sprintf("+%d ~%d", a.status.StagedCount, a.status.UnstagedCount))
	}
	aiPart := st.Muted.Render("IA: chargement...")
	if a.cfg != nil {
		pingTxt := ""
		if a.ollamaPing != nil && a.ollamaPing.Reachable {
			pingTxt = st.Success.Render(fmt.Sprintf(" (%dms)", a.ollamaPing.LatencyMs))
		}
		aiPart = st.Gold.Render(a.cfg.OllamaModel) + pingTxt + "  " + st.Muted.Render("Docker: "+boolText(a.cfg.DockerLLM))
	}
	line := repoPart + st.Muted.Render("   │   ") + aiPart
	return st.Card.Width(contentW).Padding(0, 2).Render(ansi.Truncate(line, maxInt(32, contentW-6), "…"))
}

func (a *AppModel) renderHomeTelemetry(contentW int) string {
	st := a.styles

	// Colonne gauche : Dépôt & activité récente
	var repoLines []string
	repoLines = append(repoLines, st.Title.Render("⎇  Dépôt & Historique récent"))
	if a.status != nil && a.status.IsGitRepo {
		repoLines = append(repoLines,
			st.KVRow("Branche", st.Success.Render(a.status.Branch), 10),
			st.KVRow("Index", fmt.Sprintf("+%d staged  ·  ~%d non-staged", a.status.StagedCount, a.status.UnstagedCount), 10),
		)
	} else {
		repoLines = append(repoLines, st.Danger.Render("Aucun dépôt Git détecté"))
	}
	if len(a.recentCommits) > 0 {
		limit := minInt(3, len(a.recentCommits))
		for i := 0; i < limit; i++ {
			c := a.recentCommits[i]
			sha := c.Sha
			if len(sha) > 7 {
				sha = sha[:7]
			}
			msg := ansi.Truncate(c.Message, maxInt(18, contentW/2-22), "…")
			repoLines = append(repoLines, "  "+st.AccentAlt.Render(sha)+" "+st.Secondary.Render(msg))
		}
	}

	// Colonne droite : Moteur IA & Infrastructure
	var aiLines []string
	aiLines = append(aiLines, st.Title.Render("◆  Moteur IA & Runtime"))
	if a.cfg != nil {
		url := bridge.ActiveBaseURL(a.cfg)
		provLabel := bridge.ProviderDisplayName(bridge.ActiveProvider(a.cfg))
		aiLines = append(aiLines,
			st.KVRow("Modèle", st.Gold.Render(bridge.ActiveModel(a.cfg)), 10),
			st.KVRow("Serveur", st.Secondary.Render(ansi.Truncate(url, maxInt(18, contentW/2-18), "…")), 10),
			st.KVRow("Mode IA", st.Secondary.Render(provLabel), 10),
		)
		if a.ollamaPing != nil {
			if a.ollamaPing.Reachable {
				aiLines = append(aiLines, st.KVRow("Ollama", st.Success.Render(fmt.Sprintf("● en ligne (%d ms)", a.ollamaPing.LatencyMs)), 10))
			} else {
				aiLines = append(aiLines, st.KVRow("Ollama", st.Danger.Render("○ hors ligne"), 10))
			}
		}
	} else {
		aiLines = append(aiLines, st.Muted.Render("Chargement de la configuration..."))
	}

	if contentW >= 92 {
		halfW := (contentW - 2) / 2
		leftCard := st.Card.Width(halfW).Height(6).Padding(0, 2).Render(strings.Join(repoLines, "\n"))
		rightCard := st.Card.Width(halfW).Height(6).Padding(0, 2).Render(strings.Join(aiLines, "\n"))
		return lipgloss.JoinHorizontal(lipgloss.Top, leftCard, "  ", rightCard)
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		st.Card.Width(contentW).Padding(0, 2).Render(strings.Join(repoLines, "\n")),
		st.Card.Width(contentW).Padding(0, 2).Render(strings.Join(aiLines, "\n")),
	)
}

func (a *AppModel) renderFooterBar(w int) string {
	st := a.styles
	var hints []string
	if a.activeTab < 0 {
		hints = []string{
			st.KeyHint("Ctrl+K", "Palette"),
			st.KeyHint("Ctrl+O", "Dépôt"),
			st.KeyHint("1-8", "Ouvrir"),
			st.KeyHint("?", "Aide"),
			st.KeyHint("q", "Quitter"),
		}
	} else {
		hints = []string{
			st.KeyHint("Ctrl+K", "Palette"),
			st.KeyHint("Ctrl+O", "Dépôt"),
			st.KeyHint("1-8", "Onglet"),
			st.KeyHint("Esc", "Accueil"),
			st.KeyHint("?", "Aide"),
		}
	}

	left := strings.Join(hints, "   ")
	right := ""
	if a.toastText != "" {
		if a.toastIsErr {
			right = st.ToastError.Render("✗ " + a.toastText)
		} else {
			right = st.ToastOK.Render("✓ " + a.toastText)
		}
	}

	gap := maxInt(2, w-4-lipgloss.Width(left)-lipgloss.Width(right))
	line := left + strings.Repeat(" ", gap) + right
	if lipgloss.Width(line) > w-4 {
		line = ansi.Truncate(line, w-4, "…")
	}
	return st.FooterBar.Width(w).Render(line)
}

func (a *AppModel) renderRepoModal(w int) string {
	st := a.styles
	boxW := minInt(74, maxInt(48, w-8))
	curPath := "non défini"
	if a.status != nil && a.status.RepoPath != "" {
		curPath = a.status.RepoPath
	}

	inputBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(a.theme.BorderActive).
		Padding(0, 1).
		Width(boxW - 6).
		Render(a.repoInput.View())

	lines := []string{
		st.Title.Render("⎇  Changer de dossier / dépôt cible (--repo)"),
		st.Muted.Render("Actuel : " + ansi.Truncate(curPath, maxInt(20, boxW-16), "…")),
		"",
		inputBox,
	}
	if a.repoModalErr != "" {
		lines = append(lines, "", st.Danger.Render("✗ "+a.repoModalErr))
	}
	lines = append(lines, "", st.Muted.Render("Entrée : valider le dossier  ·  Esc : annuler"))

	return st.Modal.Width(boxW).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (a *AppModel) renderBusyPopupModal(w int) string {
	st := a.styles
	boxW := minInt(70, maxInt(48, w-8))
	innerW := maxInt(30, boxW-6)

	activeLabel := "un studio IA"
	switch a.activeGeneratingTab() {
	case 0:
		activeLabel = "[1] Commit IA"
	case 1:
		activeLabel = "[2] Release Notes"
	case 2:
		activeLabel = "[3] Conflits"
	case 6:
		activeLabel = "[7] Review PR"
	case 7:
		activeLabel = "[6] Créer une PR"
	}

	detail := lipgloss.NewStyle().Width(innerW).Foreground(a.theme.TextPrimary).Render(a.busyPopupMsg)
	hint := lipgloss.NewStyle().Width(innerW).Foreground(a.theme.TextMuted).Render(
		fmt.Sprintf("Génération active dans %s %s — patientez jusqu'à la fin ou appuyez sur Esc dans cet onglet pour l'interrompre.",
			a.genSpinnerFrame(), activeLabel),
	)

	modal := st.Modal.
		Width(boxW).
		BorderForeground(a.theme.Danger)

	return modal.Render(lipgloss.JoinVertical(lipgloss.Left,
		st.Danger.Bold(true).Render("⚠  Action impossible — Génération IA en cours"),
		"",
		detail,
		"",
		hint,
		"",
		st.ButtonDanger.Render("[Entrée / Esc] Compris"),
	))
}

func (a *AppModel) renderHelpModal(w int) string {
	st := a.styles
	boxW := minInt(70, maxInt(48, w-8))
	return st.Modal.Width(boxW).Render(lipgloss.JoinVertical(lipgloss.Left,
		st.Title.Render("⌨  Raccourcis Clavier Gitelligence"),
		"",
		st.KVRow("Ctrl+K / /", "Ouvrir la palette de commandes floue", 16),
		st.KVRow("Ctrl+O", "Changer de dossier / dépôt cible (--repo)", 16),
		st.KVRow("1 – 8", "Ouvrir directement un studio depuis l'accueil", 16),
		st.KVRow("Alt+1..8", "Basculer rapidement entre les studios", 16),
		st.KVRow("↑/↓ / j/k", "Naviguer dans les listes et options", 16),
		st.KVRow("Tab", "Basculer entre les panneaux ou champs", 16),
		st.KVRow("Entrée", "Valider la sélection active", 16),
		st.KVRow("Esc", "Annuler une inférence, fermer modale ou accueil", 16),
		st.KVRow("?", "Afficher / masquer cette aide", 16),
		"",
		st.ButtonActive.Render("[Entrée / Esc] Fermer"),
	))
}
