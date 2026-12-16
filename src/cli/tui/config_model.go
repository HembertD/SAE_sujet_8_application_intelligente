package tui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	"gitelligence-cli/ui"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type configSubMode int

const (
	cfgModeHub configSubMode = iota
	cfgModeLoading
	cfgModeAIWizard // Chemin 1 : Assistant IA (1:Mode -> 2:Connexion -> 3:Modèle & Effort)
	cfgModeDocker   // Chemin 2 : Docker Ollama
	cfgModeDockerLogs
	cfgModePython // Chemin 3 : Environnement Python (diagnostic + PYTHON_BIN)
	cfgModePrefs  // Chemin 4 : Préférences & Dépôt
	cfgModePingResult
	cfgModeModelPicker
)

var reasoningEffortOrder = []string{"auto", "off", "low", "medium", "high", "max"}

// ConfigModel gère le studio interactif [4] Configuration & Infrastructure (#117)
// organisé autour de 4 chemins guidés :
//  1. Configurer l'IA (Mode Ollama/Cloud → Connexion → Modèle & Effort)
//  2. Docker Ollama (état & bascule directe)
//  3. Environnement Python (diagnostic & PYTHON_BIN)
//  4. Préférences & Dépôt (alertes, dépôt cible, mode --dev)
type ConfigModel struct {
	client  bridge.BackendClient
	devMode bool
	appRoot string
	styles  theme.Styles
	width   int
	height  int

	cfg          *models.ConfigResponse
	dockerStatus *models.DockerStatusResponse
	dockerErr    error
	livePing     *models.PingResponse

	mode         configSubMode
	hubCursor    int // 0:IA, 1:Docker, 2:Python, 3:Préférences
	loadingLabel string
	spin         spinner.Model

	// Diagnostics & notifications locales
	pingRes    *models.PingResponse
	pingErr    error
	pingURL    string
	pyReport   *bridge.PythonEnvReport
	pyErr      error
	statusNote string
	statusErr  string

	// Chemin 1 : Assistant IA en 3 étapes
	aiStep         int // 0:Mode, 1:Connexion, 2:Modèle & Effort
	aiUseCloud     bool
	aiDetectedProv string
	aiURLInput     textinput.Model
	aiKeyInput     textinput.Model
	aiAPIURLInput  textinput.Model
	aiTimeoutInput textinput.Model
	aiModelInput   textinput.Model
	aiModels       []string
	aiModelCursor  int
	aiModelManual  bool
	aiModelHint    string
	aiEffortIdx    int
	aiFocus        int
	aiErr          string

	// Chemin 2 : Docker & terminal logs
	dockerConfirmYes    bool
	dockerRemoveVolumes bool
	dockerLogs          *bridge.DockerLogsSnapshot
	dockerLogScroll     int
	dockerLogFollow     bool

	// Chemin 3 : Python
	pyInput textinput.Model
	pyFocus int // 0:input, 1:Vérifier, 2:Enregistrer, 3:Retour
	pyFormE string

	// Chemin 4 : Préférences & Dépôt
	prefNotif         bool
	prefMockInterface bool
	prefMockAI        bool
	prefFocus         int

	// Sélecteur de modèle IA unifié ([L] : liste + saisie manuelle)
	modelsList       []string
	modelCursor      int
	modelSearch      textinput.Model
	modelFilter      bool
	modelBaseURL     string
	modelManual      bool
	modelManualInput textinput.Model
	modelManualErr   string
	modelManualHint  string

	// Garde globale empêchant toute modification (.env, Docker, Python) pendant une génération IA
	isGenBusy func() bool
}

func newConfigModel(client bridge.BackendClient, devMode bool, st theme.Styles) ConfigModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.Accent

	ms := textinput.New()
	ms.Placeholder = "Filtrer les modèles (ex: gemma, mistral)..."
	ms.CharLimit = 64
	ms.Width = 42
	ms.Prompt = "/ "
	ms.PromptStyle = st.Accent
	ms.TextStyle = st.Primary
	ms.PlaceholderStyle = st.Muted

	return ConfigModel{
		client:      client,
		devMode:     devMode,
		styles:      st,
		spin:        sp,
		modelSearch: ms,
	}
}

// SetClient met à jour le client backend utilisé par le studio (ex: changement de dépôt).
func (m *ConfigModel) SetClient(client bridge.BackendClient) {
	m.client = client
	m.mode = cfgModeHub
	m.pingRes = nil
	m.pingErr = nil
	m.pyReport = nil
	m.pyErr = nil
	m.statusNote = ""
	m.statusErr = ""
}

// SetAppRoot renseigne le répertoire applicatif contenant le .env.
// SetGenerationBusyCheck injecte un prédicat indiquant si une génération IA est en cours.
func (m *ConfigModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

func (m *ConfigModel) isGenerationBusy() bool {
	return m.isGenBusy != nil && m.isGenBusy()
}

func (m *ConfigModel) blockIfGenerating(detail string) tea.Cmd {
	msg := "Impossible : " + detail + " tant qu'une génération IA est en cours."
	return func() tea.Msg {
		return generationBusyPopupMsg{detail: msg}
	}
}

func (m *ConfigModel) SetAppRoot(appRoot string) {
	m.appRoot = appRoot
}

// SetInitialState injecte l'état déjà chargé depuis AppModel pour éviter tout écran vide.
func (m *ConfigModel) SetInitialState(cfg *models.ConfigResponse, dockerStatus *models.DockerStatusResponse) {
	if cfg != nil {
		m.cfg = cfg
	}
	if dockerStatus != nil {
		m.dockerStatus = dockerStatus
	}
}

// SetOllamaPing synchronise la dernière télémétrie réseau IA connue.
func (m *ConfigModel) SetOllamaPing(ping *models.PingResponse) {
	if ping != nil {
		m.livePing = ping
	}
}

// SetStyles met à jour la feuille de styles active du studio Configuration.
func (m *ConfigModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.Accent
	m.modelSearch.PromptStyle = st.Accent
	m.modelSearch.TextStyle = st.Primary
	m.modelSearch.PlaceholderStyle = st.Muted
	m.syncAIFocus()
	m.syncPyFocus()
}

func (m *ConfigModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.syncInputWidths(w)
}

func (m *ConfigModel) modalLayout(w int) (boxW, labelW, fieldBoxW, inputW int) {
	boxW = minInt(maxInt(52, w-4), 78)
	innerW := boxW - 4
	labelW = 14
	if boxW < 64 {
		labelW = 11
	}
	fieldBoxW = maxInt(20, innerW-3-labelW)
	inputW = maxInt(14, fieldBoxW-5)
	return boxW, labelW, fieldBoxW, inputW
}

func (m *ConfigModel) syncInputWidths(w int) {
	_, _, _, inputW := m.modalLayout(maxInt(56, w))
	m.aiURLInput.Width = inputW
	m.aiKeyInput.Width = inputW
	m.aiAPIURLInput.Width = inputW
	m.aiTimeoutInput.Width = inputW
	m.aiModelInput.Width = inputW
	m.pyInput.Width = inputW

	boxW := minInt(maxInt(48, w-4), 72)
	m.modelSearch.Width = maxInt(18, boxW-10)
	m.modelManualInput.Width = maxInt(18, boxW-10)
}

func (m *ConfigModel) Init() tea.Cmd {
	m.mode = cfgModeHub
	m.statusNote = ""
	m.statusErr = ""
	return tea.Batch(
		loadConfigCmd(m.client),
		loadDockerStatusCmd(m.client),
		m.spin.Tick,
	)
}

func (m *ConfigModel) IsBlockingModal() bool {
	return m.mode != cfgModeHub
}

// TriggerQuickAction permet à la palette de commandes (Ctrl+K) d'ouvrir directement un chemin.
func (m *ConfigModel) TriggerQuickAction(action string) (tea.Cmd, bool) {
	switch action {
	case "ping":
		return m.startPing(false), false
	case "provider":
		return m.openAIWizard(0), false
	case "models":
		return m.startPing(true), false
	case "python":
		m.openPythonView()
		return m.startPythonVerify(), false
	case "env":
		return m.openAIWizard(1), false
	case "docker":
		return m.openDockerView(), false
	}
	return nil, false
}

// --- Initialisation des 4 chemins ---

func (m *ConfigModel) openAIWizard(startStep int) tea.Cmd {
	if m.cfg == nil {
		m.statusErr = "Configuration en cours de chargement..."
		return loadConfigCmd(m.client)
	}
	curProv := bridge.ActiveProvider(m.cfg)
	m.aiUseCloud = curProv != "ollama"
	m.aiDetectedProv = ""
	if m.aiUseCloud {
		m.aiDetectedProv = curProv
	}

	makeIn := func(placeholder, val string, secret bool) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = placeholder
		ti.SetValue(val)
		ti.CharLimit = 256
		if secret {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		ti.CursorEnd()
		return ti
	}

	m.aiURLInput = makeIn("http://localhost:11434", m.cfg.OllamaBaseURL, false)
	m.aiKeyInput = makeIn("sk-... / AIza... / gsk_... (détection auto)", bridge.ActiveAPIKey(m.cfg), true)
	apiURL := ""
	if m.aiUseCloud {
		apiURL = bridge.ActiveBaseURL(m.cfg)
	}
	m.aiAPIURLInput = makeIn("URL API par défaut du fournisseur", apiURL, false)
	m.aiTimeoutInput = makeIn("300", fmt.Sprintf("%.0f", m.cfg.TimeoutS), false)
	m.aiModelInput = makeIn("gemma4:26b", bridge.ActiveModel(m.cfg), false)

	curEffort := bridge.NormalizeReasoningEffort(m.cfg.LLMReasoningEffort)
	m.aiEffortIdx = 0
	for i, eff := range reasoningEffortOrder {
		if eff == curEffort {
			m.aiEffortIdx = i
			break
		}
	}

	m.syncInputWidths(m.width)
	if startStep < 0 || startStep > 2 {
		startStep = 0
	}
	m.aiStep = startStep
	m.aiModels = nil
	m.aiModelCursor = 0
	m.aiModelManual = false
	m.aiModelHint = ""
	m.aiFocus = 0
	m.aiErr = ""
	m.mode = cfgModeAIWizard
	m.syncAIFocus()
	return nil
}

func (m *ConfigModel) openDockerView() tea.Cmd {
	if m.cfg == nil {
		m.statusErr = "Configuration en cours de chargement..."
		return nil
	}
	m.dockerConfirmYes = false
	m.dockerRemoveVolumes = false
	m.mode = cfgModeDocker
	if m.client != nil && m.client.IsMock() {
		return nil
	}
	return tea.Batch(
		loadDockerStatusCmd(m.client),
		loadDockerLogsCmd(m.appRoot, m.isDockerContainerRunning()),
		dockerLogsTickCmd(),
	)
}

func (m *ConfigModel) openDockerLogsView() tea.Cmd {
	m.mode = cfgModeDockerLogs
	m.dockerLogFollow = true
	m.dockerLogScroll = 0
	if m.client != nil && m.client.IsMock() {
		return nil
	}
	return tea.Batch(
		loadDockerStatusCmd(m.client),
		loadDockerLogsCmd(m.appRoot, m.isDockerContainerRunning()),
		dockerLogsTickCmd(),
	)
}

func (m *ConfigModel) openPythonView() {
	pyVal := "auto"
	if m.cfg != nil && m.cfg.PythonBin != "" {
		pyVal = m.cfg.PythonBin
	}
	ti := textinput.New()
	ti.Placeholder = "auto (.venv) ou /chemin/vers/python"
	ti.SetValue(pyVal)
	ti.CharLimit = 256
	ti.CursorEnd()
	m.pyInput = ti
	m.syncInputWidths(m.width)
	m.pyFocus = 1 // Focus par défaut sur [V] Vérifier
	m.pyFormE = ""
	m.mode = cfgModePython
	m.syncPyFocus()
}

func (m *ConfigModel) openPrefsView() {
	if m.cfg == nil {
		m.statusErr = "Configuration en cours de chargement..."
		return
	}
	m.prefNotif = m.cfg.EnableNotifications
	m.prefMockInterface = m.cfg.MockInterface
	m.prefMockAI = m.cfg.MockAI
	m.prefFocus = 0
	m.mode = cfgModePrefs
}

func (m *ConfigModel) styleTextInput(ti *textinput.Model, focused bool) {
	if focused {
		ti.Focus()
		ti.Prompt = "› "
		ti.PromptStyle = m.styles.Accent
		ti.TextStyle = m.styles.Primary
		ti.PlaceholderStyle = m.styles.Muted
		ti.Cursor.Style = m.styles.Accent
	} else {
		ti.Blur()
		ti.Prompt = "  "
		ti.PromptStyle = m.styles.Muted
		ti.TextStyle = m.styles.Secondary
		ti.PlaceholderStyle = m.styles.Muted
	}
}

func (m *ConfigModel) syncAIFocus() {
	m.styleTextInput(&m.aiURLInput, m.mode == cfgModeAIWizard && m.aiStep == 1 && !m.aiUseCloud && m.aiFocus == 0)
	m.styleTextInput(&m.aiKeyInput, m.mode == cfgModeAIWizard && m.aiStep == 1 && m.aiUseCloud && m.aiFocus == 0)
	m.styleTextInput(&m.aiAPIURLInput, m.mode == cfgModeAIWizard && m.aiStep == 1 && m.aiUseCloud && m.aiFocus == 1)
	timeoutFocus := (m.aiStep == 1 && !m.aiUseCloud && m.aiFocus == 1) || (m.aiStep == 1 && m.aiUseCloud && m.aiFocus == 2)
	m.styleTextInput(&m.aiTimeoutInput, m.mode == cfgModeAIWizard && timeoutFocus)
	m.styleTextInput(&m.aiModelInput, m.mode == cfgModeAIWizard && m.aiStep == 2 && m.aiModelManual && m.aiFocus == 0)
}

func (m *ConfigModel) syncPyFocus() {
	m.styleTextInput(&m.pyInput, m.mode == cfgModePython && m.pyFocus == 0)
}

func (m *ConfigModel) startPing(openModelPicker bool) tea.Cmd {
	m.statusNote = ""
	m.statusErr = ""
	m.mode = cfgModeLoading
	if openModelPicker {
		m.loadingLabel = "models"
	} else {
		m.loadingLabel = "ping"
	}
	if m.cfg != nil {
		m.pingURL = bridge.ActiveBaseURL(m.cfg)
	}
	return func() tea.Msg {
		p, err := m.client.PingOllama()
		return pingOllamaDoneMsg{ping: p, err: err}
	}
}

func (m *ConfigModel) startPythonVerify() tea.Cmd {
	m.mode = cfgModeLoading
	m.loadingLabel = "python"
	appRoot := m.appRoot
	return func() tea.Msg {
		rep, err := bridge.VerifyPythonEnvironment(appRoot)
		return pythonVerifyDoneMsg{report: rep, err: err}
	}
}

// --- Update ---

func (m *ConfigModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false

	case configLoadedMsg:
		if msg.err == nil && msg.cfg != nil {
			m.cfg = msg.cfg
		} else if msg.err != nil {
			m.statusErr = fmt.Sprintf("Impossible de charger la configuration : %v", msg.err)
		}
		return nil, false

	case dockerStatusMsg:
		m.dockerStatus = msg.status
		m.dockerErr = msg.err
		if m.isDockerContainerRunning() && (m.client == nil || !m.client.IsMock()) {
			return loadDockerLogsCmd(m.appRoot, true), false
		}
		return nil, false

	case dockerLogsMsg:
		m.dockerLogs = msg.snap
		if m.mode == cfgModeHub && m.isDockerContainerRunning() && msg.snap != nil && (msg.snap.Phase == "starting" || msg.snap.Phase == "pulling") && (m.client == nil || !m.client.IsMock()) {
			return dockerLogsTickCmd(), false
		}
		return nil, false

	case dockerLogsTickMsg:
		if (m.mode == cfgModeDocker || m.mode == cfgModeDockerLogs || (m.mode == cfgModeHub && m.isDockerContainerRunning() && m.dockerLogs != nil && (m.dockerLogs.Phase == "starting" || m.dockerLogs.Phase == "pulling"))) && (m.client == nil || !m.client.IsMock()) {
			return tea.Batch(
				loadDockerStatusCmd(m.client),
				loadDockerLogsCmd(m.appRoot, m.isDockerContainerRunning()),
				dockerLogsTickCmd(),
			), false
		}
		return nil, false

	case pingOllamaDoneMsg:
		m.pingRes = msg.ping
		m.pingErr = msg.err
		if msg.err == nil && msg.ping != nil {
			m.livePing = msg.ping
		} else if msg.err != nil {
			m.livePing = &models.PingResponse{Reachable: false, Error: msg.err.Error()}
		}
		if m.mode == cfgModeLoading {
			if m.loadingLabel == "wizard_models" {
				m.mode = cfgModeAIWizard
				m.aiStep = 2
				m.aiFocus = 0
				m.aiErr = ""
				if msg.err == nil && msg.ping != nil && msg.ping.Reachable && len(msg.ping.InstalledModels) > 0 {
					m.aiModels = msg.ping.InstalledModels
					m.aiModelManual = false
					m.aiModelHint = ""
					m.aiModelCursor = 0
					active := strings.TrimSpace(m.aiModelInput.Value())
					for i, name := range m.aiModels {
						if active != "" && name == active {
							m.aiModelCursor = i
							break
						}
					}
				} else {
					m.aiModels = nil
					m.aiModelManual = true
					m.aiModelHint = "Serveur injoignable — saisie manuelle du modèle."
					if msg.err == nil && msg.ping != nil && msg.ping.Reachable && len(msg.ping.InstalledModels) == 0 {
						m.aiModelHint = "Aucun modèle détecté sur le serveur — saisie manuelle."
					}
				}
				m.syncAIFocus()
				return nil, false
			}
			if m.loadingLabel == "models" {
				if msg.err != nil || msg.ping == nil || !msg.ping.Reachable || len(msg.ping.InstalledModels) == 0 {
					hint := "Serveur injoignable — saisie manuelle du modèle."
					if msg.err == nil && msg.ping != nil && msg.ping.Reachable && len(msg.ping.InstalledModels) == 0 {
						hint = "Aucun modèle détecté sur le serveur — saisissez un nom manuellement."
					}
					m.openModelPickerFromList(nil)
					m.openModelManualInput("", hint)
					return nil, false
				}
				m.openModelPickerFromList(msg.ping.InstalledModels)
				return nil, false
			}
			m.mode = cfgModePingResult
		}
		return nil, false

	case pythonVerifyDoneMsg:
		m.pyReport = msg.report
		m.pyErr = msg.err
		m.mode = cfgModePython
		m.syncPyFocus()
		return nil, false

	case modelSavedMsg:
		m.mode = cfgModeHub
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "réponse vide du backend"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			}
			bridge.SetSessionModel(msg.model)
			m.statusErr = fmt.Sprintf("Sauvegarde .env échouée (%s) : %s utilisé pour cette session.", detail, msg.model)
		} else {
			m.statusErr = ""
			m.statusNote = fmt.Sprintf("Modèle %s enregistré dans le .env.", msg.model)
		}
		return tea.Batch(loadConfigCmd(m.client), probeOllamaCmd(m.client)), false

	case providerSavedMsg:
		if msg.err != nil {
			m.aiErr = fmt.Sprintf("Sauvegarde impossible : %v", msg.err)
			m.mode = cfgModeAIWizard
			m.syncAIFocus()
			return nil, false
		}
		m.mode = cfgModeHub
		m.aiErr = ""
		m.statusErr = ""
		if msg.provider == "ollama" {
			m.statusNote = fmt.Sprintf("Configuration IA enregistrée (Ollama · %s).", msg.model)
		} else {
			m.statusNote = fmt.Sprintf("Configuration IA enregistrée (%s · %s).", bridge.ProviderDisplayName(msg.provider), msg.model)
		}
		return tea.Batch(loadConfigCmd(m.client), probeOllamaCmd(m.client)), false

	case configSavedMsg:
		if msg.pyBinErr != "" {
			m.pyFormE = msg.pyBinErr
			m.pyFocus = 0
			m.mode = cfgModePython
			m.syncPyFocus()
			return nil, false
		}
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "réponse vide du backend"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			}
			m.statusErr = fmt.Sprintf("Sauvegarde impossible : %s", detail)
			m.mode = cfgModeHub
			return loadConfigCmd(m.client), false
		}
		if msg.pyBinUpdated {
			_ = bridge.WritePythonBinSetting(m.appRoot, msg.pyBin)
		}
		m.statusErr = ""
		m.statusNote = msg.res.Message
		m.mode = cfgModeHub
		return tea.Batch(
			loadConfigCmd(m.client),
			loadDockerStatusCmd(m.client),
			probeOllamaCmd(m.client),
		), false

	case dockerActionDoneMsg:
		m.mode = cfgModeHub
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "erreur inconnue"
			if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			} else if msg.err != nil {
				detail = msg.err.Error()
			}
			lower := strings.ToLower(detail)
			if strings.Contains(lower, "address already in use") || strings.Contains(lower, "port is already allocated") {
				detail = "Port Docker 11435 déjà occupé (libérez le port ou définissez OLLAMA_DOCKER_PORT)."
			}
			m.statusErr = fmt.Sprintf("Erreur Docker : %s", detail)
		} else {
			m.statusErr = ""
			if !msg.started && msg.removedVolumes {
				m.statusNote = "Docker Ollama arrêté et volumes supprimés (docker compose down -v)."
			} else if !msg.started {
				m.statusNote = "Docker Ollama arrêté (données conservées)."
			} else {
				m.statusNote = msg.res.Message
			}
		}
		return tea.Batch(
			loadConfigCmd(m.client),
			loadDockerStatusCmd(m.client),
			probeOllamaCmd(m.client),
		), false

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *ConfigModel) openModelPickerFromList(installed []string) {
	m.modelsList = installed
	m.modelCursor = 0
	activeModel := ""
	if m.cfg != nil {
		activeModel = bridge.ActiveModel(m.cfg)
	}
	for i, name := range m.modelsList {
		if activeModel != "" && name == activeModel {
			m.modelCursor = i
			break
		}
	}
	m.modelSearch.SetValue("")
	m.modelSearch.Blur()
	m.modelFilter = false
	m.modelManual = false
	m.modelManualErr = ""
	m.modelManualHint = ""
	m.syncInputWidths(m.width)
	if m.cfg != nil {
		m.modelBaseURL = bridge.ActiveBaseURL(m.cfg)
	}
	m.mode = cfgModeModelPicker
}

func (m *ConfigModel) openModelManualInput(prefill, hint string) {
	val := strings.TrimSpace(prefill)
	if val == "" && m.cfg != nil {
		val = bridge.ActiveModel(m.cfg)
	}
	ti := textinput.New()
	ti.Placeholder = "Ex: gemma4:26b, mistral:latest, claude-sonnet-4-5..."
	ti.SetValue(val)
	ti.CharLimit = 128
	ti.CursorEnd()
	m.modelManualInput = ti
	m.modelManual = true
	m.modelManualErr = ""
	m.modelManualHint = hint
	m.modelFilter = false
	m.modelSearch.Blur()
	m.syncInputWidths(m.width)
	m.styleTextInput(&m.modelManualInput, true)
}

func (m *ConfigModel) isDockerContainerRunning() bool {
	return m.dockerErr == nil && m.dockerStatus != nil && m.dockerStatus.Success && m.dockerStatus.Running
}

func (m *ConfigModel) isDockerKnown() bool {
	return m.dockerErr == nil && m.dockerStatus != nil && m.dockerStatus.Success
}

func (m *ConfigModel) handleMouse(msg tea.MouseMsg) (tea.Cmd, bool) {
	if m.mode != cfgModeHub || msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return nil, false
	}
	h := maxInt(12, m.height)
	vPad := 0
	if h >= 18 {
		vPad = 1
	}
	localY := msg.Y - 4 - vPad
	alertRows := 0
	if m.statusNote != "" || m.statusErr != "" {
		alertRows = 1
	}
	startY := 2 + alertRows
	paneInnerH := maxInt(8, h-6-vPad)
	availH := maxInt(4, paneInnerH-alertRows-3)
	if availH < 10 {
		if localY >= startY && localY < startY+4 {
			m.hubCursor = localY - startY
			return m.openSelectedHubPath()
		}
	} else if localY >= startY && localY < startY+8 {
		idx := (localY - startY) / 2
		if idx >= 0 && idx <= 3 {
			m.hubCursor = idx
			return m.openSelectedHubPath()
		}
	}
	return nil, false
}

func (m *ConfigModel) openSelectedHubPath() (tea.Cmd, bool) {
	switch m.hubCursor {
	case 0:
		return m.openAIWizard(0), false
	case 1:
		return m.openDockerView(), false
	case 2:
		m.openPythonView()
		return nil, false
	case 3:
		m.openPrefsView()
		return nil, false
	}
	return nil, false
}

func (m *ConfigModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := msg.String()

	switch m.mode {
	case cfgModeLoading:
		return nil, false
	case cfgModeAIWizard:
		return m.handleAIWizardKey(msg), false
	case cfgModeDocker:
		return m.handleDockerKey(msg), false
	case cfgModeDockerLogs:
		return m.handleDockerLogsKey(msg), false
	case cfgModePython:
		return m.handlePythonKey(msg), false
	case cfgModePrefs:
		return m.handlePrefsKey(msg), false
	case cfgModePingResult:
		switch k {
		case "esc", "enter", "r", "R", "q":
			m.mode = cfgModeHub
		case "l", "L":
			if m.pingErr == nil && m.pingRes != nil && m.pingRes.Reachable && len(m.pingRes.InstalledModels) > 0 {
				m.openModelPickerFromList(m.pingRes.InstalledModels)
			}
		case "m", "M", "f", "F":
			return m.openAIWizard(1), false
		case "t", "T":
			return m.startPing(false), false
		}
		return nil, false
	case cfgModeModelPicker:
		return m.handleModelPickerKey(msg), false
	}

	// Hub principal (4 chemins clairs + raccourcis directs)
	switch k {
	case "up", "k":
		if m.hubCursor > 0 {
			m.hubCursor--
		}
	case "down", "j":
		if m.hubCursor < 3 {
			m.hubCursor++
		}
	case "tab":
		m.hubCursor = (m.hubCursor + 1) % 4
	case "shift+tab":
		m.hubCursor = (m.hubCursor + 3) % 4
	case "enter":
		return m.openSelectedHubPath()
	case "t", "T":
		return m.startPing(false), false
	case "l", "L":
		return m.startPing(true), false
	case "f", "F":
		return m.openAIWizard(0), false
	case "m", "M":
		return m.openAIWizard(1), false
	case "d", "D":
		return m.openDockerView(), false
	case "p", "P":
		m.openPythonView()
		return m.startPythonVerify(), false
	case "o", "O":
		return func() tea.Msg { return openRepoModalMsg{} }, false
	case "r", "R", "esc":
		return nil, true
	}
	return nil, false
}

// --- Chemin 1 : Assistant IA (3 étapes) ---

func (m *ConfigModel) refreshAIDetectedProvider() {
	key := strings.TrimSpace(m.aiKeyInput.Value())
	if key == "" {
		return
	}
	det := bridge.DetectProviderFromAPIKey(key)
	if det != "" && det != m.aiDetectedProv {
		m.aiDetectedProv = det
		if info, ok := bridge.LookupCloudProvider(det); ok {
			if strings.TrimSpace(m.aiAPIURLInput.Value()) == "" {
				m.aiAPIURLInput.SetValue(info.DefaultBaseURL)
				m.aiAPIURLInput.CursorEnd()
			}
			if strings.TrimSpace(m.aiModelInput.Value()) == "" || (m.cfg != nil && m.aiModelInput.Value() == m.cfg.OllamaModel) {
				m.aiModelInput.SetValue(info.DefaultModel)
				m.aiModelInput.CursorEnd()
			}
		}
	}
}

func (m *ConfigModel) validateAIConnectionStep() bool {
	if !m.aiUseCloud {
		normURL, errMsg := validateAndNormalizeOllamaURL(m.aiURLInput.Value())
		if errMsg != "" {
			m.aiErr = errMsg
			m.aiFocus = 0
			m.syncAIFocus()
			return false
		}
		m.aiURLInput.SetValue(normURL)
	} else {
		key := strings.TrimSpace(m.aiKeyInput.Value())
		if key == "" {
			m.aiErr = "Veuillez saisir votre clé API."
			m.aiFocus = 0
			m.syncAIFocus()
			return false
		}
		m.refreshAIDetectedProvider()
		if rawAPI := strings.TrimSpace(m.aiAPIURLInput.Value()); rawAPI != "" {
			normURL, errMsg := validateAndNormalizeOllamaURL(rawAPI)
			if errMsg != "" {
				m.aiErr = errMsg
				m.aiFocus = 1
				m.syncAIFocus()
				return false
			}
			m.aiAPIURLInput.SetValue(normURL)
		}
	}

	rawT := strings.TrimSpace(m.aiTimeoutInput.Value())
	if t, err := strconv.ParseFloat(rawT, 64); err != nil || t <= 0 || t > 86400 {
		m.aiErr = "Timeout invalide : saisissez un nombre entre 1 et 86400 secondes (ex: 300)."
		if m.aiUseCloud {
			m.aiFocus = 2
		} else {
			m.aiFocus = 1
		}
		m.syncAIFocus()
		return false
	}
	m.aiErr = ""
	return true
}

func (m *ConfigModel) handleAIWizardKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()

	if k == "esc" {
		m.aiErr = ""
		m.mode = cfgModeHub
		return nil
	}
	if k == "ctrl+s" {
		return m.submitAIWizard()
	}

	switch m.aiStep {
	case 0: // Étape 1/3 : Choix du mode (Ollama vs Clé API Cloud)
		switch k {
		case "up", "k", "left":
			m.aiUseCloud = false
		case "down", "j", "right":
			m.aiUseCloud = true
		case " ", "tab":
			m.aiUseCloud = !m.aiUseCloud
		case "enter":
			m.aiStep = 1
			m.aiFocus = 0
			m.aiErr = ""
			m.syncAIFocus()
		}
		return nil

	case 1: // Étape 2/3 : Connexion (URL/Timeout ou Clé API/URL API/Timeout)
		total := 4 // Ollama: 0:URL, 1:Timeout, 2:Suivant, 3:Précédent
		if m.aiUseCloud {
			total = 5 // Cloud: 0:Key, 1:URL API, 2:Timeout, 3:Suivant, 4:Précédent
		}
		nextIdx := total - 2
		prevIdx := total - 1

		switch k {
		case "tab", "down":
			m.aiFocus = (m.aiFocus + 1) % total
			m.syncAIFocus()
			return nil
		case "shift+tab", "up":
			m.aiFocus = (m.aiFocus - 1 + total) % total
			m.syncAIFocus()
			return nil
		case "ctrl+u":
			if !m.aiUseCloud {
				if m.aiFocus == 0 {
					m.aiURLInput.SetValue("")
					m.aiURLInput.CursorStart()
				} else if m.aiFocus == 1 {
					m.aiTimeoutInput.SetValue("")
					m.aiTimeoutInput.CursorStart()
				}
			} else {
				switch m.aiFocus {
				case 0:
					m.aiKeyInput.SetValue("")
					m.aiKeyInput.CursorStart()
					m.aiDetectedProv = ""
				case 1:
					m.aiAPIURLInput.SetValue("")
					m.aiAPIURLInput.CursorStart()
				case 2:
					m.aiTimeoutInput.SetValue("")
					m.aiTimeoutInput.CursorStart()
				}
			}
			m.aiErr = ""
			return nil
		case "left", "right":
			if m.aiFocus == nextIdx {
				m.aiFocus = prevIdx
				return nil
			}
			if m.aiFocus == prevIdx {
				m.aiFocus = nextIdx
				return nil
			}
		case "enter":
			if m.aiFocus == prevIdx {
				m.aiStep = 0
				m.aiFocus = 0
				m.aiErr = ""
				m.syncAIFocus()
				return nil
			}
			if m.aiFocus == nextIdx {
				if m.validateAIConnectionStep() {
					return m.proceedToAIModelsStep()
				}
				return nil
			}
			m.aiFocus = (m.aiFocus + 1) % total
			m.syncAIFocus()
			return nil
		}

		var cmd tea.Cmd
		if !m.aiUseCloud {
			switch m.aiFocus {
			case 0:
				m.aiURLInput, cmd = m.aiURLInput.Update(msg)
			case 1:
				m.aiTimeoutInput, cmd = m.aiTimeoutInput.Update(msg)
			}
		} else {
			switch m.aiFocus {
			case 0:
				m.aiKeyInput, cmd = m.aiKeyInput.Update(msg)
				m.refreshAIDetectedProvider()
			case 1:
				m.aiAPIURLInput, cmd = m.aiAPIURLInput.Update(msg)
			case 2:
				m.aiTimeoutInput, cmd = m.aiTimeoutInput.Update(msg)
			}
		}
		m.aiErr = ""
		return cmd

	case 2: // Étape 3/3 : Sélection du modèle (ou saisie manuelle en repli) + Effort
		if !m.aiModelManual && len(m.aiModels) > 0 {
			maxIdx := len(m.aiModels) // len(m.aiModels) == "✎ Saisir manuellement un modèle…"
			switch k {
			case "up", "k":
				if m.aiModelCursor > 0 {
					m.aiModelCursor--
				}
				return nil
			case "down", "j":
				if m.aiModelCursor < maxIdx {
					m.aiModelCursor++
				}
				return nil
			case "left":
				m.aiEffortIdx = (m.aiEffortIdx - 1 + len(reasoningEffortOrder)) % len(reasoningEffortOrder)
				return nil
			case "right", " ", "tab":
				m.aiEffortIdx = (m.aiEffortIdx + 1) % len(reasoningEffortOrder)
				return nil
			case "enter":
				if m.aiModelCursor >= len(m.aiModels) {
					m.aiModelManual = true
					m.aiFocus = 0
					m.aiErr = ""
					m.syncAIFocus()
					return nil
				}
				m.aiModelInput.SetValue(m.aiModels[m.aiModelCursor])
				return m.submitAIWizard()
			case "backspace":
				m.aiStep = 1
				m.aiFocus = 0
				m.aiErr = ""
				m.syncAIFocus()
				return nil
			}
			return nil
		}

		// Mode saisie manuelle (repli si serveur injoignable ou choix "Saisir manuellement")
		const total = 4 // 0:Modèle, 1:Effort, 2:Enregistrer, 3:Précédent
		switch k {
		case "tab", "down":
			m.aiFocus = (m.aiFocus + 1) % total
			m.syncAIFocus()
			return nil
		case "shift+tab", "up":
			m.aiFocus = (m.aiFocus - 1 + total) % total
			m.syncAIFocus()
			return nil
		case "ctrl+u":
			if m.aiFocus == 0 {
				m.aiModelInput.SetValue("")
				m.aiModelInput.CursorStart()
				m.aiErr = ""
			}
			return nil
		case " ", "left", "right":
			if m.aiFocus == 1 {
				if k == "left" {
					m.aiEffortIdx = (m.aiEffortIdx - 1 + len(reasoningEffortOrder)) % len(reasoningEffortOrder)
				} else {
					m.aiEffortIdx = (m.aiEffortIdx + 1) % len(reasoningEffortOrder)
				}
				return nil
			}
			if m.aiFocus == 2 {
				if k == " " {
					return m.submitAIWizard()
				}
				m.aiFocus = 3
				return nil
			}
			if m.aiFocus == 3 {
				if k == " " {
					if len(m.aiModels) > 0 {
						m.aiModelManual = false
						m.syncAIFocus()
					} else {
						m.aiStep = 1
						m.aiFocus = 0
						m.syncAIFocus()
					}
					return nil
				}
				m.aiFocus = 2
				return nil
			}
		case "enter":
			switch m.aiFocus {
			case 2:
				return m.submitAIWizard()
			case 3:
				if len(m.aiModels) > 0 {
					m.aiModelManual = false
					m.syncAIFocus()
				} else {
					m.aiStep = 1
					m.aiFocus = 0
					m.syncAIFocus()
				}
				return nil
			default:
				m.aiFocus = (m.aiFocus + 1) % total
				m.syncAIFocus()
				return nil
			}
		}
		if m.aiFocus == 0 {
			var cmd tea.Cmd
			m.aiModelInput, cmd = m.aiModelInput.Update(msg)
			m.aiErr = ""
			return cmd
		}
	}
	return nil
}

func (m *ConfigModel) proceedToAIModelsStep() tea.Cmd {
	if m.cfg == nil {
		return nil
	}
	cfg := *m.cfg
	appRoot := m.appRoot
	timeoutVal, _ := strconv.ParseFloat(strings.TrimSpace(m.aiTimeoutInput.Value()), 64)
	useCloud := m.aiUseCloud
	ollamaURL := strings.TrimSpace(m.aiURLInput.Value())
	apiKey := strings.TrimSpace(m.aiKeyInput.Value())
	apiURL := strings.TrimSpace(m.aiAPIURLInput.Value())
	detected := m.aiDetectedProv

	m.mode = cfgModeLoading
	m.loadingLabel = "wizard_models"
	if useCloud {
		m.pingURL = apiURL
	} else {
		m.pingURL = ollamaURL
	}

	return func() tea.Msg {
		if !useCloud {
			_, _ = m.client.SaveConfigWithDockerLLM(ollamaURL, cfg.OllamaModel, timeoutVal, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
			_ = bridge.WriteLLMKeyConfig(appRoot, "ollama", "", "", "")
		} else {
			prov := bridge.DetectProviderFromAPIKey(apiKey)
			if prov == "" {
				if detected != "" {
					prov = detected
				} else {
					prov = "openai_compatible"
				}
			}
			modelDef := bridge.ActiveModel(&cfg)
			if info, ok := bridge.LookupCloudProvider(prov); ok {
				if apiURL == "" {
					apiURL = info.DefaultBaseURL
				}
				if modelDef == "" || modelDef == cfg.OllamaModel {
					modelDef = info.DefaultModel
				}
			}
			_ = bridge.WriteLLMKeyConfig(appRoot, prov, apiKey, modelDef, apiURL)
		}
		p, err := m.client.PingOllama()
		return pingOllamaDoneMsg{ping: p, err: err}
	}
}

func (m *ConfigModel) submitAIWizard() tea.Cmd {
	if m.isGenerationBusy() {
		m.aiErr = "Impossible de modifier le .env : une génération IA est en cours."
		return m.blockIfGenerating("modification du .env interdite")
	}
	if m.cfg == nil {
		return nil
	}
	if !m.validateAIConnectionStep() {
		m.aiStep = 1
		return nil
	}

	modelName := strings.TrimSpace(m.aiModelInput.Value())
	if modelName == "" {
		m.aiStep = 2
		m.aiFocus = 0
		m.aiErr = "Le nom du modèle IA ne peut pas être vide."
		m.syncAIFocus()
		return nil
	}

	timeoutVal, _ := strconv.ParseFloat(strings.TrimSpace(m.aiTimeoutInput.Value()), 64)
	effort := reasoningEffortOrder[m.aiEffortIdx]
	cfg := *m.cfg
	appRoot := m.appRoot

	m.aiErr = ""
	m.mode = cfgModeLoading
	m.loadingLabel = "save_cfg"

	if !m.aiUseCloud {
		baseURL := strings.TrimSpace(m.aiURLInput.Value())
		return func() tea.Msg {
			res, err := m.client.SaveConfigWithDockerLLM(baseURL, modelName, timeoutVal, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
			if err != nil || res == nil || !res.Success {
				if err == nil && res != nil && res.Error != "" {
					err = fmt.Errorf("%s", res.Error)
				}
				return providerSavedMsg{provider: "ollama", model: modelName, err: err}
			}
			_ = bridge.WriteLLMKeyConfig(appRoot, "ollama", "", "", "")
			_ = bridge.WriteReasoningEffortSetting(appRoot, effort)
			return providerSavedMsg{provider: "ollama", model: modelName}
		}
	}

	apiKey := strings.TrimSpace(m.aiKeyInput.Value())
	provider := bridge.DetectProviderFromAPIKey(apiKey)
	if provider == "" {
		if m.aiDetectedProv != "" {
			provider = m.aiDetectedProv
		} else {
			provider = "openai_compatible"
		}
	}
	apiURL := strings.TrimSpace(m.aiAPIURLInput.Value())
	if apiURL == "" {
		if info, ok := bridge.LookupCloudProvider(provider); ok {
			apiURL = info.DefaultBaseURL
		}
	}
	return func() tea.Msg {
		if err := bridge.WriteLLMKeyConfig(appRoot, provider, apiKey, modelName, apiURL); err != nil {
			return providerSavedMsg{provider: provider, model: modelName, err: err}
		}
		_ = bridge.WriteReasoningEffortSetting(appRoot, effort)
		if timeoutVal != cfg.TimeoutS {
			_, _ = m.client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, cfg.OllamaModel, timeoutVal, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
		}
		return providerSavedMsg{provider: provider, model: modelName}
	}
}

// --- Chemin 2 : Docker Ollama ---

func (m *ConfigModel) handleDockerKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	switch k {
	case "esc", "n", "N":
		m.mode = cfgModeHub
		return nil
	case "t", "T":
		return m.openDockerLogsView()
	case "up", "down", "k", "j", " ", "v", "V":
		if m.cfg != nil && m.cfg.DockerLLM {
			m.dockerRemoveVolumes = !m.dockerRemoveVolumes
		}
		return nil
	case "left", "right", "tab", "h", "l":
		m.dockerConfirmYes = !m.dockerConfirmYes
		return nil
	case "o", "O", "y", "Y":
		return m.executeDockerToggle()
	case "enter":
		if m.dockerConfirmYes {
			return m.executeDockerToggle()
		}
		m.mode = cfgModeHub
		return nil
	}
	return nil
}

func (m *ConfigModel) handleDockerLogsKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	switch k {
	case "esc", "q":
		m.mode = cfgModeDocker
		return nil
	case "r", "R":
		if m.client != nil && m.client.IsMock() {
			return nil
		}
		return tea.Batch(
			loadDockerStatusCmd(m.client),
			loadDockerLogsCmd(m.appRoot, m.isDockerContainerRunning()),
		)
	case "up", "k":
		m.dockerLogFollow = false
		if m.dockerLogScroll > 0 {
			m.dockerLogScroll--
		}
	case "down", "j":
		m.dockerLogScroll++
	case "pgup":
		m.dockerLogFollow = false
		m.dockerLogScroll = maxInt(0, m.dockerLogScroll-8)
	case "pgdown":
		m.dockerLogScroll += 8
	case "g", "home":
		m.dockerLogFollow = false
		m.dockerLogScroll = 0
	case "G", "end":
		m.dockerLogFollow = true
	}
	return nil
}

func (m *ConfigModel) executeDockerToggle() tea.Cmd {
	if m.isGenerationBusy() {
		m.mode = cfgModeHub
		return m.blockIfGenerating("modification Docker / .env interdite")
	}
	if m.cfg == nil {
		m.mode = cfgModeHub
		return nil
	}
	enable := !m.cfg.DockerLLM
	removeVolumes := !enable && m.dockerRemoveVolumes
	cfg := *m.cfg
	m.mode = cfgModeLoading
	m.loadingLabel = "docker"

	return func() tea.Msg {
		st, stErr := m.client.DockerOllamaStatus()
		stKnown := stErr == nil && st != nil && st.Success
		if enable {
			if !stKnown {
				return dockerActionDoneMsg{started: true, err: fmt.Errorf("Docker indisponible (vérifiez docker info)")}
			}
			if !st.Running {
				res, err := m.client.StartDockerOllama()
				if err != nil || res == nil || !res.Success {
					return dockerActionDoneMsg{started: true, res: res, err: err}
				}
			}
		} else if stKnown && st.Running {
			res, err := m.client.StopDockerOllamaWithVolumes(removeVolumes)
			if err != nil || res == nil || !res.Success {
				return dockerActionDoneMsg{started: false, removedVolumes: removeVolumes, res: res, err: err}
			}
		}
		resSave, errSave := m.client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, cfg.OllamaModel, cfg.TimeoutS, cfg.MockInterface, enable, cfg.MockAI)
		return dockerActionDoneMsg{started: enable, removedVolumes: removeVolumes, res: resSave, err: errSave}
	}
}

// --- Chemin 3 : Environnement Python ---

func (m *ConfigModel) handlePythonKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	const total = 4 // 0:PYTHON_BIN, 1:Vérifier, 2:Enregistrer, 3:Retour
	switch k {
	case "esc":
		m.pyFormE = ""
		m.mode = cfgModeHub
		return nil
	case "v", "V":
		if m.pyFocus != 0 {
			return m.startPythonVerify()
		}
	case "ctrl+s":
		return m.submitPythonSetting()
	case "ctrl+u":
		if m.pyFocus == 0 {
			m.pyInput.SetValue("")
			m.pyInput.CursorStart()
			m.pyFormE = ""
			return nil
		}
	case "tab", "down":
		m.pyFocus = (m.pyFocus + 1) % total
		m.syncPyFocus()
		return nil
	case "shift+tab", "up":
		m.pyFocus = (m.pyFocus - 1 + total) % total
		m.syncPyFocus()
		return nil
	case "left":
		if m.pyFocus > 1 {
			m.pyFocus--
			return nil
		}
	case "right":
		if m.pyFocus >= 1 && m.pyFocus < total-1 {
			m.pyFocus++
			return nil
		}
	case "enter":
		switch m.pyFocus {
		case 0:
			m.pyFocus = 2
			m.syncPyFocus()
			return nil
		case 1:
			return m.startPythonVerify()
		case 2:
			return m.submitPythonSetting()
		case 3:
			m.mode = cfgModeHub
			return nil
		}
	}
	if m.pyFocus == 0 {
		var cmd tea.Cmd
		m.pyInput, cmd = m.pyInput.Update(msg)
		m.pyFormE = ""
		return cmd
	}
	return nil
}

func (m *ConfigModel) submitPythonSetting() tea.Cmd {
	if m.isGenerationBusy() {
		m.pyFormE = "Impossible de modifier le .env : une génération IA est en cours."
		return m.blockIfGenerating("modification Python / .env interdite")
	}
	if m.cfg == nil {
		return nil
	}
	newPyBin := strings.TrimSpace(m.pyInput.Value())
	if newPyBin == "" {
		newPyBin = "auto"
	}
	cfg := *m.cfg
	appRoot := m.appRoot
	m.pyFormE = ""
	m.mode = cfgModeLoading
	m.loadingLabel = "python"

	return func() tea.Msg {
		lower := strings.ToLower(newPyBin)
		isAuto := lower == "auto" || lower == "clear" || lower == "vide"
		candidate := newPyBin
		if isAuto {
			candidate = ""
		}
		if !isAuto && filepath.Base(candidate) == "activate" {
			companion := filepath.Join(filepath.Dir(candidate), "python")
			if runtime.GOOS == "windows" {
				companion = filepath.Join(filepath.Dir(candidate), "python.exe")
			}
			if fi, errStat := os.Stat(companion); errStat == nil && !fi.IsDir() {
				candidate = companion
			}
		}
		rep, errCheck := bridge.VerifyPythonCandidate(appRoot, candidate, isAuto)
		if errCheck != nil || rep == nil || !rep.Success {
			reason := "prérequis manquants"
			if errCheck != nil {
				reason = errCheck.Error()
			} else if rep != nil && len(rep.MissingDeps) > 0 {
				reason = "dépendances manquantes : " + strings.Join(rep.MissingDeps, ", ")
			} else if rep != nil && rep.AppLoadError != "" {
				reason = rep.AppLoadError
			}
			return configSavedMsg{pyBinErr: "Python invalide : " + reason}
		}
		return configSavedMsg{
			res:          &models.ActionResult{Success: true, Message: fmt.Sprintf("Interpréteur Python validé (v%s).", rep.Version)},
			dockerLLM:    cfg.DockerLLM,
			pyBinUpdated: true,
			pyBin:        candidate,
		}
	}
}

// --- Chemin 4 : Préférences & Dépôt ---

func (m *ConfigModel) prefsTotalFields() int {
	if m.devMode {
		return 6 // 0:Notif, 1:MockUI, 2:MockIA, 3:Dépôt, 4:Enregistrer, 5:Annuler
	}
	return 4 // 0:Notif, 1:Dépôt, 2:Enregistrer, 3:Annuler
}

func (m *ConfigModel) handlePrefsKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	total := m.prefsTotalFields()
	repoIdx := total - 3
	saveIdx := total - 2
	cancelIdx := total - 1

	switch k {
	case "esc":
		m.mode = cfgModeHub
		return nil
	case "ctrl+s":
		return m.submitPrefs()
	case "o", "O":
		m.mode = cfgModeHub
		return func() tea.Msg { return openRepoModalMsg{} }
	case "tab", "down", "j":
		m.prefFocus = (m.prefFocus + 1) % total
	case "shift+tab", "up", "k":
		m.prefFocus = (m.prefFocus - 1 + total) % total
	case " ", "left", "right":
		switch m.prefFocus {
		case 0:
			m.prefNotif = !m.prefNotif
		case 1:
			if m.devMode {
				m.prefMockInterface = !m.prefMockInterface
			}
		case 2:
			if m.devMode {
				m.prefMockAI = !m.prefMockAI
			}
		case saveIdx:
			if k == " " {
				return m.submitPrefs()
			}
			m.prefFocus = cancelIdx
		case cancelIdx:
			if k == " " {
				m.mode = cfgModeHub
				return nil
			}
			m.prefFocus = saveIdx
		}
	case "enter":
		switch m.prefFocus {
		case repoIdx:
			m.mode = cfgModeHub
			return func() tea.Msg { return openRepoModalMsg{} }
		case saveIdx:
			return m.submitPrefs()
		case cancelIdx:
			m.mode = cfgModeHub
			return nil
		default:
			m.prefFocus = (m.prefFocus + 1) % total
		}
	}
	return nil
}

func (m *ConfigModel) submitPrefs() tea.Cmd {
	if m.isGenerationBusy() {
		m.mode = cfgModeHub
		return m.blockIfGenerating("modification des préférences (.env) interdite")
	}
	if m.cfg == nil {
		return nil
	}
	cfg := *m.cfg
	cfg.EnableNotifications = m.prefNotif
	if m.devMode {
		cfg.MockInterface = m.prefMockInterface
		cfg.MockAI = m.prefMockAI
	}
	appRoot := m.appRoot
	m.mode = cfgModeLoading
	m.loadingLabel = "save_cfg"

	return func() tea.Msg {
		ui.SetNotificationsEnabled(cfg.EnableNotifications)
		_ = bridge.WriteNotificationsSetting(appRoot, cfg.EnableNotifications)
		res, err := m.client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, cfg.OllamaModel, cfg.TimeoutS, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
		return configSavedMsg{res: res, err: err, dockerLLM: cfg.DockerLLM}
	}
}

// --- Sélecteur de modèle IA rapide ([L]) ---

func (m *ConfigModel) filteredModels() []string {
	q := strings.TrimSpace(m.modelSearch.Value())
	if q == "" {
		return m.modelsList
	}
	scored := core.FuzzyMatch(q, m.modelsList, func(s string) string { return s })
	out := make([]string, len(scored))
	for i, s := range scored {
		out[i] = s.Item
	}
	return out
}

func (m *ConfigModel) saveChosenModel(chosen string) tea.Cmd {
	if m.isGenerationBusy() {
		m.mode = cfgModeHub
		return m.blockIfGenerating("changement de modèle (.env) interdit")
	}
	if m.cfg == nil {
		return nil
	}
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		return nil
	}
	provider := bridge.ActiveProvider(m.cfg)
	if chosen == bridge.ActiveModel(m.cfg) && bridge.SessionModel() == "" {
		m.statusNote = fmt.Sprintf("%s est déjà le modèle configuré.", chosen)
		m.mode = cfgModeHub
		return nil
	}
	m.mode = cfgModeLoading
	m.loadingLabel = "save_model"
	cfg := *m.cfg
	appRoot := m.appRoot
	return func() tea.Msg {
		if provider != "ollama" {
			if err := bridge.WriteLLMKeyConfig(appRoot, provider, bridge.ActiveAPIKey(&cfg), chosen, bridge.ActiveBaseURL(&cfg)); err != nil {
				return modelSavedMsg{model: chosen, err: err}
			}
			return modelSavedMsg{model: chosen, res: &models.ActionResult{Success: true, Message: "Modèle enregistré"}}
		}
		res, err := m.client.SaveConfigWithDockerLLM(cfg.OllamaBaseURL, chosen, cfg.TimeoutS, cfg.MockInterface, cfg.DockerLLM, cfg.MockAI)
		return modelSavedMsg{model: chosen, res: res, err: err}
	}
}

func (m *ConfigModel) selectModelFromPicker(vis []string) tea.Cmd {
	if m.cfg == nil {
		return nil
	}
	// Dernière entrée = "✎ Saisir manuellement un modèle…"
	if m.modelCursor >= len(vis) {
		m.openModelManualInput(m.modelSearch.Value(), "")
		return nil
	}
	if m.modelCursor < 0 {
		m.modelCursor = 0
	}
	return m.saveChosenModel(vis[m.modelCursor])
}

func (m *ConfigModel) handleModelPickerKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()

	if m.modelManual {
		switch k {
		case "esc":
			if len(m.modelsList) > 0 {
				m.modelManual = false
				m.modelManualErr = ""
				m.modelManualInput.Blur()
			} else {
				m.mode = cfgModeHub
			}
			return nil
		case "ctrl+u":
			m.modelManualInput.SetValue("")
			m.modelManualInput.CursorStart()
			m.modelManualErr = ""
			return nil
		case "enter", "ctrl+s":
			val := strings.TrimSpace(m.modelManualInput.Value())
			if val == "" {
				m.modelManualErr = "Le nom du modèle ne peut pas être vide."
				return nil
			}
			return m.saveChosenModel(val)
		}
		var cmd tea.Cmd
		m.modelManualInput, cmd = m.modelManualInput.Update(msg)
		m.modelManualErr = ""
		return cmd
	}

	vis := m.filteredModels()
	maxIdx := len(vis) // len(vis) == entrée "Saisir manuellement"

	if m.modelFilter {
		switch k {
		case "esc":
			if m.modelSearch.Value() != "" {
				m.modelSearch.SetValue("")
				m.modelCursor = 0
			} else {
				m.modelFilter = false
				m.modelSearch.Blur()
			}
			return nil
		case "up":
			if m.modelCursor > 0 {
				m.modelCursor--
			}
			return nil
		case "down":
			if m.modelCursor < maxIdx {
				m.modelCursor++
			}
			return nil
		case "enter":
			return m.selectModelFromPicker(vis)
		}
		var cmd tea.Cmd
		m.modelSearch, cmd = m.modelSearch.Update(msg)
		m.modelCursor = 0
		return cmd
	}

	switch k {
	case "esc", "q":
		m.mode = cfgModeHub
	case "/":
		m.modelFilter = true
		m.modelSearch.Focus()
	case "up", "k":
		if m.modelCursor > 0 {
			m.modelCursor--
		}
	case "down", "j":
		if m.modelCursor < maxIdx {
			m.modelCursor++
		}
	case "enter":
		return m.selectModelFromPicker(vis)
	}
	return nil
}

// --- Validation URL ---

func validateAndNormalizeOllamaURL(raw string) (string, string) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", "L'URL du serveur ne peut pas être vide."
	}
	if strings.ContainsAny(v, " \t\n\r") {
		return "", "URL invalide : supprimez les espaces."
	}
	if !strings.Contains(v, "://") {
		v = "http://" + v
	}
	parsed, err := url.Parse(v)
	if err != nil || parsed.Host == "" {
		return "", "URL invalide (ex: http://localhost:11434)."
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "Protocole non supporté : utilisez http:// ou https://."
	}
	if port := parsed.Port(); port != "" {
		if p, errPort := strconv.Atoi(port); errPort != nil || p < 1 || p > 65535 {
			return "", fmt.Sprintf("Port invalide (%s) : choisissez entre 1 et 65535.", port)
		}
	}
	return strings.TrimRight(v, "/"), ""
}

// --- Rendu ---

func (m *ConfigModel) View() string {
	st := m.styles
	w := maxInt(56, m.width)
	h := maxInt(12, m.height)

	base := m.renderHub(w, h)

	switch m.mode {
	case cfgModeLoading:
		modalW := minInt(w-6, 56)
		modal := st.Modal.Width(modalW).Render(
			m.spin.View() + " " + st.Primary.Render(ansi.Truncate(m.loadingMessage(), maxInt(20, modalW-8), "…")),
		)
		return components.CompositeOverlay(base, modal, w, h)
	case cfgModeAIWizard:
		return components.CompositeOverlay(base, m.renderAIWizardModal(w, h), w, h)
	case cfgModeDocker:
		return components.CompositeOverlay(base, m.renderDockerModal(w, h), w, h)
	case cfgModeDockerLogs:
		return components.CompositeOverlay(base, m.renderDockerLogsModal(w, h), w, h)
	case cfgModePython:
		return components.CompositeOverlay(base, m.renderPythonModal(w, h), w, h)
	case cfgModePrefs:
		return components.CompositeOverlay(base, m.renderPrefsModal(w, h), w, h)
	case cfgModePingResult:
		return components.CompositeOverlay(base, m.renderPingModal(w, h), w, h)
	case cfgModeModelPicker:
		return components.CompositeOverlay(base, m.renderModelPickerModal(w, h), w, h)
	}
	return base
}

func (m *ConfigModel) loadingMessage() string {
	switch m.loadingLabel {
	case "ping":
		return "Test de joignabilité du fournisseur IA..."
	case "models", "wizard_models":
		return "Récupération des modèles disponibles..."
	case "python":
		return "Vérification de l'environnement Python..."
	case "save_model":
		return "Enregistrement du modèle dans le .env..."
	case "save_cfg":
		return "Sauvegarde de la configuration (.env)..."
	case "docker":
		return "Pilotage du conteneur Docker Ollama..."
	default:
		return "Chargement..."
	}
}

func (m *ConfigModel) formatPythonDisplay() string {
	if m.cfg == nil {
		return "Auto (.venv)"
	}
	appRoot := m.appRoot
	if appRoot == "" {
		appRoot = bridge.FindAppRoot()
	}
	shorten := func(p string) string {
		if appRoot != "" && strings.HasPrefix(p, appRoot) {
			if rel, err := filepath.Rel(appRoot, p); err == nil && !strings.HasPrefix(rel, "..") {
				return "./" + filepath.ToSlash(rel)
			}
		}
		return p
	}
	if m.cfg.PythonBin != "" {
		return shorten(m.cfg.PythonBin) + " (PYTHON_BIN)"
	}
	if m.cfg.ResolvedPythonBin != "" {
		return shorten(m.cfg.ResolvedPythonBin) + " (auto .venv)"
	}
	return "Auto (.venv)"
}

func (m *ConfigModel) formatOllamaLiveBadge() string {
	st := m.styles
	if m.livePing == nil {
		return ""
	}
	if m.livePing.Reachable {
		return st.Success.Render(fmt.Sprintf("● %d ms", m.livePing.LatencyMs))
	}
	return st.Danger.Render("○ hors ligne")
}

func (m *ConfigModel) renderHub(w, h int) string {
	st := m.styles
	headerText := st.Title.Render("⚙  Configuration")
	if w >= 78 {
		headerText += "   " + st.Muted.Render("Choisissez un parcours à configurer")
	}
	header := ansi.Truncate(headerText, w, "…")

	var alertLine string
	alertRows := 0
	if m.statusErr != "" {
		alertLine = st.ToastError.Render("✗ " + ansi.Truncate(m.statusErr, maxInt(20, w-6), "…"))
		alertRows = 1
	} else if m.statusNote != "" {
		alertLine = st.ToastOK.Render("✓ " + ansi.Truncate(m.statusNote, maxInt(20, w-6), "…"))
		alertRows = 1
	}

	// Barre inférieure sobre (4 actions max, jamais sur 2 lignes)
	var footerBar string
	if w >= 76 {
		footerBar = strings.Join([]string{
			st.ButtonActive.Padding(0, 1).Render("[Entrée] Ouvrir"),
			st.Button.Padding(0, 1).Render("[T] Tester IA"),
			st.Button.Padding(0, 1).Render("[L] Modèle"),
			st.Button.Padding(0, 1).Render("[Esc] Retour"),
		}, " ")
	} else {
		footerBar = strings.Join([]string{
			st.ButtonActive.Padding(0, 0).Render("[Entrée]Ouvrir"),
			st.Button.Padding(0, 0).Render("[T]Ping"),
			st.Button.Padding(0, 0).Render("[L]Modèle"),
			st.Button.Padding(0, 0).Render("[Esc]Retour"),
		}, " ")
	}
	footerBar = ansi.Truncate(footerBar, w, "…")

	headerGap := 0
	if h >= 18 {
		headerGap = 1
	}
	footerGap := 0
	if h >= 16 {
		footerGap = 1
	}
	paneInnerH := maxInt(8, h-(1+alertRows+headerGap+2+footerGap+1))
	paneVPad := 0
	if paneInnerH >= 12 {
		paneVPad = 1
	}

	var body string
	if w >= 94 {
		leftW := 40
		rightW := maxInt(44, w-leftW-5)
		leftPane := st.PaneFocused.Padding(paneVPad, 2).Width(leftW).Height(paneInnerH).
			Render(m.renderHubMenuList(leftW-4, paneInnerH-2*paneVPad))
		rightPane := st.Pane.Padding(paneVPad, 2).Width(rightW).Height(paneInnerH).
			Render(m.renderHubDetailPreview(rightW - 4))
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	} else {
		boxW := maxInt(44, w-2)
		body = st.PaneFocused.Padding(paneVPad, 2).Width(boxW).Height(paneInnerH).
			Render(m.renderHubMenuList(boxW-4, paneInnerH-2*paneVPad))
	}

	parts := []string{header}
	if alertRows > 0 {
		parts = append(parts, alertLine)
	}
	if headerGap > 0 {
		parts = append(parts, "")
	}
	parts = append(parts, body)
	if footerGap > 0 {
		parts = append(parts, "")
	}
	parts = append(parts, footerBar)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m *ConfigModel) renderHubMenuList(innerW, availH int) string {
	st := m.styles
	aiSum := "Chargement..."
	dockerSum := "Inconnu"
	pySum := m.formatPythonDisplay()
	prefSum := "Alertes"

	if m.cfg != nil {
		prov := bridge.ProviderDisplayName(bridge.ActiveProvider(m.cfg))
		aiSum = fmt.Sprintf("%s · %s", prov, bridge.ActiveModel(m.cfg))
		if m.livePing != nil && m.livePing.Reachable {
			aiSum += fmt.Sprintf(" · %dms", m.livePing.LatencyMs)
		}
		if m.cfg.DockerLLM {
			dockerSum = "Activé"
		} else {
			dockerSum = "Désactivé"
		}
		if m.isDockerContainerRunning() {
			if m.dockerLogs != nil && (m.dockerLogs.Phase == "starting" || m.dockerLogs.Phase == "pulling") {
				if m.dockerLogs.Percent >= 0 {
					dockerSum += fmt.Sprintf(" · Préparation %d%%", m.dockerLogs.Percent)
				} else {
					dockerSum += " · En préparation…"
				}
			} else {
				dockerSum += " · Prêt"
			}
		} else if m.isDockerKnown() {
			dockerSum += " · Arrêté"
		}
		prefSum = "Alertes " + boolText(m.cfg.EnableNotifications)
		if m.devMode {
			prefSum += " · --dev"
		}
	}

	items := []struct {
		glyph   string
		title   string
		summary string
	}{
		{"◆", "1. Configurer l'IA", aiSum},
		{"▣", "2. Docker Ollama", dockerSum},
		{"▸", "3. Environnement Python", pySum},
		{"◇", "4. Préférences & Dépôt", prefSum},
	}

	compactList := availH < 10
	var lines []string
	for i, it := range items {
		sel := i == m.hubCursor
		marker := "  "
		tStyle := st.Secondary
		if sel {
			marker = st.Accent.Render("▎ ")
			tStyle = st.Heading
		}
		if compactList {
			left := marker + tStyle.Render(it.glyph+" "+it.title)
			rem := maxInt(8, innerW-ansi.StringWidth(left)-2)
			lines = append(lines, left+"  "+st.Muted.Render(ansi.Truncate(it.summary, rem, "…")))
		} else {
			lines = append(lines,
				marker+tStyle.Render(it.glyph+" "+it.title),
				"    "+st.Muted.Render(ansi.Truncate(it.summary, maxInt(14, innerW-4), "…")),
			)
		}
	}
	return strings.Join(lines, "\n")
}

func (m *ConfigModel) renderHubDetailPreview(innerW int) string {
	st := m.styles
	if m.cfg == nil {
		return st.Muted.Render("Chargement de la configuration...")
	}
	valW := maxInt(18, innerW-14)

	switch m.hubCursor {
	case 0: // IA
		prov := bridge.ActiveProvider(m.cfg)
		provLabel := bridge.ProviderDisplayName(prov)
		effURL := bridge.ActiveBaseURL(m.cfg)
		pingBadge := m.formatOllamaLiveBadge()
		urlW := valW
		if pingBadge != "" {
			urlW = maxInt(16, valW-ansi.StringWidth(pingBadge)-2)
		}
		urlVal := st.Info.Render(ansi.Truncate(effURL, urlW, "…"))
		if pingBadge != "" {
			urlVal += "  " + pingBadge
		}
		lines := []string{
			st.Title.Render("◆ Intelligence Artificielle"),
			"",
			st.KVRow("Mode", st.Secondary.Render(provLabel), 11),
			st.KVRow("Serveur", urlVal, 11),
			st.KVRow("Modèle", st.Gold.Render(ansi.Truncate(bridge.ActiveModel(m.cfg), valW, "…")), 11),
			st.KVRow("Effort", st.Info.Render(bridge.ReasoningEffortDisplayName(m.cfg.LLMReasoningEffort)), 11),
			st.KVRow("Timeout", st.Secondary.Render(fmt.Sprintf("%.0fs", m.cfg.TimeoutS)), 11),
		}
		if prov != "ollama" {
			lines = append(lines, st.KVRow("Clé API", st.Secondary.Render(bridge.MaskAPIKey(bridge.ActiveAPIKey(m.cfg))), 11))
		}
		lines = append(lines, "", st.Muted.Render("Appuyez sur Entrée pour lancer l'assistant (Mode → Connexion → Modèle)."))
		return strings.Join(lines, "\n")

	case 1: // Docker
		state := st.StatusDot("Arrêté", false)
		if !m.isDockerKnown() {
			state = st.Danger.Render("✗ Indisponible")
		} else if m.isDockerContainerRunning() {
			state = st.StatusDot("En cours", true)
		}
		lines := []string{
			st.Title.Render("▣ Docker Ollama"),
			"",
			st.KVRow("Mode", st.StatusDot(boolText(m.cfg.DockerLLM), m.cfg.DockerLLM), 11),
			st.KVRow("Conteneur", state, 11),
		}
		lines = append(lines, m.renderDockerPrepRows("Préparation", 11, valW, minInt(28, maxInt(12, valW-14)))...)
		lines = append(lines, st.KVRow("URL locale", st.Info.Render(bridge.DockerOllamaBaseURL), 11))
		if m.isDockerKnown() && m.cfg.DockerLLM && !m.isDockerContainerRunning() {
			lines = append(lines, "", st.Danger.Render("⚠ Mode Docker activé mais conteneur arrêté."))
		} else if m.isDockerKnown() && !m.cfg.DockerLLM && m.isDockerContainerRunning() {
			lines = append(lines, "", st.Warning.Render("⚠ Conteneur actif alors que le mode Docker est désactivé."))
		}
		lines = append(lines, "", st.Muted.Render("Appuyez sur Entrée pour activer/démarrer ou désactiver/arrêter."))
		return strings.Join(lines, "\n")

	case 2: // Python
		lines := []string{
			st.Title.Render("▸ Environnement Python"),
			"",
			st.KVRow("Binaire", st.Secondary.Render(ansi.Truncate(m.formatPythonDisplay(), valW, "…")), 11),
		}
		if m.pyReport != nil {
			if m.pyReport.Success {
				lines = append(lines, st.KVRow("Santé", st.Success.Render(fmt.Sprintf("✓ Python %s · GitPython & PyYAML OK", m.pyReport.Version)), 11))
			} else {
				lines = append(lines, st.KVRow("Santé", st.Danger.Render("✗ Environnement incomplet"), 11))
			}
		}
		lines = append(lines, "", st.Muted.Render("Appuyez sur Entrée pour vérifier ou modifier PYTHON_BIN."))
		return strings.Join(lines, "\n")

	default: // Préférences
		lines := []string{
			st.Title.Render("◇ Préférences & Dépôt"),
			"",
			st.KVRow("Alertes IA", st.StatusDot(boolText(m.cfg.EnableNotifications), m.cfg.EnableNotifications), 11),
		}
		if m.devMode {
			lines = append(lines,
				st.KVRow("Mock UI", st.StatusDot(boolText(m.cfg.MockInterface), m.cfg.MockInterface), 11),
				st.KVRow("Mock IA", st.StatusDot(boolText(m.cfg.MockAI), m.cfg.MockAI), 11),
			)
		}
		lines = append(lines, "", st.Muted.Render("Appuyez sur Entrée pour modifier les préférences ou changer de dépôt."))
		return strings.Join(lines, "\n")
	}
}

// --- Rendu des 4 chemins ---

func (m *ConfigModel) renderAIWizardModal(w, h int) string {
	st := m.styles
	boxW, labelW, fieldBoxW, _ := m.modalLayout(w)
	innerW := boxW - 4
	compact := h < 20

	stepBadge := func(idx int, name string) string {
		if idx == m.aiStep {
			return st.Accent.Render(fmt.Sprintf("● %d. %s", idx+1, name))
		}
		if idx < m.aiStep {
			return st.Success.Render(fmt.Sprintf("✓ %d. %s", idx+1, name))
		}
		return st.Muted.Render(fmt.Sprintf("○ %d. %s", idx+1, name))
	}
	stepper := stepBadge(0, "Mode") + st.Muted.Render(" › ") + stepBadge(1, "Connexion") + st.Muted.Render(" › ") + stepBadge(2, "Modèle")

	inputRow := func(focused bool, label, view string) string {
		marker := "  "
		lbl := st.Secondary.Width(labelW).Render(label)
		box := lipgloss.NewStyle().Foreground(st.Theme.TextSecondary).Width(fieldBoxW).Padding(0, 1)
		if focused {
			marker = st.Accent.Render("▎ ")
			lbl = st.Heading.Width(labelW).Render(label)
			box = lipgloss.NewStyle().Background(st.Theme.Elevated).Foreground(st.Theme.TextPrimary).Width(fieldBoxW).Padding(0, 1)
		}
		return marker + lbl + " " + box.Render(view)
	}

	lines := []string{
		st.Title.Render("◆ Assistant Configuration IA"),
		ansi.Truncate(stepper, innerW, "…"),
	}
	if !compact {
		lines = append(lines, "")
	}

	switch m.aiStep {
	case 0:
		opt := func(selected bool, title, desc string) []string {
			mkr, ts := "  ○ ", st.Secondary
			if selected {
				mkr, ts = st.Accent.Render("▎ ● "), st.Heading
			}
			return []string{
				mkr + ts.Render(title),
				"     " + st.Muted.Render(ansi.Truncate(desc, maxInt(16, innerW-5), "…")),
			}
		}
		lines = append(lines, opt(!m.aiUseCloud, "Serveur Ollama (URL locale ou distante)", "Recommandé en local ou serveur IUT (ex: http://10.22.28.190:11434)")...)
		lines = append(lines, opt(m.aiUseCloud, "Fournisseur Cloud (Clé API)", "OpenAI, Anthropic, Gemini, Mistral, Groq, OpenRouter… (détection auto)")...)
		if !compact {
			lines = append(lines, "")
		}
		lines = append(lines, st.ButtonActive.Render("[Entrée] Suivant ›")+"  "+st.Button.Render("[Esc] Annuler"))

	case 1:
		if !m.aiUseCloud {
			lines = append(lines,
				inputRow(m.aiFocus == 0, "URL Serveur", m.aiURLInput.View()),
				inputRow(m.aiFocus == 1, "Timeout (s)", m.aiTimeoutInput.View()),
			)
			if m.cfg != nil && m.cfg.DockerLLM {
				lines = append(lines, st.Info.Render(ansi.Truncate("ℹ Docker actif : runtime sur "+bridge.DockerOllamaBaseURL, innerW, "…")))
			}
		} else {
			lines = append(lines,
				inputRow(m.aiFocus == 0, "Clé API", m.aiKeyInput.View()),
				inputRow(m.aiFocus == 1, "URL API", m.aiAPIURLInput.View()),
				inputRow(m.aiFocus == 2, "Timeout (s)", m.aiTimeoutInput.View()),
			)
			if m.aiDetectedProv != "" {
				lines = append(lines, st.Success.Render("✓ Fournisseur détecté : "+bridge.ProviderDisplayName(m.aiDetectedProv)))
			} else {
				lines = append(lines, st.Muted.Render(ansi.Truncate("Confidentialité : vos diffs seront envoyés à l'API choisie.", innerW, "…")))
			}
		}
		if m.aiErr != "" {
			lines = append(lines, st.Danger.Render(ansi.Truncate("✗ "+m.aiErr, innerW, "…")))
		}
		nextIdx := 2
		prevIdx := 3
		if m.aiUseCloud {
			nextIdx, prevIdx = 3, 4
		}
		nextBtn := st.Button.Render("[Entrée] Suivant ›")
		if m.aiFocus == nextIdx {
			nextBtn = st.ButtonActive.Render("[Entrée] Suivant ›")
		}
		prevBtn := st.Button.Render("‹ Précédent")
		if m.aiFocus == prevIdx {
			prevBtn = st.ButtonActive.Render("‹ Précédent")
		}
		if !compact {
			lines = append(lines, "")
		}
		lines = append(lines, nextBtn+"  "+prevBtn+"  "+st.Muted.Render("Ctrl+U vider"))

	case 2:
		effText := bridge.ReasoningEffortDisplayName(reasoningEffortOrder[m.aiEffortIdx])
		if !m.aiModelManual && len(m.aiModels) > 0 {
			totalItems := len(m.aiModels) + 1
			maxRows := minInt(7, maxInt(3, h-11))
			start := 0
			if m.aiModelCursor >= maxRows {
				start = m.aiModelCursor - maxRows + 1
			}
			end := minInt(totalItems, start+maxRows)
			activeModel := ""
			if m.cfg != nil {
				activeModel = bridge.ActiveModel(m.cfg)
			}
			for i := start; i < end; i++ {
				cur, style := "  ", st.Secondary
				if i == m.aiModelCursor {
					cur, style = st.Accent.Render("▎ "), st.Heading
				}
				if i == len(m.aiModels) {
					ms := st.Info
					if i == m.aiModelCursor {
						ms = st.Heading
					}
					lines = append(lines, cur+ms.Render("✎ Saisir manuellement un modèle…"))
					continue
				}
				name := m.aiModels[i]
				tag := ""
				if name == activeModel {
					tag = "  " + st.Pill("ACTIF", st.Theme.Success)
				}
				lines = append(lines, cur+style.Render(ansi.Truncate(name, maxInt(16, innerW-4-ansi.StringWidth(tag)), "…"))+tag)
			}
			lines = append(lines,
				st.Muted.Render("Effort IA : ")+st.Pill("◀ "+effText+" ▶", st.Theme.Info),
				st.Muted.Render(ansi.Truncate("↑/↓ modèle · ←/→ effort · Entrée valider · Esc annuler", innerW, "…")),
			)
			break
		}

		if m.aiModelHint != "" {
			lines = append(lines, st.Warning.Render(ansi.Truncate("⚠ "+m.aiModelHint, innerW, "…")))
		}
		lines = append(lines, inputRow(m.aiFocus == 0, "Modèle IA", m.aiModelInput.View()))
		effPill := st.Pill(effText, st.Theme.Info)
		effMarker, effLbl := "  ", st.Secondary.Width(labelW).Render("Effort IA")
		if m.aiFocus == 1 {
			effMarker = st.Accent.Render("▎ ")
			effLbl = st.Heading.Width(labelW).Render("Effort IA")
			effPill = st.ButtonActive.Padding(0, 1).Render("◀ " + effText + " ▶")
		}
		lines = append(lines, effMarker+effLbl+" "+effPill)
		if m.aiErr != "" {
			lines = append(lines, st.Danger.Render(ansi.Truncate("✗ "+m.aiErr, innerW, "…")))
		}
		saveBtn := st.Button.Render("[Ctrl+S] Enregistrer")
		if m.aiFocus == 2 {
			saveBtn = st.ButtonOK.Render("[Ctrl+S] Enregistrer")
		}
		prevLabel := "‹ Précédent"
		if len(m.aiModels) > 0 {
			prevLabel = "‹ Liste"
		}
		prevBtn := st.Button.Render(prevLabel)
		if m.aiFocus == 3 {
			prevBtn = st.ButtonActive.Render(prevLabel)
		}
		if !compact {
			lines = append(lines, "")
		}
		lines = append(lines, saveBtn+"  "+prevBtn+"  "+st.Button.Render("[Esc] Annuler"))
	}

	modalStyle := st.Modal.Width(boxW)
	if compact {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *ConfigModel) formatDockerPrepText(maxW int) string {
	st := m.styles
	if !m.isDockerContainerRunning() {
		return st.Muted.Render("○ Arrêté")
	}
	if m.dockerLogs == nil {
		return st.Info.Render("◐ Vérification…")
	}
	lbl := ansi.Truncate(m.dockerLogs.ProgressLabel, maxInt(16, maxW-3), "…")
	switch m.dockerLogs.Phase {
	case "ready":
		return st.Success.Render("✓ " + lbl)
	case "pulling", "starting":
		return st.Warning.Render("◐ " + lbl)
	case "error":
		return st.Danger.Render("✗ " + lbl)
	default:
		return st.Muted.Render("○ " + lbl)
	}
}

func (m *ConfigModel) renderDockerPrepRows(label string, labelW, maxW, barW int) []string {
	st := m.styles
	if m.isDockerContainerRunning() && m.dockerLogs != nil && m.dockerLogs.Phase == "pulling" && m.dockerLogs.Percent >= 0 {
		raw := m.dockerLogs.ProgressLabel
		title := raw
		sizeSuffix := ""
		if idx := strings.Index(raw, " : "); idx >= 0 {
			title = strings.TrimSpace(raw[:idx]) + "…"
			rest := raw[idx+3:]
			if pIdx := strings.Index(rest, "("); pIdx >= 0 {
				sizeSuffix = " " + strings.TrimSpace(rest[pIdx:])
			}
		}
		titleLine := st.Warning.Render("◐ " + ansi.Truncate(title, maxInt(16, maxW-3), "…"))
		barLine := renderMiniProgressBar(m.dockerLogs.Percent, barW, st)
		if sizeSuffix != "" {
			barLine += st.Muted.Render(sizeSuffix)
		}
		return []string{
			st.KVRow(label, titleLine, labelW),
			st.KVRow("", barLine, labelW),
		}
	}
	return []string{st.KVRow(label, m.formatDockerPrepText(maxW), labelW)}
}

func renderMiniProgressBar(pct, width int, st theme.Styles) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := (pct * width) / 100
	if filled > width {
		filled = width
	}
	return st.Success.Render(strings.Repeat("█", filled)) + st.Muted.Render(strings.Repeat("░", width-filled)) + " " + st.Heading.Render(fmt.Sprintf("%d%%", pct))
}

func (m *ConfigModel) renderDockerModal(w, h int) string {
	st := m.styles
	boxW := minInt(w-4, 72)
	innerW := boxW - 4
	enable := m.cfg == nil || !m.cfg.DockerLLM

	actionLabel := "Activer et démarrer"
	subInfo := fmt.Sprintf("URL runtime : %s (.env préservé)", bridge.DockerOllamaBaseURL)
	if !enable {
		actionLabel = "Désactiver et arrêter"
		if m.cfg != nil {
			subInfo = fmt.Sprintf("Retour sur l'URL : %s", m.cfg.OllamaBaseURL)
		}
	}

	yesBtn, noBtn := st.Button.Padding(0, 1).Render("[O] "+actionLabel), st.ButtonActive.Padding(0, 1).Render("[Esc] Retour")
	if m.dockerConfirmYes {
		yesBtn, noBtn = st.ButtonOK.Padding(0, 1).Render("[O] "+actionLabel), st.Button.Padding(0, 1).Render("[Esc] Retour")
	}
	termBtn := st.Button.Padding(0, 1).Render("[T] Terminal Docker")

	lines := []string{
		st.Title.Render("▣ Docker Ollama"),
	}
	lines = append(lines, m.renderDockerPrepRows("Préparation", 11, maxInt(18, innerW-13), minInt(24, maxInt(10, innerW-28)))...)
	lines = append(lines,
		"",
		st.Primary.Width(innerW).Render(fmt.Sprintf("Voulez-vous %s le conteneur Ollama via Docker Compose ?", strings.ToLower(actionLabel))),
		st.Muted.Render(ansi.Truncate(subInfo, innerW, "…")),
	)
	if !enable {
		keepLine := "  ○ Garder les données (docker compose down)"
		purgeLine := "  ○ Supprimer les données (docker compose down -v)"
		if !m.dockerRemoveVolumes {
			keepLine = st.Accent.Render("▎ ● ") + st.Heading.Render("Garder les données (docker compose down)")
			purgeLine = st.Secondary.Render(purgeLine)
		} else {
			keepLine = st.Secondary.Render(keepLine)
			purgeLine = st.Danger.Render("▎ ● Supprimer les données (docker compose down -v)")
		}
		lines = append(lines,
			"",
			st.Muted.Render("Options d'arrêt (↑/↓ ou [V]) :"),
			ansi.Truncate(keepLine, innerW, "…"),
			ansi.Truncate(purgeLine, innerW, "…"),
		)
	}
	lines = append(lines,
		"",
		ansi.Truncate(yesBtn+" "+termBtn+" "+noBtn, innerW, "…"),
	)
	modalStyle := st.Modal.Width(boxW)
	if h < 18 {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *ConfigModel) renderDockerLogsModal(w, h int) string {
	st := m.styles
	boxW := minInt(w-4, 86)
	innerW := boxW - 4
	compact := h < 18

	headerLeft := st.Title.Render("▣ Terminal Docker (gitelligence-ollama)")
	lines := []string{
		ansi.Truncate(headerLeft, innerW, "…"),
	}
	lines = append(lines, m.renderDockerPrepRows("Statut", 7, maxInt(18, innerW-9), minInt(28, maxInt(12, innerW-26)))...)

	chrome := 8
	if compact {
		chrome = 6
	}
	vpH := maxInt(4, h-chrome)

	var logLines []string
	if m.dockerLogs != nil && len(m.dockerLogs.Lines) > 0 {
		logLines = m.dockerLogs.Lines
	} else if !m.isDockerContainerRunning() {
		logLines = []string{"Le conteneur gitelligence-ollama est arrêté. Lancez-le depuis [O] pour voir sa sortie ici."}
	} else {
		logLines = []string{"En attente des logs Docker (docker compose logs ollama)…"}
	}

	maxScroll := maxInt(0, len(logLines)-vpH)
	if m.dockerLogFollow || m.dockerLogScroll > maxScroll {
		m.dockerLogScroll = maxScroll
	}
	end := minInt(len(logLines), m.dockerLogScroll+vpH)
	visible := make([]string, 0, vpH)
	for i := m.dockerLogScroll; i < end; i++ {
		visible = append(visible, st.Secondary.Render(ansi.Truncate(logLines[i], maxInt(16, innerW-2), "…")))
	}
	for len(visible) < vpH {
		visible = append(visible, "")
	}

	termBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(st.Theme.Border).
		Width(innerW - 2).
		Render(strings.Join(visible, "\n"))

	lines = append(lines,
		termBox,
		st.Muted.Render(ansi.Truncate("[R] Rafraîchir · ↑/↓ défiler · G bas · [Esc] Retour", innerW, "…")),
	)

	modalStyle := st.Modal.Width(boxW)
	if compact {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *ConfigModel) renderPythonModal(w, h int) string {
	st := m.styles
	boxW, labelW, fieldBoxW, _ := m.modalLayout(w)
	innerW := boxW - 4
	compact := h < 19

	lines := []string{st.Title.Render("▸ Environnement Python")}
	if !compact {
		lines = append(lines, "")
	}
	if m.pyErr != nil {
		lines = append(lines, st.Danger.Render(ansi.Truncate("✗ "+m.pyErr.Error(), innerW, "…")))
	} else if m.pyReport != nil {
		if m.pyReport.Success {
			lines = append(lines, st.Success.Render(fmt.Sprintf("✓ Python %s · GitPython, PyYAML & backend OK", m.pyReport.Version)))
		} else {
			lines = append(lines, st.Danger.Render("✗ Environnement Python incomplet"))
			if len(m.pyReport.MissingDeps) > 0 {
				lines = append(lines, st.Warning.Render("Manquants : "+strings.Join(m.pyReport.MissingDeps, ", ")))
			}
		}
	}

	marker, lbl := "  ", st.Secondary.Width(labelW).Render("PYTHON_BIN")
	box := lipgloss.NewStyle().Foreground(st.Theme.TextSecondary).Width(fieldBoxW).Padding(0, 1)
	if m.pyFocus == 0 {
		marker = st.Accent.Render("▎ ")
		lbl = st.Heading.Width(labelW).Render("PYTHON_BIN")
		box = lipgloss.NewStyle().Background(st.Theme.Elevated).Foreground(st.Theme.TextPrimary).Width(fieldBoxW).Padding(0, 1)
	}
	lines = append(lines, marker+lbl+" "+box.Render(m.pyInput.View()))
	if m.pyFormE != "" {
		lines = append(lines, st.Danger.Render(ansi.Truncate("✗ "+m.pyFormE, innerW, "…")))
	}

	vBtn := st.Button.Render("[V] Vérifier")
	if m.pyFocus == 1 {
		vBtn = st.ButtonActive.Render("[V] Vérifier")
	}
	sBtn := st.Button.Render("[Ctrl+S] Enregistrer")
	if m.pyFocus == 2 {
		sBtn = st.ButtonOK.Render("[Ctrl+S] Enregistrer")
	}
	rBtn := st.Button.Render("[Esc] Retour")
	if m.pyFocus == 3 {
		rBtn = st.ButtonActive.Render("[Esc] Retour")
	}
	if !compact {
		lines = append(lines, "")
	}
	lines = append(lines, ansi.Truncate(vBtn+" "+sBtn+" "+rBtn, innerW, "…"))

	modalStyle := st.Modal.Width(boxW)
	if compact {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *ConfigModel) renderPrefsModal(w, h int) string {
	st := m.styles
	boxW, labelW, _, _ := m.modalLayout(w)
	compact := h < 19

	toggleRow := func(idx int, label string, val bool) string {
		marker, lbl := "  ", st.Secondary.Width(labelW).Render(label)
		if m.prefFocus == idx {
			marker = st.Accent.Render("▎ ")
			lbl = st.Heading.Width(labelW).Render(label)
		}
		return marker + lbl + " " + st.ToggleSwitch(val, m.prefFocus == idx)
	}

	lines := []string{st.Title.Render("◇ Préférences & Dépôt")}
	if !compact {
		lines = append(lines, "")
	}
	lines = append(lines, toggleRow(0, "Alertes IA", m.prefNotif))
	if m.devMode {
		lines = append(lines,
			toggleRow(1, "Mock UI", m.prefMockInterface),
			toggleRow(2, "Mock IA", m.prefMockAI),
		)
	}

	total := m.prefsTotalFields()
	repoIdx, saveIdx, cancelIdx := total-3, total-2, total-1
	repoBtn := st.Button.Render("[O] Changer de dépôt (--repo)")
	if m.prefFocus == repoIdx {
		repoBtn = st.ButtonActive.Render("[O] Changer de dépôt (--repo)")
	}
	saveBtn := st.Button.Render("[Ctrl+S] Enregistrer")
	if m.prefFocus == saveIdx {
		saveBtn = st.ButtonOK.Render("[Ctrl+S] Enregistrer")
	}
	cancelBtn := st.Button.Render("[Esc] Annuler")
	if m.prefFocus == cancelIdx {
		cancelBtn = st.ButtonActive.Render("[Esc] Annuler")
	}

	lines = append(lines, repoBtn)
	if !compact {
		lines = append(lines, "")
	}
	lines = append(lines, saveBtn+"  "+cancelBtn)

	modalStyle := st.Modal.Width(boxW)
	if compact {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *ConfigModel) renderPingModal(w, h int) string {
	st := m.styles
	boxW := minInt(w-4, 70)
	innerW := boxW - 4
	compact := h < 18

	serverLabel := m.pingURL
	if serverLabel == "" && m.cfg != nil {
		serverLabel = bridge.ActiveBaseURL(m.cfg)
	}
	var lines []string
	if m.pingErr != nil || m.pingRes == nil || !m.pingRes.Reachable {
		detail := "Serveur injoignable"
		if m.pingErr != nil {
			detail = m.pingErr.Error()
		} else if m.pingRes != nil && m.pingRes.Error != "" {
			detail = m.pingRes.Error
		}
		lines = append(lines,
			st.Danger.Render("✗ Fournisseur IA injoignable"),
			st.Muted.Render("Serveur : "+ansi.Truncate(serverLabel, maxInt(16, innerW-10), "…")),
			"",
			st.Primary.Render(ansi.Truncate(detail, innerW, "…")),
			"",
			st.ButtonActive.Render("[M] Modifier l'IA")+"  "+st.Button.Render("[T] Réessayer")+"  "+st.Button.Render("[Esc] Fermer"),
		)
	} else {
		lines = append(lines,
			st.Success.Render(fmt.Sprintf("✓ Connexion réussie (%d ms)", m.pingRes.LatencyMs)),
			st.Muted.Render("Serveur : "+ansi.Truncate(serverLabel, maxInt(16, innerW-10), "…")),
			st.Heading.Render(fmt.Sprintf("%d modèle(s) disponible(s) :", len(m.pingRes.InstalledModels))),
		)
		maxVisible := minInt(7, maxInt(3, h-10))
		activeModel := ""
		if m.cfg != nil {
			activeModel = bridge.ActiveModel(m.cfg)
		}
		for i, name := range m.pingRes.InstalledModels {
			if i >= maxVisible {
				lines = append(lines, st.Muted.Render(fmt.Sprintf("  … et %d autre(s)", len(m.pingRes.InstalledModels)-maxVisible)))
				break
			}
			tag := ""
			if name == activeModel {
				tag = "  " + st.Pill("ACTIF", st.Theme.Success)
			}
			lines = append(lines, "  "+st.AccentAlt.Render("▸ ")+st.Primary.Render(ansi.Truncate(name, maxInt(16, innerW-14), "…"))+tag)
		}
		var btns []string
		if len(m.pingRes.InstalledModels) > 0 {
			btns = append(btns, st.Button.Render("[L] Choisir modèle"))
		}
		btns = append(btns, st.ButtonActive.Render("[Entrée / Esc] Fermer"))
		lines = append(lines, "", strings.Join(btns, "  "))
	}

	modalStyle := st.Modal.Width(boxW)
	if compact {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *ConfigModel) renderModelPickerModal(w, h int) string {
	st := m.styles
	boxW := minInt(w-4, 72)
	innerW := boxW - 4
	compact := h < 19

	if m.modelManual {
		inputBox := lipgloss.NewStyle().
			Background(st.Theme.Elevated).
			Foreground(st.Theme.TextPrimary).
			Width(innerW).
			Padding(0, 1).
			Render(m.modelManualInput.View())
		lines := []string{
			st.Title.Render("✎ Saisir un Modèle IA manuellement"),
			st.Muted.Render("Serveur : " + ansi.Truncate(m.modelBaseURL, maxInt(16, innerW-10), "…")),
		}
		if m.modelManualHint != "" {
			lines = append(lines, st.Warning.Render(ansi.Truncate(m.modelManualHint, innerW, "…")))
		}
		if !compact {
			lines = append(lines, "")
		}
		lines = append(lines, inputBox)
		if m.modelManualErr != "" {
			lines = append(lines, st.Danger.Render(ansi.Truncate("✗ "+m.modelManualErr, innerW, "…")))
		}
		escLabel := "[Esc] Retour à la liste"
		if len(m.modelsList) == 0 {
			escLabel = "[Esc] Annuler"
		}
		if !compact {
			lines = append(lines, "")
		}
		lines = append(lines, st.ButtonOK.Render("[Entrée] Valider")+"  "+st.Button.Render(escLabel)+"  "+st.Muted.Render("Ctrl+U vider"))
		modalStyle := st.Modal.Width(boxW)
		if compact {
			modalStyle = modalStyle.Padding(0, 2)
		}
		return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	vis := m.filteredModels()
	totalItems := len(vis) + 1 // +1 pour "✎ Saisir manuellement un modèle…"
	counter := st.Muted.Render(fmt.Sprintf("%d/%d", len(vis), len(m.modelsList)))
	titleLeft := st.Title.Render("◆ Choisir le Modèle IA")
	titleGap := maxInt(1, innerW-ansi.StringWidth(titleLeft)-ansi.StringWidth(counter))
	titleRow := titleLeft + strings.Repeat(" ", titleGap) + counter

	searchLine := st.Muted.Render("Appuyez sur [/] pour filtrer les modèles…")
	if m.modelFilter || m.modelSearch.Value() != "" {
		searchLine = lipgloss.NewStyle().Background(st.Theme.Elevated).Width(innerW).Padding(0, 1).Render(m.modelSearch.View())
	}

	chrome := 10
	if compact {
		chrome = 7
	}
	maxRows := minInt(10, maxInt(3, h-chrome))
	start := 0
	if m.modelCursor >= maxRows {
		start = m.modelCursor - maxRows + 1
	}
	end := minInt(totalItems, start+maxRows)

	activeModel := ""
	if m.cfg != nil {
		activeModel = bridge.ActiveModel(m.cfg)
	}
	var rows []string
	for i := start; i < end; i++ {
		cur, style := "  ", st.Secondary
		if i == m.modelCursor {
			cur, style = st.Accent.Render("▎ "), st.Heading
		}
		if i == len(vis) {
			manualStyle := st.Info
			if i == m.modelCursor {
				manualStyle = st.Heading
			}
			rows = append(rows, cur+manualStyle.Render("✎ Saisir manuellement un modèle…"))
			continue
		}
		name := vis[i]
		tag := ""
		if name == activeModel {
			tag = "  " + st.Pill("ACTIF", st.Theme.Success)
		}
		rows = append(rows, cur+style.Render(ansi.Truncate(name, maxInt(16, innerW-4-ansi.StringWidth(tag)), "…"))+tag)
	}

	lines := []string{
		titleRow,
		st.Muted.Render("Serveur : " + ansi.Truncate(m.modelBaseURL, maxInt(16, innerW-10), "…")),
		searchLine,
		strings.Join(rows, "\n"),
		st.Muted.Render(ansi.Truncate("↑/↓ choisir · / filtrer · Entrée valider · Esc annuler", innerW, "…")),
	}
	modalStyle := st.Modal.Width(boxW)
	if compact {
		modalStyle = modalStyle.Padding(0, 2)
	}
	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}
