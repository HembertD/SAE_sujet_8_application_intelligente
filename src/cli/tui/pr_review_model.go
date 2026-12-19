package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type prReviewMode int

const (
	prReviewLoading prReviewMode = iota
	prReviewTargets
	prReviewBaseInput
	prReviewHeadInput
	prReviewCheckCommand
	prReviewGenerating
	prReviewViewer
	prReviewConfirmPublish
	prReviewPublishing
	prReviewDone
)

// PRReviewModel orchestre la sélection de cible, la génération et les actions post-review.
type PRReviewModel struct {
	client bridge.BackendClient
	styles theme.Styles
	width  int
	height int

	mode      prReviewMode
	spin      spinner.Model
	cursor    int
	targets   *models.ReviewTargetsResponse
	options   models.PRReviewOptions
	review    *models.PRReviewResult
	errMsg    string
	doneMsg   string
	actionMsg string
	actionErr bool

	baseInput  textinput.Model
	headInput  textinput.Model
	checkInput textinput.Model
	vp         viewport.Model
	vpReady    bool

	animTick     int
	genStartTime time.Time
	liveProgress models.GenerationProgress
	throughput   *core.RingBuffer[float64]
	streamSeq    uint64
	activeStream *core.StreamSub[models.GenerationProgress]
	isGenBusy    func() bool
}

func newPRReviewModel(client bridge.BackendClient, st theme.Styles) PRReviewModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.AccentAlt

	base := textinput.New()
	base.Placeholder = "dev"
	base.Prompt = "Base › "
	base.CharLimit = 160
	base.Width = 64

	head := textinput.New()
	head.Placeholder = "branche cible ou HEAD"
	head.Prompt = "Head › "
	head.CharLimit = 160
	head.Width = 64

	check := textinput.New()
	check.Placeholder = "Ex. make test-unit (vide = aucune vérification)"
	check.Prompt = "Commande › "
	check.CharLimit = 160
	check.Width = 64

	return PRReviewModel{
		client:     client,
		styles:     st,
		spin:       sp,
		baseInput:  base,
		headInput:  head,
		checkInput: check,
		throughput: core.NewRingBuffer[float64](24),
	}
}

func (m *PRReviewModel) SetClient(client bridge.BackendClient) {
	m.cancelActiveStream()
	m.client = client
	m.targets = nil
	m.review = nil
	m.mode = prReviewTargets
}

func (m *PRReviewModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.AccentAlt
	m.refreshMarkdown()
}

func (m *PRReviewModel) SetSize(width, height int) {
	m.width, m.height = width, height
	vpWidth := maxInt(36, width-8)
	// Réserve les 6 lignes autour du viewport (en-tête, espace, titre, vérifications, message, actions).
	vpHeight := maxInt(3, height-6)
	if !m.vpReady {
		m.vp = viewport.New(vpWidth, vpHeight)
		m.vpReady = true
	} else {
		m.vp.Width = vpWidth
		m.vp.Height = vpHeight
	}
	m.refreshMarkdown()
}

func (m *PRReviewModel) Start() tea.Cmd {
	m.cancelActiveStream()
	m.mode = prReviewLoading
	m.cursor = 0
	m.targets = nil
	m.review = nil
	m.errMsg = ""
	m.doneMsg = ""
	m.actionMsg = ""
	m.actionErr = false
	return tea.Batch(m.spin.Tick, func() tea.Msg {
		targets, err := m.client.ListReviewTargets()
		return reviewTargetsLoadedMsg{targets: targets, err: err}
	})
}

func (m *PRReviewModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

func (m *PRReviewModel) IsGenerating() bool {
	return m.mode == prReviewGenerating
}

func (m *PRReviewModel) HasActiveSession() bool {
	return m.mode == prReviewGenerating || m.mode == prReviewViewer ||
		m.mode == prReviewConfirmPublish || m.mode == prReviewPublishing
}

func (m *PRReviewModel) IsBlockingModal() bool {
	return m.mode == prReviewLoading || m.mode == prReviewBaseInput ||
		m.mode == prReviewHeadInput || m.mode == prReviewCheckCommand ||
		m.mode == prReviewConfirmPublish || m.mode == prReviewPublishing
}

func (m *PRReviewModel) cancelActiveStream() {
	if m.activeStream != nil {
		m.activeStream.Cancel()
		m.activeStream = nil
		m.client.CancelGeneration()
	}
}

func (m *PRReviewModel) refreshMarkdown() {
	if !m.vpReady || m.review == nil {
		return
	}
	m.vp.SetContent(components.RenderMarkdown(m.review.Markdown, maxInt(36, m.vp.Width-2), m.styles))
}

func (m *PRReviewModel) chooseTarget(index int) tea.Cmd {
	prCount := len(m.targets.PRs)
	switch {
	case index < prCount:
		pr := m.targets.PRs[index]
		m.options = models.PRReviewOptions{
			BaseRef: pr.BaseRef, HeadRef: pr.HeadRef, PRNumber: pr.Number, UseWorktree: true,
		}
		m.promptForChecks()
	case index == prCount:
		m.options = models.PRReviewOptions{UseWorktree: true}
		base := m.targets.RecommendedBase
		if base == "" {
			base = "dev"
		}
		m.baseInput.SetValue(base)
		m.baseInput.Focus()
		m.mode = prReviewBaseInput
	default:
		return nil
	}
	m.cursor = 0
	return nil
}

func (m *PRReviewModel) promptForChecks() {
	m.checkInput.SetValue("")
	m.checkInput.Focus()
	m.mode = prReviewCheckCommand
}

func (m *PRReviewModel) startGeneration() tea.Cmd {
	if m.isGenBusy != nil && m.isGenBusy() {
		return func() tea.Msg {
			return generationBusyPopupMsg{detail: "Une autre génération IA est déjà en cours."}
		}
	}
	m.cancelActiveStream()
	m.streamSeq++
	streamID := m.streamSeq
	sub := core.NewStreamSub[models.GenerationProgress](context.Background(), streamID, 64)
	m.activeStream = sub
	m.mode = prReviewGenerating
	m.errMsg = ""
	m.actionMsg = ""
	m.genStartTime = time.Now()
	m.liveProgress = models.GenerationProgress{Phase: "context"}
	m.throughput.Clear()

	streamCmd := sub.Start(func(ctx context.Context, emit func(models.GenerationProgress)) tea.Msg {
		result, err := m.client.GeneratePRReviewWithProgress(m.options, func(progress models.GenerationProgress) {
			if ctx.Err() == nil {
				emit(progress)
			}
		})
		return prReviewGeneratedMsg{streamID: streamID, review: result, err: err}
	})
	return tea.Batch(streamCmd, animTickCmd())
}

func (m *PRReviewModel) publish() tea.Cmd {
	if m.review == nil || m.review.PRNumber <= 0 {
		return nil
	}
	number, verdict, body := m.review.PRNumber, m.review.Verdict, m.review.Markdown
	m.mode = prReviewPublishing
	return func() tea.Msg {
		result, err := m.client.PublishPRReview(number, verdict, body)
		return prReviewPublishedMsg{result: result, err: err}
	}
}

func (m *PRReviewModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false
	case animTickMsg:
		if m.mode == prReviewGenerating {
			m.animTick++
			return animTickCmd(), false
		}
	case reviewTargetsLoadedMsg:
		if msg.err != nil || msg.targets == nil || !msg.targets.Success {
			m.mode = prReviewDone
			m.errMsg = "Impossible de charger les PR et branches disponibles."
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.targets != nil && msg.targets.Error != "" {
				m.errMsg = msg.targets.Error
			}
			return nil, false
		}
		m.targets = msg.targets
		m.mode = prReviewTargets
		m.cursor = 0
		return nil, false
	case core.StreamEvent[models.GenerationProgress]:
		if m.activeStream == nil || msg.StreamID != m.activeStream.ID() ||
			m.mode != prReviewGenerating || msg.Canceled || msg.Closed {
			return nil, false
		}
		m.liveProgress = msg.Value
		if msg.Value.TokensPerSecond > 0 {
			m.throughput.Push(msg.Value.TokensPerSecond)
		}
		return m.activeStream.Next(), false
	case prReviewGeneratedMsg:
		if msg.streamID != m.streamSeq {
			return nil, false
		}
		m.activeStream = nil
		if isGenerationCanceledErr(msg.err) {
			m.promptForChecks()
			return nil, false
		}
		m.review = msg.review
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else if msg.review == nil || !msg.review.Success || msg.review.Markdown == "" {
			m.errMsg = "Le backend n'a pas renvoyé de rapport de review exploitable."
			if msg.review != nil && msg.review.Error != "" {
				m.errMsg = msg.review.Error
			}
		}
		if m.errMsg == "" {
			m.refreshMarkdown()
			m.vp.GotoTop()
			ui.NotifySuccess("Review générée avec succès !")
		} else {
			ui.NotifyError("Échec de la review : " + m.errMsg)
		}
		m.mode = prReviewViewer
		return nil, false
	case prReviewSavedMsg:
		m.actionMsg = msg.path
		m.actionErr = msg.err != nil
		if msg.err != nil {
			m.actionMsg = fmt.Sprintf("Impossible d'enregistrer %s : %v", msg.path, msg.err)
		} else {
			m.actionMsg = "Review exportée dans " + msg.path
		}
		return nil, false
	case prReviewPublishedMsg:
		m.mode = prReviewDone
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else if msg.result == nil || !msg.result.Success {
			m.errMsg = "Le backend n'a pas confirmé la publication."
			if msg.result != nil && msg.result.Error != "" {
				m.errMsg = msg.result.Error
			}
		} else {
			m.doneMsg = msg.result.Message
		}
		return nil, false
	case tea.MouseMsg:
		if m.mode == prReviewViewer && m.review != nil && m.errMsg == "" && m.vpReady {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return cmd, false
		}
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *PRReviewModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	key := msg.String()
	switch m.mode {
	case prReviewLoading:
		if key == "esc" || key == "q" {
			return nil, true
		}
	case prReviewPublishing:
		return nil, false
	case prReviewDone:
		if key == "enter" || key == "esc" || key == "r" || key == "q" {
			return nil, true
		}
	case prReviewTargets:
		if m.targets == nil {
			return nil, false
		}
		maxCursor := len(m.targets.PRs) + 1
		switch key {
		case "esc", "q":
			return nil, true
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < maxCursor {
				m.cursor++
			}
		case "enter":
			if m.cursor == maxCursor {
				return nil, true
			}
			return m.chooseTarget(m.cursor), false
		}
	case prReviewBaseInput:
		if key == "esc" {
			m.baseInput.Blur()
			m.mode = prReviewTargets
			return nil, false
		}
		if key == "enter" {
			m.options.BaseRef = strings.TrimSpace(m.baseInput.Value())
			if m.options.BaseRef == "" {
				m.errMsg = "La branche de base ne peut pas être vide."
				return nil, false
			}
			m.baseInput.Blur()
			headDefault := m.targets.CurrentBranch
			if headDefault == "" {
				headDefault = "HEAD"
			}
			m.headInput.SetValue(headDefault)
			m.headInput.Focus()
			m.mode = prReviewHeadInput
			m.errMsg = ""
			return nil, false
		}
		var cmd tea.Cmd
		m.baseInput, cmd = m.baseInput.Update(msg)
		return cmd, false
	case prReviewHeadInput:
		if key == "esc" {
			m.headInput.Blur()
			m.baseInput.Focus()
			m.mode = prReviewBaseInput
			return nil, false
		}
		if key == "enter" {
			m.options.HeadRef = strings.TrimSpace(m.headInput.Value())
			if m.options.HeadRef == "" {
				m.errMsg = "La branche cible ne peut pas être vide."
				return nil, false
			}
			m.headInput.Blur()
			m.promptForChecks()
			m.errMsg = ""
			return nil, false
		}
		var cmd tea.Cmd
		m.headInput, cmd = m.headInput.Update(msg)
		return cmd, false
	case prReviewCheckCommand:
		if key == "esc" {
			m.checkInput.Blur()
			m.mode = prReviewTargets
			m.cursor = 0
			return nil, false
		}
		if key == "enter" {
			m.options.CheckCmd = strings.TrimSpace(m.checkInput.Value())
			m.options.RunChecks = m.options.CheckCmd != ""
			m.options.UseWorktree = true
			m.checkInput.Blur()
			return m.startGeneration(), false
		}
		var cmd tea.Cmd
		m.checkInput, cmd = m.checkInput.Update(msg)
		return cmd, false
	case prReviewGenerating:
		if key == "esc" {
			m.cancelActiveStream()
			m.streamSeq++
			m.promptForChecks()
			return func() tea.Msg { return toastMsg{text: "Review annulée", isError: false} }, false
		}
	case prReviewViewer:
		if m.errMsg == "" && m.review != nil {
			switch key {
			case "s", "S":
				path, content := views.PRReviewExportFilePath(m.review), m.review.Markdown
				return func() tea.Msg {
					return prReviewSavedMsg{path: path, err: m.client.SaveMarkdownFile(path, content)}
				}, false
			case "p", "P":
				if m.review.PRNumber > 0 {
					m.mode = prReviewConfirmPublish
				}
				return nil, false
			case "up", "k", "down", "j", "pgup", "pgdown", "home", "end":
				var cmd tea.Cmd
				m.vp, cmd = m.vp.Update(msg)
				return cmd, false
			}
		}
		if key == "r" || key == "R" || key == "esc" || key == "enter" {
			m.mode = prReviewTargets
			m.cursor = 0
			m.review = nil
			m.errMsg = ""
			m.actionMsg = ""
			m.actionErr = false
			return nil, false
		}
	case prReviewConfirmPublish:
		switch key {
		case "y", "Y", "enter":
			return m.publish(), false
		case "n", "N", "esc", "q":
			m.mode = prReviewViewer
		}
	}
	return nil, false
}

func (m *PRReviewModel) View() string {
	st := m.styles
	header := st.AccentAlt.Render("◇  Review de Pull Request") + "   " +
		st.Muted.Render("Analyse IA, export Markdown et publication explicite")

	switch m.mode {
	case prReviewLoading:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Chargement des PR ouvertes et branches..."))
	case prReviewDone:
		if m.errMsg != "" {
			return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Danger.Render("✗ "+m.errMsg), "", st.ButtonActive.Render("[Entrée] Retour"))
		}
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Success.Render("✓ "+m.doneMsg), "", st.ButtonOK.Render("[Entrée] Retour à l'accueil"))
	case prReviewBaseInput:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Title.Render("Branche de base"), m.baseInput.View(), st.Muted.Render("Entrée pour continuer · Échap pour revenir"))
	case prReviewHeadInput:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Title.Render("Branche cible"), m.headInput.View(), st.Muted.Render("Entrée pour continuer · Échap pour revenir"))
	case prReviewCheckCommand:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Title.Render("Vérification isolée (facultative)"), m.checkInput.View(), st.Muted.Render("Entrée pour lancer la review · laisser vide pour ne pas exécuter de vérification · Échap pour revenir"))
	case prReviewTargets:
		if m.targets == nil {
			return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Danger.Render("Aucune cible de review disponible."))
		}
		rows := make([]string, 0, len(m.targets.PRs)+3)
		for i, pr := range m.targets.PRs {
			prefix := "  "
			if m.cursor == i {
				prefix = st.Accent.Render("› ")
			}
			rows = append(rows, prefix+fmt.Sprintf("PR #%d — %s", pr.Number, pr.Title)+st.Muted.Render(fmt.Sprintf("  %s → %s", pr.HeadRef, pr.BaseRef)))
		}
		manualIdx := len(m.targets.PRs)
		prefix := "  "
		if m.cursor == manualIdx {
			prefix = st.Accent.Render("› ")
		}
		rows = append(rows, prefix+st.Success.Render("Choisir une branche manuellement"))
		cancelPrefix := "  "
		if m.cursor == manualIdx+1 {
			cancelPrefix = st.Accent.Render("› ")
		}
		rows = append(rows, cancelPrefix+st.Muted.Render("Annuler"))
		warning := ""
		if m.targets.GHWarning != "" {
			warning = st.Warning.Render(m.targets.GHWarning)
		}
		return lipgloss.JoinVertical(lipgloss.Left,
			header, "", st.Title.Render("Choisir une PR ou une comparaison de branches"),
			strings.Join(rows, "\n"), "", warning,
			st.Muted.Render("↑/↓ naviguer · Entrée choisir · Échap annuler"),
		)
	case prReviewGenerating:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", components.RenderTelemetryPanel(
			"Génération de la review", m.liveProgress, time.Since(m.genStartTime), m.throughput, m.animTick,
			maxInt(48, m.width-8), st,
		), "", st.Muted.Render("Échap pour annuler"))
	case prReviewConfirmPublish:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Warning.Render(fmt.Sprintf("Publier le verdict « %s » sur la PR #%d ?", m.review.Verdict, m.review.PRNumber)),
			"", st.ButtonOK.Render("[Entrée / Y] Confirmer"), "  "+st.Button.Render("[N / Échap] Annuler"))
	case prReviewPublishing:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Publication de la review sur GitHub..."))
	case prReviewViewer:
		if m.errMsg != "" {
			return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Danger.Render("✗ Échec de génération"), st.Primary.Render(m.errMsg), "", st.ButtonActive.Render("[R / Entrée] Retour"))
		}
		if m.review == nil {
			return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Danger.Render("Le rapport de review est indisponible."))
		}
		title := fmt.Sprintf("%s...%s · verdict : %s", m.review.BaseRef, m.review.HeadRef, m.review.Verdict)
		if m.review.PRNumber > 0 {
			title = fmt.Sprintf("PR #%d · %s", m.review.PRNumber, title)
		}
		checkLine := ""
		if m.review.CheckSummary != nil {
			checkStyle := st.Success
			checkStatus := "réussies"
			if !m.review.CheckSummary.Passed {
				checkStyle = st.Danger
				checkStatus = fmt.Sprintf("échec (code %d)", m.review.CheckSummary.ExitCode)
			}
			checkLine = checkStyle.Render(fmt.Sprintf("Vérifications — %s : %s", m.review.CheckSummary.Command, checkStatus))
		}
		actions := "[S] Exporter en Markdown   [R] Retour"
		if m.review.PRNumber > 0 {
			actions = "[S] Exporter en Markdown   [P] Publier sur GitHub   [R] Retour"
		}
		message := ""
		if m.actionMsg != "" {
			style := st.Success
			if m.actionErr {
				style = st.Danger
			}
			message = style.Render(m.actionMsg)
		}
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Title.Render(title), checkLine, m.vp.View(), message, st.Muted.Render(actions))
	}
	return header
}
