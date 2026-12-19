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
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type prMode int

const (
	prLoading prMode = iota
	prSelectBase
	prPushPrompt
	prPushing
	prGenerating
	prPreview
	prFeedbackModal
	prTitleModal
	prConfirmCreate
	prCreating
	prDone
)

// PRModel orchestre le studio Bubble Tea de génération et création de Pull Request (#136).
type PRModel struct {
	client bridge.BackendClient
	styles theme.Styles
	width  int
	height int

	mode         prMode
	spin         spinner.Model
	branchCursor int
	info         *models.PRBranchesResponse
	baseBranch   string
	isPushed     bool
	proposal     *models.PRProposal
	draft        bool
	confirmYes   bool
	pushYes      bool

	errMsg    string
	doneMsg   string
	doneURL   string
	actionMsg string
	actionErr bool

	feedbackInput textinput.Model
	titleInput    textinput.Model
	vp            viewport.Model
	vpReady       bool

	animTick     int
	genStartTime time.Time
	liveProgress models.GenerationProgress
	throughput   *core.RingBuffer[float64]
	streamSeq    uint64
	activeStream *core.StreamSub[models.GenerationProgress]
	isGenBusy    func() bool
}

func newPRModel(client bridge.BackendClient, st theme.Styles) PRModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.AccentAlt

	fb := textinput.New()
	fb.Placeholder = "Ex. Insiste sur la couverture de tests et le refactoring..."
	fb.Prompt = "Consigne › "
	fb.CharLimit = 300
	fb.Width = 64

	ti := textinput.New()
	ti.Placeholder = "feat(scope): titre de la Pull Request"
	ti.Prompt = "Titre › "
	ti.CharLimit = 180
	ti.Width = 64

	return PRModel{
		client:        client,
		styles:        st,
		spin:          sp,
		feedbackInput: fb,
		titleInput:    ti,
		throughput:    core.NewRingBuffer[float64](24),
	}
}

func (m *PRModel) SetClient(client bridge.BackendClient) {
	m.cancelActiveStream()
	m.client = client
	m.info = nil
	m.proposal = nil
	m.mode = prSelectBase
}

func (m *PRModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.AccentAlt
	m.refreshMarkdown()
}

func (m *PRModel) SetSize(width, height int) {
	m.width, m.height = width, height
	vpWidth := maxInt(36, width-8)
	vpHeight := maxInt(4, height-8)
	if !m.vpReady {
		m.vp = viewport.New(vpWidth, vpHeight)
		m.vpReady = true
	} else {
		m.vp.Width = vpWidth
		m.vp.Height = vpHeight
	}
	m.refreshMarkdown()
}

func (m *PRModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

func (m *PRModel) IsGenerating() bool {
	return m.mode == prGenerating
}

func (m *PRModel) HasActiveSession() bool {
	return m.mode == prGenerating || m.mode == prPreview ||
		m.mode == prFeedbackModal || m.mode == prTitleModal ||
		m.mode == prConfirmCreate || m.mode == prCreating ||
		m.mode == prPushing
}

func (m *PRModel) IsBlockingModal() bool {
	return m.mode == prLoading || m.mode == prPushPrompt ||
		m.mode == prPushing || m.mode == prFeedbackModal ||
		m.mode == prTitleModal || m.mode == prConfirmCreate ||
		m.mode == prCreating
}

func (m *PRModel) cancelActiveStream() {
	if m.activeStream != nil {
		m.activeStream.Cancel()
		m.activeStream = nil
		m.client.CancelGeneration()
	}
}

func (m *PRModel) refreshMarkdown() {
	if !m.vpReady || m.proposal == nil {
		return
	}
	m.vp.SetContent(components.RenderMarkdown(m.proposal.Body, maxInt(36, m.vp.Width-2), m.styles))
}

func (m *PRModel) Start() tea.Cmd {
	m.cancelActiveStream()
	m.mode = prLoading
	m.branchCursor = 0
	m.info = nil
	m.baseBranch = ""
	m.isPushed = false
	m.proposal = nil
	m.draft = false
	m.confirmYes = false
	m.pushYes = true
	m.errMsg = ""
	m.doneMsg = ""
	m.doneURL = ""
	m.actionMsg = ""
	m.actionErr = false
	return tea.Batch(m.spin.Tick, func() tea.Msg {
		info, err := m.client.ListPRBranches()
		return prBranchesLoadedMsg{info: info, err: err}
	})
}

func (m *PRModel) startGeneration(feedback string) tea.Cmd {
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
	m.mode = prGenerating
	m.errMsg = ""
	m.actionMsg = ""
	m.actionErr = false
	m.genStartTime = time.Now()
	m.liveProgress = models.GenerationProgress{Phase: "prompt", Detail: "Préparation de la Pull Request"}
	m.throughput.Clear()

	base := m.baseBranch
	streamCmd := sub.Start(func(ctx context.Context, emit func(models.GenerationProgress)) tea.Msg {
		proposal, err := m.client.GeneratePRWithProgress(base, feedback, func(progress models.GenerationProgress) {
			if ctx.Err() == nil {
				emit(progress)
			}
		})
		return prGeneratedMsg{streamID: streamID, proposal: proposal, err: err}
	})
	return tea.Batch(streamCmd, animTickCmd())
}

func (m *PRModel) startPush() tea.Cmd {
	m.mode = prPushing
	m.actionMsg = ""
	m.actionErr = false
	return tea.Batch(m.spin.Tick, func() tea.Msg {
		res, err := m.client.Push()
		return prPushDoneMsg{res: res, err: err}
	})
}

func (m *PRModel) startCreatePR() tea.Cmd {
	if m.proposal == nil {
		return nil
	}
	req := models.CreatePRRequest{
		BaseBranch: m.baseBranch,
		Title:      strings.TrimSpace(m.proposal.Title),
		Body:       m.proposal.Body,
		Draft:      m.draft,
	}
	m.mode = prCreating
	return tea.Batch(m.spin.Tick, func() tea.Msg {
		res, err := m.client.CreatePR(req)
		return prCreatedMsg{res: res, err: err}
	})
}

func (m *PRModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false

	case animTickMsg:
		if m.mode == prGenerating {
			m.animTick++
			return animTickCmd(), false
		}

	case prBranchesLoadedMsg:
		if msg.err != nil || msg.info == nil || !msg.info.Success {
			m.mode = prDone
			m.errMsg = "Impossible de récupérer les branches pour la Pull Request."
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.info != nil && msg.info.Error != "" {
				m.errMsg = msg.info.Error
			}
			return nil, false
		}
		if len(msg.info.BaseBranches) == 0 {
			m.mode = prDone
			m.errMsg = "Aucune branche cible disponible pour créer une Pull Request."
			return nil, false
		}
		m.info = msg.info
		m.isPushed = msg.info.IsPushed
		m.branchCursor = 0
		for i, b := range msg.info.BaseBranches {
			if b == msg.info.DefaultBase {
				m.branchCursor = i
				break
			}
		}
		m.mode = prSelectBase
		return nil, false

	case prPushDoneMsg:
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			m.actionErr = true
			if msg.err != nil {
				m.actionMsg = "Échec du push : " + msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				m.actionMsg = "Échec du push : " + msg.res.Error
			} else {
				m.actionMsg = "Échec du push vers origin."
			}
			m.mode = prSelectBase
			return nil, false
		}
		m.isPushed = true
		m.actionErr = false
		m.actionMsg = "Branche poussée sur origin."
		return m.startGeneration(""), false

	case core.StreamEvent[models.GenerationProgress]:
		if m.activeStream == nil || msg.StreamID != m.activeStream.ID() ||
			m.mode != prGenerating || msg.Canceled || msg.Closed {
			return nil, false
		}
		m.liveProgress = msg.Value
		if msg.Value.TokensPerSecond > 0 {
			m.throughput.Push(msg.Value.TokensPerSecond)
		}
		return m.activeStream.Next(), false

	case prGeneratedMsg:
		if msg.streamID != m.streamSeq {
			return nil, false
		}
		m.activeStream = nil
		if isGenerationCanceledErr(msg.err) {
			if m.proposal != nil && m.proposal.Success {
				m.mode = prPreview
			} else {
				m.mode = prSelectBase
			}
			return nil, false
		}
		if msg.err != nil || msg.proposal == nil || !msg.proposal.Success || strings.TrimSpace(msg.proposal.Title) == "" {
			m.errMsg = "Le backend n'a pas renvoyé de proposition de Pull Request exploitable."
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.proposal != nil && msg.proposal.Error != "" {
				m.errMsg = msg.proposal.Error
			}
			ui.NotifyError("Échec de la génération PR : " + m.errMsg)
			m.mode = prPreview
			return nil, false
		}
		m.errMsg = ""
		m.proposal = msg.proposal
		m.refreshMarkdown()
		m.vp.GotoTop()
		ui.NotifySuccess("Description de Pull Request générée avec succès !")
		m.mode = prPreview
		return nil, false

	case prCreatedMsg:
		m.mode = prDone
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			m.errMsg = "Échec de la création de la Pull Request sur GitHub."
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				m.errMsg = msg.res.Error
			}
			ui.NotifyError(m.errMsg)
			return nil, false
		}
		m.errMsg = ""
		m.doneURL = msg.res.URL
		m.doneMsg = msg.res.Message
		if m.doneMsg == "" {
			if msg.res.URL != "" {
				m.doneMsg = "Pull Request créée avec succès : " + msg.res.URL
			} else {
				m.doneMsg = "Pull Request créée avec succès."
			}
		}
		ui.NotifySuccess("Pull Request créée sur GitHub !")
		return nil, false

	case tea.MouseMsg:
		if m.mode == prPreview && m.proposal != nil && m.errMsg == "" && m.vpReady {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return cmd, false
		}

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *PRModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	key := msg.String()
	switch m.mode {
	case prLoading:
		if key == "esc" || key == "q" {
			return nil, true
		}

	case prPushing, prCreating:
		return nil, false

	case prDone:
		if key == "enter" || key == "esc" || key == "r" || key == "q" {
			return nil, true
		}

	case prSelectBase:
		if m.info == nil {
			return nil, false
		}
		maxCursor := len(m.info.BaseBranches) // +1 pour "Annuler"
		switch key {
		case "esc", "q":
			return nil, true
		case "up", "k":
			if m.branchCursor > 0 {
				m.branchCursor--
			}
		case "down", "j":
			if m.branchCursor < maxCursor {
				m.branchCursor++
			}
		case "enter":
			if m.branchCursor == maxCursor {
				return nil, true
			}
			m.baseBranch = m.info.BaseBranches[m.branchCursor]
			if !m.isPushed {
				m.pushYes = true
				m.mode = prPushPrompt
				return nil, false
			}
			return m.startGeneration(""), false
		}

	case prPushPrompt:
		switch key {
		case "left", "right", "tab", "h", "l":
			m.pushYes = !m.pushYes
		case "o", "O", "y", "Y":
			return m.startPush(), false
		case "n", "N":
			return m.startGeneration(""), false
		case "esc":
			m.mode = prSelectBase
		case "enter":
			if m.pushYes {
				return m.startPush(), false
			}
			return m.startGeneration(""), false
		}

	case prGenerating:
		if key == "esc" {
			m.cancelActiveStream()
			m.streamSeq++
			if m.proposal != nil && m.proposal.Success {
				m.mode = prPreview
			} else {
				m.mode = prSelectBase
			}
			return func() tea.Msg { return toastMsg{text: "Génération PR annulée", isError: false} }, false
		}

	case prPreview:
		switch key {
		case "v", "V", "c", "C":
			if m.errMsg == "" && m.proposal != nil {
				m.draft = false
				m.confirmYes = false
				m.mode = prConfirmCreate
			}
		case "d", "D":
			if m.errMsg == "" && m.proposal != nil {
				m.draft = true
				m.confirmYes = false
				m.mode = prConfirmCreate
			}
		case "r", "R":
			m.feedbackInput.SetValue("")
			m.feedbackInput.Focus()
			m.mode = prFeedbackModal
		case "t", "T", "m", "M":
			if m.proposal == nil {
				m.proposal = &models.PRProposal{Success: true, BaseBranch: m.baseBranch}
			}
			m.titleInput.SetValue(m.proposal.Title)
			m.titleInput.CursorEnd()
			m.titleInput.Focus()
			m.mode = prTitleModal
		case "a", "A", "esc":
			return nil, true
		case "up", "k", "down", "j", "pgup", "pgdown", "home", "end":
			if m.vpReady && m.proposal != nil && m.errMsg == "" {
				var cmd tea.Cmd
				m.vp, cmd = m.vp.Update(msg)
				return cmd, false
			}
		}

	case prFeedbackModal:
		switch key {
		case "esc":
			m.feedbackInput.Blur()
			m.mode = prPreview
			return nil, false
		case "enter":
			fb := strings.TrimSpace(m.feedbackInput.Value())
			m.feedbackInput.Blur()
			if fb == "" {
				fb = "Améliore la clarté et la précision du titre et de la description."
			}
			return m.startGeneration(fb), false
		}
		var cmd tea.Cmd
		m.feedbackInput, cmd = m.feedbackInput.Update(msg)
		return cmd, false

	case prTitleModal:
		switch key {
		case "esc":
			m.titleInput.Blur()
			m.mode = prPreview
			return nil, false
		case "enter":
			newTitle := strings.TrimSpace(m.titleInput.Value())
			m.titleInput.Blur()
			if newTitle != "" {
				if m.proposal == nil {
					m.proposal = &models.PRProposal{BaseBranch: m.baseBranch}
				}
				m.proposal.Title = newTitle
				m.proposal.Success = true
				m.errMsg = ""
			}
			m.mode = prPreview
			return nil, false
		}
		var cmd tea.Cmd
		m.titleInput, cmd = m.titleInput.Update(msg)
		return cmd, false

	case prConfirmCreate:
		switch key {
		case "left", "right", "tab", "h", "l":
			m.confirmYes = !m.confirmYes
		case "y", "Y", "o", "O":
			if !m.isPushed {
				m.actionErr = true
				m.actionMsg = "La branche locale doit être poussée sur origin avant de créer la PR."
				m.mode = prPreview
				return nil, false
			}
			return m.startCreatePR(), false
		case "n", "N", "esc", "q":
			m.mode = prPreview
		case "enter":
			if m.confirmYes {
				if !m.isPushed {
					m.actionErr = true
					m.actionMsg = "La branche locale doit être poussée sur origin avant de créer la PR."
					m.mode = prPreview
					return nil, false
				}
				return m.startCreatePR(), false
			}
			m.mode = prPreview
		}
	}
	return nil, false
}

func (m *PRModel) View() string {
	st := m.styles
	w := maxInt(56, m.width)
	h := maxInt(14, m.height)
	header := st.Accent.Render("⎇  Créer une Pull Request") + "   " +
		st.Muted.Render("Génération IA de la description et création via gh")

	switch m.mode {
	case prLoading:
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			m.spin.View()+" "+st.Secondary.Render("Analyse des branches et de GitHub CLI (gh)..."))

	case prPushing:
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			m.spin.View()+" "+st.Secondary.Render("Envoi de la branche courante sur origin (git push)..."))

	case prCreating:
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			m.spin.View()+" "+st.Secondary.Render("Création de la Pull Request sur GitHub..."))

	case prDone:
		if m.errMsg != "" {
			return lipgloss.JoinVertical(lipgloss.Left, header, "",
				st.Danger.Render("✗ "+m.errMsg), "",
				st.ButtonActive.Render("[Entrée] Retour à l'accueil"))
		}
		lines := []string{header, "", st.Success.Render("✓ " + m.doneMsg)}
		if m.doneURL != "" {
			lines = append(lines, st.AccentAlt.Render("URL : "+m.doneURL))
		}
		lines = append(lines, "", st.ButtonOK.Render("[Entrée] Retour à l'accueil"))
		return lipgloss.JoinVertical(lipgloss.Left, lines...)

	case prSelectBase:
		if m.info == nil {
			return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Danger.Render("Aucune branche disponible."))
		}
		rows := make([]string, 0, len(m.info.BaseBranches)+1)
		for i, b := range m.info.BaseBranches {
			prefix := "  "
			if m.branchCursor == i {
				prefix = st.Accent.Render("› ")
			}
			badge := ""
			if b == m.info.DefaultBase {
				badge = " " + st.Muted.Render("(défaut)")
			}
			rows = append(rows, prefix+st.Heading.Render(b)+badge)
		}
		cancelPrefix := "  "
		if m.branchCursor == len(m.info.BaseBranches) {
			cancelPrefix = st.Accent.Render("› ")
		}
		rows = append(rows, cancelPrefix+st.Muted.Render("Annuler"))

		meta := fmt.Sprintf("Branche courante : %s", m.info.CurrentBranch)
		if !m.isPushed {
			meta += "  ·  " + st.Warning.Render("non poussée sur origin")
		}
		ghWarn := ""
		if !m.info.GHAvailable || !m.info.GHAuthenticated {
			msg := m.info.GHError
			if msg == "" {
				msg = "GitHub CLI (gh) indisponible ou non authentifié."
			}
			ghWarn = st.Warning.Render("⚠ " + msg)
		}
		actionNote := ""
		if m.actionMsg != "" {
			style := st.Success
			if m.actionErr {
				style = st.Danger
			}
			actionNote = style.Render(m.actionMsg)
		}
		return lipgloss.JoinVertical(lipgloss.Left,
			header, "",
			st.Secondary.Render(meta),
			"",
			st.Title.Render("Choisir la branche cible"),
			strings.Join(rows, "\n"),
			"",
			ghWarn,
			actionNote,
			st.Muted.Render("↑/↓ naviguer · Entrée générer la PR · Échap annuler"),
		)

	case prPushPrompt:
		yesBtn, noBtn := st.Button.Render("[O] Pousser maintenant"), st.ButtonActive.Render("[N] Continuer sans pousser")
		if m.pushYes {
			yesBtn, noBtn = st.ButtonOK.Render("[O] Pousser maintenant"), st.Button.Render("[N] Continuer sans pousser")
		}
		branch := ""
		if m.info != nil {
			branch = m.info.CurrentBranch
		}
		modal := st.Modal.Width(minInt(w-6, 70)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("⚠ Branche non poussée sur origin"),
			"",
			st.Primary.Render(fmt.Sprintf("La branche '%s' n'est pas encore sur origin. Voulez-vous la pousser avant de générer la PR ?", branch)),
			"",
			lipgloss.JoinHorizontal(lipgloss.Center, yesBtn, "  ", noBtn),
		))
		return components.CompositeOverlay(header, modal, w, h)

	case prGenerating:
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			components.RenderTelemetryPanel(
				fmt.Sprintf("Génération de la Pull Request (base : %s)", m.baseBranch),
				m.liveProgress, time.Since(m.genStartTime), m.throughput, m.animTick,
				maxInt(48, w-8), st,
			), "",
			st.Muted.Render("Échap pour annuler"),
		)
	}

	// Vue de prévisualisation + modales superposées
	base := m.renderPreview(header)
	switch m.mode {
	case prFeedbackModal:
		modal := st.Modal.Width(minInt(w-6, 72)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Régénérer avec une consigne"),
			st.Muted.Render("Indiquez ce que l'IA doit ajuster dans le titre ou la description."),
			"",
			m.feedbackInput.View(),
			"",
			st.Muted.Render("Entrée : régénérer · Esc : annuler"),
		))
		return components.CompositeOverlay(base, modal, w, h)

	case prTitleModal:
		modal := st.Modal.Width(minInt(w-6, 72)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("✎ Éditer le titre de la Pull Request"),
			"",
			m.titleInput.View(),
			"",
			st.Muted.Render("Entrée : appliquer · Esc : annuler"),
		))
		return components.CompositeOverlay(base, modal, w, h)

	case prConfirmCreate:
		kind := "Pull Request"
		if m.draft {
			kind = "Pull Request en brouillon (draft)"
		}
		yesBtn, noBtn := st.Button.Render("[Y / O] Confirmer"), st.ButtonActive.Render("[N / Esc] Annuler")
		if m.confirmYes {
			yesBtn, noBtn = st.ButtonOK.Render("[Y / O] Confirmer"), st.Button.Render("[N / Esc] Annuler")
		}
		modal := st.Modal.Width(minInt(w-6, 74)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Warning.Render(fmt.Sprintf("Créer cette %s vers « %s » ?", kind, m.baseBranch)),
			"",
			st.Heading.Render(m.proposal.Title),
			"",
			lipgloss.JoinHorizontal(lipgloss.Center, yesBtn, "  ", noBtn),
		))
		return components.CompositeOverlay(base, modal, w, h)
	}
	return base
}

func (m *PRModel) renderPreview(header string) string {
	st := m.styles
	if m.errMsg != "" {
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			st.Danger.Render("✗ Échec de génération"),
			st.Primary.Render(m.errMsg), "",
			st.Muted.Render("[R] Régénérer   [T] Éditer le titre   [A / Esc] Annuler"))
	}
	if m.proposal == nil {
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			st.Danger.Render("Aucune proposition de Pull Request disponible."))
	}
	branchLabel := m.baseBranch
	if m.info != nil && m.info.CurrentBranch != "" {
		branchLabel = fmt.Sprintf("%s → %s", m.info.CurrentBranch, m.baseBranch)
	}
	if m.proposal.CommitCount > 0 {
		branchLabel += fmt.Sprintf("  ·  %d commit(s)", m.proposal.CommitCount)
	}
	note := ""
	if m.actionMsg != "" {
		style := st.Success
		if m.actionErr {
			style = st.Danger
		}
		note = style.Render(m.actionMsg)
	}
	actions := "[V] Créer la PR   [D] Créer en draft   [R] Régénérer   [T] Éditer le titre   [A] Annuler"
	return lipgloss.JoinVertical(lipgloss.Left,
		header, "",
		st.Muted.Render(branchLabel),
		st.Title.Render("Titre : "+m.proposal.Title),
		m.vp.View(),
		note,
		st.Muted.Render(actions),
	)
}
