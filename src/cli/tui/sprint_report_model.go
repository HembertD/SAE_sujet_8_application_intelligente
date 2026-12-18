package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	"gitelligence-cli/ui"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type srSubMode int

const (
	srForm srSubMode = iota
	srGenerating
	srViewer
	srDone
)

// SprintReportsDir est le sous-dossier à la racine du dépôt où sont sauvegardés les comptes-rendus.
const SprintReportsDir = "sprint"

func sprintReportFilePath(num int) string {
	if num <= 0 {
		num = 1
	}
	return filepath.Join(SprintReportsDir, fmt.Sprintf("sprint-%02d.md", num))
}

// SprintReportModel gère le studio [5] Compte-rendu de Sprint en split-pane :
// sélecteurs numériques (numéro de sprint et durée en jours via ←/→) à gauche,
// télémétrie streaming annulable (Esc) et lecteur Markdown typographique à droite.
type SprintReportModel struct {
	client bridge.BackendClient
	styles theme.Styles
	width  int
	height int

	mode         srSubMode
	spin         spinner.Model
	animTick     int
	genStartTime time.Time
	liveProg     models.GenerationProgress
	throughput   *core.RingBuffer[float64]
	streamSeq    uint64
	activeStream *core.StreamSub[models.GenerationProgress]

	sprintNum int       // >= 1
	startDate time.Time // date de début (minuit local)
	endDate   time.Time // date de fin (minuit local)
	focusIdx  int       // 0: sprintNum, 1: startDate, 2: endDate

	report    *models.SprintReportResponse
	vp        viewport.Model
	vpReady   bool
	isError   bool
	errMsg    string
	doneMsg   string
	doneErr   string
	actionIdx int // 0:S, 1:R, 2:N

	// Garde globale empêchant de lancer une génération concurrente
	isGenBusy func() bool
}

func newSprintReportModel(client bridge.BackendClient, st theme.Styles) SprintReportModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.AccentAlt

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	return SprintReportModel{
		client:     client,
		styles:     st,
		mode:       srForm,
		spin:       sp,
		throughput: core.NewRingBuffer[float64](24),
		sprintNum:  1,
		startDate:  today.AddDate(0, 0, -7),
		endDate:    today,
		focusIdx:   0,
	}
}

// SetClient met à jour le client backend utilisé par le studio (ex: changement de dépôt).
func (m *SprintReportModel) SetClient(client bridge.BackendClient) {
	m.cancelActiveStream()
	m.client = client
	m.report = nil
	m.isError = false
	m.errMsg = ""
	m.doneMsg = ""
	m.doneErr = ""
	m.mode = srForm
}

// SetGenerationBusyCheck injecte un prédicat indiquant si une génération IA est déjà active.
func (m *SprintReportModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

// SetStyles met à jour le thème du studio Sprint Report.
func (m *SprintReportModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.AccentAlt
	m.refreshMarkdownViewport()
}

func (m *SprintReportModel) leftPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return minInt(48, maxInt(36, (m.width*38)/100))
}

func (m *SprintReportModel) rightPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return maxInt(44, m.width-m.leftPaneWidth()-5)
}

func (m *SprintReportModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	vpW := maxInt(36, m.rightPaneWidth()-6)
	vpH := maxInt(3, h-10)
	if !m.vpReady {
		m.vp = viewport.New(vpW, vpH)
		m.vpReady = true
	} else {
		m.vp.Width = vpW
		m.vp.Height = vpH
	}
	if m.report != nil && m.report.Markdown != "" {
		m.refreshMarkdownViewport()
	}
}

func (m *SprintReportModel) Start() tea.Cmd {
	m.cancelActiveStream()
	m.mode = srForm
	m.report = nil
	m.isError = false
	m.errMsg = ""
	m.doneMsg = ""
	m.doneErr = ""
	m.actionIdx = 0
	m.focusIdx = 0
	return nil
}

// IsGenerating indique si une génération IA de compte-rendu de sprint est en cours.
func (m *SprintReportModel) IsGenerating() bool {
	return m.mode == srGenerating
}

// HasActiveSession indique si le studio possède une génération en cours ou un résultat prêt.
func (m *SprintReportModel) HasActiveSession() bool {
	return m.mode == srGenerating || (m.mode == srViewer && m.report != nil)
}

// IsBlockingModal indique si un champ texte capture les frappes clavier.
func (m *SprintReportModel) IsBlockingModal() bool {
	return false
}

func (m *SprintReportModel) refreshMarkdownViewport() {
	if !m.vpReady || m.report == nil {
		return
	}
	rendered := components.RenderMarkdown(m.report.Markdown, maxInt(36, m.vp.Width-2), m.styles)
	m.vp.SetContent(rendered)
}

func (m *SprintReportModel) cancelActiveStream() {
	if m.activeStream != nil {
		m.activeStream.Cancel()
		m.activeStream = nil
		cancelBackendGeneration(m.client)
	}
}

func (m *SprintReportModel) parsedParams() (int, string, string) {
	num := m.sprintNum
	if num < 1 {
		num = 1
	}
	since := m.startDate.Format("2006-01-02")
	until := m.endDate.Format("2006-01-02") + " 23:59:59"
	return num, since, until
}

func (m *SprintReportModel) startGenerate() tea.Cmd {
	if m.isGenBusy != nil && m.isGenBusy() {
		return func() tea.Msg {
			return generationBusyPopupMsg{detail: "Impossible de générer un compte-rendu de sprint tant qu'une génération IA est déjà en cours."}
		}
	}
	m.cancelActiveStream()
	m.streamSeq++
	seq := m.streamSeq
	sub := core.NewStreamSub[models.GenerationProgress](context.Background(), seq, 64)
	m.activeStream = sub

	m.mode = srGenerating
	m.isError = false
	m.errMsg = ""
	m.genStartTime = time.Now()
	m.liveProg = models.GenerationProgress{Phase: "context"}
	m.throughput.Clear()

	num, since, until := m.parsedParams()
	streamCmd := sub.Start(func(ctx context.Context, emit func(models.GenerationProgress)) tea.Msg {
		resp, err := m.client.GetSprintReport(num, since, until, func(p models.GenerationProgress) {
			if ctx.Err() == nil {
				emit(p)
			}
		})
		return sprintReportGeneratedMsg{streamID: seq, resp: resp, err: err}
	})

	return tea.Batch(m.spin.Tick, streamCmd, animTickCmd())
}

func (m *SprintReportModel) saveReport() tea.Cmd {
	if m.report == nil || m.report.Markdown == "" {
		return nil
	}
	relPath := sprintReportFilePath(m.report.SprintNumber)
	content := m.report.Markdown
	return func() tea.Msg {
		err := m.client.SaveMarkdownFile(relPath, content)
		return sprintReportSavedMsg{path: relPath, err: err}
	}
}

func (m *SprintReportModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false

	case animTickMsg:
		if m.mode == srGenerating {
			m.animTick++
			return animTickCmd(), false
		}
		return nil, false

	case core.StreamEvent[models.GenerationProgress]:
		if m.activeStream == nil || msg.StreamID != m.activeStream.ID() || m.mode != srGenerating {
			return nil, false
		}
		if msg.Canceled || msg.Closed {
			return nil, false
		}
		m.liveProg = msg.Value
		if msg.Value.TokensPerSecond > 0 {
			m.throughput.Push(msg.Value.TokensPerSecond)
		}
		return m.activeStream.Next(), false

	case sprintReportGeneratedMsg:
		if msg.streamID != m.streamSeq {
			return nil, false
		}
		m.activeStream = nil
		if isGenerationCanceledErr(msg.err) {
			m.errMsg = ""
			m.isError = false
			m.mode = srForm
			return nil, false
		}
		m.report = msg.resp
		m.isError = (msg.err != nil) || (msg.resp == nil) || (!msg.resp.Success || msg.resp.Markdown == "")
		if m.isError {
			m.errMsg = "délai d'attente dépassé (timeout) ou aucune réponse du serveur LLM"
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.resp != nil && msg.resp.Error != "" {
				m.errMsg = msg.resp.Error
			}
			m.actionIdx = 1
			ui.NotifyError("Échec de la génération du compte-rendu de sprint : " + m.errMsg)
		} else {
			m.actionIdx = 0
			m.refreshMarkdownViewport()
			m.vp.GotoTop()
			ui.NotifySuccess("Compte-rendu de sprint généré avec succès !")
		}
		m.mode = srViewer
		return nil, false

	case sprintReportSavedMsg:
		m.mode = srDone
		if msg.err != nil {
			m.doneErr = fmt.Sprintf("Erreur lors de l'enregistrement de %s : %v", msg.path, msg.err)
			m.doneMsg = ""
		} else {
			m.doneErr = ""
			m.doneMsg = fmt.Sprintf("Compte-rendu sauvegardé dans %s !", msg.path)
		}
		return nil, false

	case tea.MouseMsg:
		if m.mode == srViewer && m.vpReady {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return cmd, false
		}

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *SprintReportModel) adjustFocused(delta int) {
	switch m.focusIdx {
	case 0:
		m.sprintNum += delta
		if m.sprintNum < 1 {
			m.sprintNum = 1
		}
		if m.sprintNum > 999 {
			m.sprintNum = 999
		}
	case 1:
		m.startDate = m.startDate.AddDate(0, 0, delta)
		if m.startDate.After(m.endDate) {
			m.endDate = m.startDate
		}
	case 2:
		m.endDate = m.endDate.AddDate(0, 0, delta)
		if m.endDate.Before(m.startDate) {
			m.startDate = m.endDate
		}
	}
}

func (m *SprintReportModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := msg.String()

	switch m.mode {
	case srForm:
		switch k {
		case "esc", "q":
			return nil, true
		case "tab", "down", "j":
			m.focusIdx = (m.focusIdx + 1) % 3
			return nil, false
		case "shift+tab", "up", "k":
			m.focusIdx = (m.focusIdx + 2) % 3
			return nil, false
		case "left", "h", "-":
			m.adjustFocused(-1)
			return nil, false
		case "right", "l", "+", "=":
			m.adjustFocused(1)
			return nil, false
		case "shift+left", "pgdown":
			m.adjustFocused(-7)
			return nil, false
		case "shift+right", "pgup":
			m.adjustFocused(7)
			return nil, false
		case "enter":
			return m.startGenerate(), false
		}
		return nil, false

	case srGenerating:
		if k == "esc" {
			m.cancelActiveStream()
			m.streamSeq++
			m.mode = srForm
			return func() tea.Msg { return toastMsg{text: "Génération annulée", isError: false} }, false
		}
		return nil, false

	case srViewer:
		switch k {
		case "s", "S":
			if !m.isError && m.report != nil {
				return m.saveReport(), false
			}
		case "r", "R":
			return m.startGenerate(), false
		case "n", "N", "esc":
			m.mode = srForm
			return nil, false
		case "left", "h":
			m.actionIdx = (m.actionIdx + 2) % 3
			return nil, false
		case "right", "l", "tab":
			m.actionIdx = (m.actionIdx + 1) % 3
			return nil, false
		case "enter":
			switch m.actionIdx {
			case 0:
				if !m.isError && m.report != nil {
					return m.saveReport(), false
				}
			case 1:
				return m.startGenerate(), false
			case 2:
				m.mode = srForm
				return nil, false
			}
		default:
			if m.vpReady {
				var cmd tea.Cmd
				m.vp, cmd = m.vp.Update(msg)
				return cmd, false
			}
		}

	case srDone:
		if k == "enter" || k == "esc" || k == "n" || k == "N" || k == "q" {
			return nil, true
		}
	}
	return nil, false
}

func (m *SprintReportModel) View() string {
	st := m.styles
	w := maxInt(56, m.width)
	h := maxInt(14, m.height)

	header := st.AccentAlt.Render("📋  Sprint Report Studio") + "   " + st.Muted.Render("Synthèse Scrum & Rendu Markdown")

	if m.mode == srDone {
		box := st.Modal
		var body string
		if m.doneErr != "" {
			box = st.ModalDanger
			body = lipgloss.JoinVertical(lipgloss.Left,
				st.Danger.Render("✗ Échec de la sauvegarde"),
				"",
				st.Primary.Width(minInt(w-10, 68)).Render(m.doneErr),
				"",
				st.ButtonActive.Render("[Entrée] Retour"),
			)
		} else {
			body = lipgloss.JoinVertical(lipgloss.Left,
				st.Success.Render("✓ "+m.doneMsg),
				"",
				st.ButtonOK.Render("[Entrée] Retour à l'accueil"),
			)
		}
		return lipgloss.JoinVertical(lipgloss.Left, header, "", box.Width(minInt(w-4, 74)).Render(body))
	}

	leftFocused := m.mode == srForm
	if w < 100 {
		paneW := maxInt(44, w-2)
		paneH := maxInt(8, h-5)
		if leftFocused {
			pane := st.PaneFocused.Width(paneW).Height(paneH).Render(m.renderFormPane(paneW - 4))
			return lipgloss.JoinVertical(lipgloss.Left, header, "", pane)
		}
		pane := st.PaneFocused.Width(paneW).Height(paneH).Render(m.renderPreviewPane(paneW - 4))
		return lipgloss.JoinVertical(lipgloss.Left, header, "", pane)
	}

	leftW := m.leftPaneWidth()
	rightW := m.rightPaneWidth()
	paneH := maxInt(10, h-5)

	leftStyle, rightStyle := st.Pane, st.PaneFocused
	if leftFocused {
		leftStyle, rightStyle = st.PaneFocused, st.Pane
	}

	leftPane := leftStyle.Width(leftW).Height(paneH).Render(m.renderFormPane(leftW - 4))
	rightPane := rightStyle.Width(rightW).Height(paneH).Render(m.renderPreviewPane(rightW - 4))

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane),
	)
}

func (m *SprintReportModel) renderStepper(val string, focused bool) string {
	st := m.styles
	if focused {
		return st.ButtonActive.Render("◂  " + val + "  ▸")
	}
	return st.Button.Render("◂  " + val + "  ▸")
}

func (m *SprintReportModel) renderFormPane(innerW int) string {
	st := m.styles

	fields := []struct {
		label string
		val   string
		idx   int
	}{
		{"Numéro du sprint", fmt.Sprintf("Sprint #%d", m.sprintNum), 0},
		{"Date début", m.startDate.Format("02/01/2006"), 1},
		{"Date fin", m.endDate.Format("02/01/2006"), 2},
	}

	var rows []string
	for _, f := range fields {
		focused := m.mode == srForm && m.focusIdx == f.idx
		lbl := st.Muted.Render(f.label)
		if focused {
			lbl = st.AccentAlt.Render("▸ " + f.label)
		}
		rows = append(rows, lbl, "  "+m.renderStepper(f.val, focused), "")
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		st.Title.Render("Paramètres du Sprint"),
		st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
		"",
		strings.Join(rows, "\n"),
		st.Muted.Render("←/→ ajuster (±1 j)  ·  Shift+←/→ (±7 j)"),
		st.Muted.Render("↑/↓ champ  ·  Entrée générer  ·  Esc accueil"),
	)
}

func (m *SprintReportModel) renderPreviewPane(innerW int) string {
	st := m.styles
	num, _, _ := m.parsedParams()

	switch m.mode {
	case srForm:
		nbDays := int(m.endDate.Sub(m.startDate).Hours()/24) + 1
		periodStr := fmt.Sprintf("%s → %s (%d j)", m.startDate.Format("02/01/2006"), m.endDate.Format("02/01/2006"), nbDays)
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Heading.Render("Aperçu de la Synthèse"),
			st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
			"",
			st.Secondary.Width(innerW).Render("Ajustez le numéro de sprint et les dates à gauche avec ←/→, puis appuyez sur Entrée pour générer le compte-rendu."),
			"",
			st.KVRow("Sprint", fmt.Sprintf("#%d", num), 10),
			st.KVRow("Période", periodStr, 10),
			st.KVRow("Fichier", sprintReportFilePath(num), 10),
		)

	case srGenerating:
		return components.RenderTelemetryPanel(
			fmt.Sprintf("Compte-rendu du Sprint #%d", num),
			m.liveProg,
			time.Since(m.genStartTime),
			m.throughput,
			m.animTick,
			innerW,
			st,
		)

	case srViewer:
		if m.isError {
			return lipgloss.JoinVertical(lipgloss.Left,
				st.Danger.Render("✗ Échec de génération"),
				"",
				st.Primary.Width(innerW).Render(m.errMsg),
				"",
				lipgloss.JoinHorizontal(lipgloss.Center,
					st.ButtonActive.Render("[R] Réessayer"),
					"  ",
					st.Button.Render("[N / Esc] Paramètres"),
				),
			)
		}
		saveBtn := st.Button.Render("[S] Enregistrer .md")
		regenBtn := st.Button.Render("[R] Régénérer")
		newBtn := st.Button.Render("[N] Nouveau")
		switch m.actionIdx {
		case 0:
			saveBtn = st.ButtonOK.Render("[S] Enregistrer .md")
		case 1:
			regenBtn = st.ButtonActive.Render("[R] Régénérer")
		case 2:
			newBtn = st.ButtonActive.Render("[N] Nouveau")
		}
		info := st.Muted.Render(fmt.Sprintf("%d commit(s) analysé(s)  ·  Défilement %3.f%%", m.report.CommitCount, m.vp.ScrollPercent()*100))
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render(fmt.Sprintf("📋 Sprint #%d (%s → %s)", m.report.SprintNumber, m.report.Since, m.report.Until))+"   "+info,
			st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
			m.vp.View(),
			"",
			lipgloss.JoinHorizontal(lipgloss.Center, saveBtn, "  ", regenBtn, "  ", newBtn),
		)
	}
	return ""
}
