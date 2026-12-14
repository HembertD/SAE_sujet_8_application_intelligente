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
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type commitSubMode int

const (
	cmLoadingDiff commitSubMode = iota
	cmConflictBlocked
	cmEmptyStaged
	cmStaging
	cmGenerating
	cmReview
	cmDiffInspect
	cmFeedbackModal
	cmTypeModal
	cmTypeCommentModal
	cmManualEditModal
	cmApplying
	cmPushConfirm
	cmPushing
	cmDone
)

// CommitModel gère le studio interactif [1] Commit IA avec split-pane fichiers / proposition,
// visionneuse de diff unifié colorée, streaming annulable (Esc) et édition multi-champs.
type CommitModel struct {
	client bridge.BackendClient
	status *models.RepoStatus
	styles theme.Styles
	width  int
	height int

	mode         commitSubMode
	spin         spinner.Model
	animTick     int
	genStartTime time.Time
	liveProg     models.GenerationProgress
	throughput   *core.RingBuffer[float64]
	streamSeq    uint64
	activeStream *core.StreamSub[models.GenerationProgress]

	diffResp   *models.DiffResponse
	fileCursor int
	diffFocus  bool
	diffVP     viewport.Model
	diffReady  bool

	proposal *models.CommitProposal
	isError  bool
	errMsg   string

	actionCursor int // 0:V, 1:R, 2:T, 3:M, 4:D, 5:A
	confirmYes   bool
	commitSHA    string
	doneMessage  string
	doneError    string

	// Modale [R] feedback
	feedbackInput textinput.Model

	// Modale [T] type forcé
	typeCursor       int
	chosenForcedType string
	typeCommentInput textinput.Model

	// Modale [M] édition manuelle
	editType    textinput.Model
	editScope   textinput.Model
	editSubject textinput.Model
	editBody    textarea.Model
	editFocus   int // 0..3 + 4:Save

	// Garde globale empêchant de lancer une génération concurrente
	isGenBusy func() bool
}

func newCommitModel(client bridge.BackendClient, st theme.Styles) CommitModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.Accent

	fb := textinput.New()
	fb.Placeholder = "Ex: précise la gestion des secrets, utilise type: fix..."
	fb.CharLimit = 240
	fb.Width = 54

	tc := textinput.New()
	tc.Placeholder = "Consigne optionnelle (Entrée pour passer)..."
	tc.CharLimit = 240
	tc.Width = 54

	et := textinput.New()
	et.Placeholder = "feat, fix, refactor, docs..."
	et.CharLimit = 24
	et.Width = 24

	es := textinput.New()
	es.Placeholder = "cli, bridge, llm (optionnel)"
	es.CharLimit = 40
	es.Width = 30

	esub := textinput.New()
	esub.Placeholder = "description concise à l'impératif"
	esub.CharLimit = 120
	esub.Width = 54

	eb := textarea.New()
	eb.Placeholder = "Détails complémentaires du commit (optionnel)..."
	eb.SetWidth(54)
	eb.SetHeight(4)

	return CommitModel{
		client:           client,
		styles:           st,
		spin:             sp,
		throughput:       core.NewRingBuffer[float64](24),
		feedbackInput:    fb,
		typeCommentInput: tc,
		editType:         et,
		editScope:        es,
		editSubject:      esub,
		editBody:         eb,
	}
}

// SetClient met à jour le client backend utilisé par le studio (ex: changement de dépôt).
func (m *CommitModel) SetClient(client bridge.BackendClient) {
	m.cancelActiveStream()
	m.client = client
	m.diffResp = nil
	m.proposal = nil
}

// SetStyles met à jour le thème actif du studio.
func (m *CommitModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.Accent
	m.refreshDiffViewport()
}

func (m *CommitModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	vpW := maxInt(38, m.rightPaneWidth()-6)
	vpH := maxInt(3, h-11)
	if !m.diffReady {
		m.diffVP = viewport.New(vpW, vpH)
		m.diffReady = true
	} else {
		m.diffVP.Width = vpW
		m.diffVP.Height = vpH
	}
	m.refreshDiffViewport()
}

func (m *CommitModel) leftPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return minInt(44, maxInt(32, m.width/3))
}

func (m *CommitModel) rightPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return maxInt(44, m.width-m.leftPaneWidth()-5)
}

func (m *CommitModel) refreshDiffViewport() {
	if !m.diffReady || m.diffResp == nil || len(m.diffResp.Files) == 0 {
		return
	}
	if m.fileCursor >= len(m.diffResp.Files) {
		m.fileCursor = maxInt(0, len(m.diffResp.Files)-1)
	}
	content := components.RenderUnifiedDiff(m.diffResp.Files[m.fileCursor], m.diffVP.Width, m.styles)
	m.diffVP.SetContent(content)
}

func (m *CommitModel) Start(status *models.RepoStatus) tea.Cmd {
	m.cancelActiveStream()
	m.status = status
	m.diffResp = nil
	m.fileCursor = 0
	m.diffFocus = false
	m.proposal = nil
	m.isError = false
	m.errMsg = ""
	m.doneMessage = ""
	m.doneError = ""
	m.actionCursor = 0

	if status != nil && status.ConflictCount > 0 {
		m.mode = cmConflictBlocked
		return nil
	}
	m.mode = cmLoadingDiff
	return tea.Batch(m.spin.Tick, func() tea.Msg {
		d, err := m.client.GetDiff()
		return diffLoadedMsg{diff: d, err: err}
	})
}

// SetGenerationBusyCheck injecte un prédicat indiquant si une génération IA est déjà active.
func (m *CommitModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

// IsGenerating indique si une génération IA de commit est en cours.
func (m *CommitModel) IsGenerating() bool {
	return m.mode == cmGenerating
}

// HasActiveSession indique si le studio possède une génération en cours ou une proposition prête.
func (m *CommitModel) HasActiveSession() bool {
	return m.mode == cmGenerating || (m.mode == cmReview && m.proposal != nil)
}

func (m *CommitModel) IsBlockingModal() bool {
	if m.mode == cmGenerating {
		return false
	}
	if m.mode == cmDiffInspect && m.proposal == nil {
		return false
	}
	return m.mode != cmReview && m.mode != cmDone && m.mode != cmConflictBlocked
}

func (m *CommitModel) cancelActiveStream() {
	if m.activeStream != nil {
		m.activeStream.Cancel()
		m.activeStream = nil
		cancelBackendGeneration(m.client)
	}
}

func (m *CommitModel) startGeneration(feedback string) tea.Cmd {
	if m.isGenBusy != nil && m.isGenBusy() {
		return func() tea.Msg {
			return generationBusyPopupMsg{detail: "Impossible de lancer ou relancer une génération de commit tant qu'une autre génération IA est déjà en cours."}
		}
	}
	m.cancelActiveStream()
	m.streamSeq++
	seq := m.streamSeq
	sub := core.NewStreamSub[models.GenerationProgress](context.Background(), seq, 64)
	m.activeStream = sub

	m.mode = cmGenerating
	m.genStartTime = time.Now()
	m.liveProg = models.GenerationProgress{Phase: "context"}
	m.throughput.Clear()

	streamCmd := sub.Start(func(ctx context.Context, emit func(models.GenerationProgress)) tea.Msg {
		prop, err := m.client.GenerateCommitWithProgress(feedback, func(p models.GenerationProgress) {
			if ctx.Err() == nil {
				emit(p)
			}
		})
		return commitGeneratedMsg{streamID: seq, proposal: prop, err: err}
	})

	return tea.Batch(streamCmd, animTickCmd())
}

func (m *CommitModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false

	case animTickMsg:
		if m.mode == cmGenerating {
			m.animTick++
			return animTickCmd(), false
		}
		return nil, false

	case core.StreamEvent[models.GenerationProgress]:
		if m.activeStream == nil || msg.StreamID != m.activeStream.ID() || m.mode != cmGenerating {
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

	case diffLoadedMsg:
		if msg.err != nil {
			m.mode = cmDone
			m.doneError = fmt.Sprintf("Échec de récupération du diff : %v", msg.err)
			return nil, false
		}
		m.diffResp = msg.diff
		m.fileCursor = 0
		m.diffFocus = false
		m.refreshDiffViewport()
		if m.diffReady {
			m.diffVP.GotoTop()
		}
		if m.diffResp == nil || len(m.diffResp.Files) == 0 {
			m.mode = cmEmptyStaged
			m.confirmYes = true
			return nil, false
		}
		m.mode = cmDiffInspect
		return nil, false

	case stageAllDoneMsg:
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "erreur lors de l'indexation"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			}
			m.mode = cmDone
			m.doneError = detail
			return nil, false
		}
		m.mode = cmLoadingDiff
		return func() tea.Msg {
			d, err := m.client.GetDiff()
			return diffLoadedMsg{diff: d, err: err}
		}, false

	case commitGeneratedMsg:
		if msg.streamID != m.streamSeq {
			return nil, false
		}
		m.activeStream = nil
		if isGenerationCanceledErr(msg.err) {
			m.errMsg = ""
			m.isError = false
			m.mode = cmDiffInspect
			return nil, false
		}
		m.proposal = msg.proposal
		m.isError = (msg.err != nil) || (msg.proposal != nil && (!msg.proposal.Success || msg.proposal.Subject == "" || strings.ToLower(msg.proposal.Type) == "erreur"))
		if m.isError {
			m.errMsg = "délai d'attente dépassé (timeout) ou aucune réponse du serveur LLM"
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.proposal != nil && msg.proposal.Error != "" {
				m.errMsg = msg.proposal.Error
			}
			if m.proposal == nil {
				m.proposal = &models.CommitProposal{Success: false, Type: "feat", Error: m.errMsg}
			}
			m.actionCursor = 1
			ui.NotifyError("Échec de la génération du commit : " + m.errMsg)
		} else {
			m.errMsg = ""
			m.actionCursor = 0
			ui.NotifySuccess("Message de commit généré avec succès !")
		}
		m.mode = cmReview
		return nil, false

	case commitAppliedMsg:
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "impossible d'appliquer le commit"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			}
			m.mode = cmDone
			m.doneError = detail
			return nil, false
		}
		m.commitSHA = msg.res.Sha
		m.confirmYes = false
		m.mode = cmPushConfirm
		return nil, false

	case pushDoneMsg:
		m.mode = cmDone
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "échec du push"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			}
			m.doneError = fmt.Sprintf("Commit [%s] créé, mais échec du push : %s", m.commitSHA, detail)
		} else {
			m.doneMessage = fmt.Sprintf("Commit [%s] créé et poussé avec succès ! (%s)", m.commitSHA, msg.res.Message)
		}
		return nil, false

	case tea.MouseMsg:
		if m.mode == cmDiffInspect && m.diffReady {
			var cmd tea.Cmd
			m.diffVP, cmd = m.diffVP.Update(msg)
			return cmd, false
		}

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *CommitModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := msg.String()

	switch m.mode {
	case cmLoadingDiff, cmStaging, cmApplying, cmPushing:
		return nil, false

	case cmGenerating:
		if k == "esc" {
			m.cancelActiveStream()
			m.streamSeq++
			m.isError = true
			m.errMsg = "Génération interrompue par l'utilisateur."
			if m.proposal == nil {
				m.proposal = &models.CommitProposal{Success: false, Type: "feat", Error: m.errMsg}
			}
			m.actionCursor = 1
			m.mode = cmReview
			return func() tea.Msg { return toastMsg{text: "Génération annulée", isError: false} }, false
		}
		return nil, false

	case cmConflictBlocked, cmDone:
		if k == "enter" || k == "esc" || k == "r" || k == "q" {
			return nil, true
		}
		return nil, false

	case cmEmptyStaged:
		switch k {
		case "left", "right", "tab", "h", "l":
			m.confirmYes = !m.confirmYes
		case "o", "O", "y", "Y", "s", "S":
			m.confirmYes = true
			return m.runStageAll(), false
		case "n", "N", "esc":
			return nil, true
		case "enter":
			if m.confirmYes {
				return m.runStageAll(), false
			}
			return nil, true
		}
		return nil, false

	case cmPushConfirm:
		switch k {
		case "left", "right", "tab", "h", "l":
			m.confirmYes = !m.confirmYes
		case "o", "O", "y", "Y":
			return m.runPush(), false
		case "n", "N", "esc":
			m.mode = cmDone
			m.doneMessage = fmt.Sprintf("Commit créé avec succès ! [SHA: %s]", m.commitSHA)
		case "enter":
			if m.confirmYes {
				return m.runPush(), false
			}
			m.mode = cmDone
			m.doneMessage = fmt.Sprintf("Commit créé avec succès ! [SHA: %s]", m.commitSHA)
		}
		return nil, false

	case cmDiffInspect:
		switch k {
		case "tab":
			m.diffFocus = !m.diffFocus
			return nil, false
		case "g", "G":
			return m.startGeneration(""), false
		case "enter":
			if !m.diffFocus {
				return m.startGeneration(""), false
			}
		case "d", "D":
			if m.proposal != nil {
				m.mode = cmReview
			}
			return nil, false
		case "esc":
			if m.proposal != nil {
				m.mode = cmReview
				return nil, false
			}
			return nil, true
		case "a", "A", "q":
			if m.proposal != nil {
				m.mode = cmReview
				return nil, false
			}
			return nil, true
		case "left", "h", "p":
			if m.diffResp != nil && m.fileCursor > 0 {
				m.fileCursor--
				m.refreshDiffViewport()
				m.diffVP.GotoTop()
			}
			return nil, false
		case "right", "l", "n":
			if m.diffResp != nil && m.fileCursor < len(m.diffResp.Files)-1 {
				m.fileCursor++
				m.refreshDiffViewport()
				m.diffVP.GotoTop()
			}
			return nil, false
		case "up", "k":
			if !m.diffFocus {
				if m.diffResp != nil && m.fileCursor > 0 {
					m.fileCursor--
					m.refreshDiffViewport()
					m.diffVP.GotoTop()
				}
				return nil, false
			}
		case "down", "j":
			if !m.diffFocus {
				if m.diffResp != nil && m.fileCursor < len(m.diffResp.Files)-1 {
					m.fileCursor++
					m.refreshDiffViewport()
					m.diffVP.GotoTop()
				}
				return nil, false
			}
		}
		if m.diffReady {
			var cmd tea.Cmd
			m.diffVP, cmd = m.diffVP.Update(msg)
			return cmd, false
		}
		return nil, false

	case cmFeedbackModal:
		switch k {
		case "esc":
			m.mode = cmReview
			return nil, false
		case "enter":
			fb := strings.TrimSpace(m.feedbackInput.Value())
			if fb == "" {
				fb = "Corrige et améliore la précision du message."
			}
			return m.startGeneration(fb), false
		}
		var cmd tea.Cmd
		m.feedbackInput, cmd = m.feedbackInput.Update(msg)
		return cmd, false

	case cmTypeModal:
		switch k {
		case "esc", "a", "A":
			m.mode = cmReview
			return nil, false
		case "up", "k":
			if m.typeCursor > 0 {
				m.typeCursor--
			}
		case "down", "j":
			if m.typeCursor < len(views.ConventionalCommitTypes)-1 {
				m.typeCursor++
			}
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			if t, ok := views.ResolveForcedType(k); ok {
				m.chosenForcedType = t
				m.typeCommentInput.SetValue("")
				m.typeCommentInput.Focus()
				m.mode = cmTypeCommentModal
			}
		case "enter":
			m.chosenForcedType = views.ConventionalCommitTypes[m.typeCursor].Type
			m.typeCommentInput.SetValue("")
			m.typeCommentInput.Focus()
			m.mode = cmTypeCommentModal
		}
		return nil, false

	case cmTypeCommentModal:
		switch k {
		case "esc":
			m.mode = cmTypeModal
			return nil, false
		case "enter":
			fb := views.BuildForcedTypeFeedback(m.chosenForcedType, m.typeCommentInput.Value())
			return m.startGeneration(fb), false
		}
		var cmd tea.Cmd
		m.typeCommentInput, cmd = m.typeCommentInput.Update(msg)
		return cmd, false

	case cmManualEditModal:
		return m.handleManualEditKey(msg), false

	case cmReview:
		switch k {
		case "up", "k":
			if m.diffResp != nil && m.fileCursor > 0 {
				m.fileCursor--
				m.refreshDiffViewport()
			}
		case "down", "j":
			if m.diffResp != nil && m.fileCursor < len(m.diffResp.Files)-1 {
				m.fileCursor++
				m.refreshDiffViewport()
			}
		case "left", "h":
			if m.actionCursor > 0 {
				m.actionCursor--
				if m.isError && m.actionCursor == 0 {
					m.actionCursor = 1
				}
			}
		case "right", "l":
			if m.actionCursor < 5 {
				m.actionCursor++
			}
		case "tab":
			m.actionCursor = (m.actionCursor + 1) % 6
			if m.isError && m.actionCursor == 0 {
				m.actionCursor = 1
			}
		case "shift+tab":
			m.actionCursor = (m.actionCursor - 1 + 6) % 6
			if m.isError && m.actionCursor == 0 {
				m.actionCursor = 5
			}
		case "v", "V":
			if !m.isError {
				return m.applyCurrentCommit(), false
			}
		case "r", "R":
			m.feedbackInput.SetValue("")
			m.feedbackInput.Focus()
			m.mode = cmFeedbackModal
		case "t", "T":
			m.typeCursor = 0
			m.mode = cmTypeModal
		case "m", "M":
			m.openManualEdit()
		case "d", "D":
			m.refreshDiffViewport()
			m.diffVP.GotoTop()
			m.mode = cmDiffInspect
		case "a", "A", "esc":
			return nil, true
		case "enter":
			switch m.actionCursor {
			case 0:
				if !m.isError {
					return m.applyCurrentCommit(), false
				}
			case 1:
				m.feedbackInput.SetValue("")
				m.feedbackInput.Focus()
				m.mode = cmFeedbackModal
			case 2:
				m.typeCursor = 0
				m.mode = cmTypeModal
			case 3:
				m.openManualEdit()
			case 4:
				m.refreshDiffViewport()
				m.diffVP.GotoTop()
				m.mode = cmDiffInspect
			case 5:
				return nil, true
			}
		}
	}
	return nil, false
}

func (m *CommitModel) runStageAll() tea.Cmd {
	m.mode = cmStaging
	return func() tea.Msg {
		res, err := m.client.StageAll()
		return stageAllDoneMsg{res: res, err: err}
	}
}

func (m *CommitModel) applyCurrentCommit() tea.Cmd {
	if m.proposal == nil {
		return nil
	}
	msg := m.proposal.Type
	if m.proposal.Scope != "" {
		msg += "(" + m.proposal.Scope + ")"
	}
	msg += ": " + m.proposal.Subject
	if m.proposal.Body != "" {
		msg += "\n\n" + m.proposal.Body
	}
	m.mode = cmApplying
	return func() tea.Msg {
		res, err := m.client.ApplyCommit(msg)
		return commitAppliedMsg{res: res, err: err}
	}
}

func (m *CommitModel) runPush() tea.Cmd {
	m.mode = cmPushing
	return func() tea.Msg {
		res, err := m.client.Push()
		return pushDoneMsg{res: res, err: err}
	}
}

func (m *CommitModel) openManualEdit() {
	if m.proposal == nil {
		m.proposal = &models.CommitProposal{Type: "feat"}
	}
	t := m.proposal.Type
	if strings.ToLower(t) == "erreur" || t == "" {
		t = "feat"
	}
	m.editType.SetValue(t)
	m.editScope.SetValue(m.proposal.Scope)
	subj := m.proposal.Subject
	if strings.Contains(strings.ToLower(subj), "erreur") || strings.Contains(strings.ToLower(subj), "aucune réponse") {
		subj = ""
	}
	m.editSubject.SetValue(subj)
	m.editBody.SetValue(m.proposal.Body)
	m.editFocus = 0
	m.syncManualEditFocus()
	m.mode = cmManualEditModal
}

func (m *CommitModel) syncManualEditFocus() {
	m.editType.Blur()
	m.editScope.Blur()
	m.editSubject.Blur()
	m.editBody.Blur()
	switch m.editFocus {
	case 0:
		m.editType.Focus()
	case 1:
		m.editScope.Focus()
	case 2:
		m.editSubject.Focus()
	case 3:
		m.editBody.Focus()
	}
}

func (m *CommitModel) handleManualEditKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	switch k {
	case "esc":
		m.mode = cmReview
		return nil
	case "ctrl+s":
		m.commitManualEdit()
		return nil
	case "tab":
		m.editFocus = (m.editFocus + 1) % 5
		m.syncManualEditFocus()
		return nil
	case "shift+tab":
		m.editFocus = (m.editFocus + 4) % 5
		m.syncManualEditFocus()
		return nil
	case "enter":
		if m.editFocus == 4 {
			m.commitManualEdit()
			return nil
		}
		if m.editFocus != 3 {
			m.editFocus = (m.editFocus + 1) % 5
			m.syncManualEditFocus()
			return nil
		}
	}

	var cmd tea.Cmd
	switch m.editFocus {
	case 0:
		m.editType, cmd = m.editType.Update(msg)
	case 1:
		m.editScope, cmd = m.editScope.Update(msg)
	case 2:
		m.editSubject, cmd = m.editSubject.Update(msg)
	case 3:
		m.editBody, cmd = m.editBody.Update(msg)
	}
	return cmd
}

func (m *CommitModel) commitManualEdit() {
	t := strings.TrimSpace(m.editType.Value())
	if t == "" {
		t = "feat"
	}
	m.proposal.Type = t
	m.proposal.Scope = strings.TrimSpace(m.editScope.Value())
	m.proposal.Subject = strings.TrimSpace(m.editSubject.Value())
	m.proposal.Body = strings.TrimSpace(m.editBody.Value())
	if m.proposal.Subject != "" && strings.ToLower(m.proposal.Type) != "erreur" {
		m.proposal.Success = true
		m.isError = false
		m.actionCursor = 0
	}
	m.mode = cmReview
}

func (m *CommitModel) View() string {
	st := m.styles
	w := maxInt(56, m.width)
	h := maxInt(14, m.height)

	header := st.Title.Render("◆  Commit Studio") + "   " + st.Muted.Render("Conventional Commits & Inspection Diff")

	switch m.mode {
	case cmConflictBlocked:
		count := 0
		if m.status != nil {
			count = m.status.ConflictCount
		}
		return lipgloss.JoinVertical(lipgloss.Left, header, "",
			st.ModalDanger.Width(minInt(w-4, 72)).Render(lipgloss.JoinVertical(lipgloss.Left,
				st.Danger.Render("✗ Conflits Git Non Résolus"),
				"",
				st.Secondary.Render(fmt.Sprintf("%d fichier(s) sont encore en conflit : impossible de créer un commit classique.", count)),
				st.Muted.Render("Utilisez l'onglet [3] Conflits pour les résoudre avant de committer."),
				"",
				st.ButtonActive.Render("[Entrée / Esc] Retour"),
			)),
		)

	case cmLoadingDiff:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Analyse de l'index Git et filtrage des secrets..."))

	case cmStaging:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Indexation des fichiers (git add -A)..."))

	case cmApplying:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Création du commit Git en cours..."))

	case cmPushing:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Envoi vers le dépôt distant (git push)..."))

	case cmDone:
		box := st.Modal
		body := ""
		if m.doneError != "" {
			box = st.ModalDanger
			body = lipgloss.JoinVertical(lipgloss.Left,
				st.Danger.Render("✗ Opération échouée"),
				"",
				st.Primary.Width(minInt(w-10, 68)).Render(m.doneError),
				"",
				st.ButtonActive.Render("[Entrée] Retour"),
			)
		} else {
			body = lipgloss.JoinVertical(lipgloss.Left,
				st.Success.Render("✓ "+m.doneMessage),
				"",
				st.ButtonOK.Render("[Entrée] Retour à l'accueil"),
			)
		}
		return lipgloss.JoinVertical(lipgloss.Left, header, "", box.Width(minInt(w-4, 74)).Render(body))
	}

	// Base split-pane pour les modes interactifs & overlays
	base := m.renderWorkspaceSplit(w, h, header)

	switch m.mode {
	case cmEmptyStaged:
		modal := m.renderYesNoModal("Aucun fichier indexé (staged)",
			"Souhaitez-vous indexer toutes les modifications avec « git add -A » ?",
			"[O / S] Oui, indexer", "[N] Annuler", st)
		return components.CompositeOverlay(base, modal, w, h)

	case cmPushConfirm:
		modal := m.renderYesNoModal("Commit créé avec succès",
			fmt.Sprintf("SHA : %s\nVoulez-vous pousser les commits vers le dépôt distant (git push) ?", m.commitSHA),
			"[O] Oui, git push", "[N] Non, rester local", st)
		return components.CompositeOverlay(base, modal, w, h)

	case cmFeedbackModal:
		modal := st.Modal.Width(minInt(w-6, 70)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Régénérer avec consigne"),
			st.Muted.Render("Indiquez ce que l'IA doit ajuster (style, portée, précision...)."),
			"",
			m.feedbackInput.View(),
			"",
			st.Muted.Render("Entrée : régénérer  ·  Esc : annuler"),
		))
		return components.CompositeOverlay(base, modal, w, h)

	case cmTypeModal:
		modal := m.renderTypeModal(w)
		return components.CompositeOverlay(base, modal, w, h)

	case cmTypeCommentModal:
		modal := st.Modal.Width(minInt(w-6, 70)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Type imposé : "+m.chosenForcedType),
			st.Muted.Render("Ajoutez une consigne optionnelle ou appuyez directement sur Entrée."),
			"",
			m.typeCommentInput.View(),
			"",
			st.Muted.Render("Entrée : générer  ·  Esc : changer de type"),
		))
		return components.CompositeOverlay(base, modal, w, h)

	case cmManualEditModal:
		modal := m.renderManualEditModal(w)
		return components.CompositeOverlay(base, modal, w, h)
	}

	return base
}

func (m *CommitModel) renderWorkspaceSplit(w, h int, header string) string {
	st := m.styles
	if w < 100 {
		fileCount := 0
		if m.diffResp != nil {
			fileCount = len(m.diffResp.Files)
		}
		summary := st.Muted.Render(fmt.Sprintf("Fichiers Indexés (Staged) : %d  ·  [D] Diff unifié", fileCount))
		if m.diffResp != nil && len(m.diffResp.Files) > 0 && m.fileCursor < len(m.diffResp.Files) {
			f := m.diffResp.Files[m.fileCursor]
			summary = st.Heading.Render(fmt.Sprintf("Staged (%d) : ", fileCount)) +
				st.Secondary.Render(ansi.Truncate(f.Path, maxInt(16, w-30), "…")) + "  " +
				st.Muted.Render("[D] Diff")
		}
		paneW := maxInt(44, w-2)
		paneH := maxInt(8, h-6)
		rightPane := st.PaneFocused.Width(paneW).Height(paneH).Render(m.renderRightPane(paneW - 4))
		return lipgloss.JoinVertical(lipgloss.Left, header, summary, rightPane)
	}

	leftW := m.leftPaneWidth()
	rightW := m.rightPaneWidth()
	paneH := maxInt(10, h-5)

	leftStyle, rightStyle := st.Pane, st.PaneFocused
	if m.mode == cmDiffInspect && !m.diffFocus {
		leftStyle, rightStyle = st.PaneFocused, st.Pane
	}

	leftPane := leftStyle.Width(leftW).Height(paneH).Render(m.renderFilesList(leftW - 4))
	rightPane := rightStyle.Width(rightW).Height(paneH).Render(m.renderRightPane(rightW - 4))

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane),
	)
}

func (m *CommitModel) renderFilesList(innerW int) string {
	st := m.styles
	if m.diffResp == nil || len(m.diffResp.Files) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Heading.Render("Fichiers Indexés (Staged)"),
			"",
			st.Muted.Render("Aucun fichier indexé."),
		)
	}

	totalAdd, totalDel := 0, 0
	for _, f := range m.diffResp.Files {
		totalAdd += f.Added
		totalDel += f.Removed
	}

	lines := []string{
		st.Heading.Render(fmt.Sprintf("Fichiers Indexés (Staged)  %d", len(m.diffResp.Files))) + "  " +
			st.Success.Render(fmt.Sprintf("+%d", totalAdd)) + " " +
			st.Danger.Render(fmt.Sprintf("-%d", totalDel)),
		st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
	}

	maxRows := maxInt(4, m.height-11)
	start := 0
	if m.fileCursor >= maxRows {
		start = m.fileCursor - maxRows + 1
	}
	end := minInt(len(m.diffResp.Files), start+maxRows)

	for i := start; i < end; i++ {
		f := m.diffResp.Files[i]
		selected := i == m.fileCursor
		prefix := "  "
		if selected {
			prefix = st.Accent.Render("▎ ")
		}

		statusColor := st.Theme.Info
		switch f.Status {
		case "A":
			statusColor = st.Theme.Success
		case "D":
			statusColor = st.Theme.Danger
		case "M":
			statusColor = st.Theme.Warning
		}
		badge := lipgloss.NewStyle().Bold(true).Foreground(statusColor).Render(f.Status)
		bar := components.RenderDiffMiniBar(f.Added, f.Removed, 5, st)

		avail := maxInt(10, innerW-16)
		name := ansi.Truncate(f.Path, avail, "…")
		nameStyled := st.Secondary.Render(name)
		if selected {
			nameStyled = st.Heading.Render(name)
		}

		row := fmt.Sprintf("%s%s %s  %s", prefix, badge, nameStyled, bar)
		if f.HasSecretsMasked {
			row += " " + st.Warning.Render("!")
		}
		lines = append(lines, row)
	}

	if m.mode == cmDiffInspect {
		lines = append(lines, "", st.Muted.Render("↑/↓ fichier  ·  Tab diff  ·  [G] générer"))
	} else {
		lines = append(lines, "", st.Muted.Render("↑/↓ fichier  ·  [D] voir diff unifié"))
	}
	return strings.Join(lines, "\n")
}

func (m *CommitModel) renderRightPane(innerW int) string {
	st := m.styles
	if m.mode == cmGenerating {
		elapsed := time.Since(m.genStartTime)
		return components.RenderTelemetryPanel(
			"Génération du message de commit",
			m.liveProg,
			elapsed,
			m.throughput,
			m.animTick,
			innerW,
			st,
		)
	}

	if m.mode == cmDiffInspect && m.diffReady {
		fileLabel := ""
		if m.diffResp != nil && m.fileCursor < len(m.diffResp.Files) {
			fileLabel = m.diffResp.Files[m.fileCursor].Path
		}
		focusBadge := st.Muted.Render("Focus : Fichiers")
		if m.diffFocus {
			focusBadge = st.Accent.Render("Focus : Diff")
		}
		var btns []string
		btns = append(btns, st.ButtonOK.Render("[G] Générer le commit IA"))
		if m.diffFocus {
			btns = append(btns, st.ButtonActive.Render("[Tab] Fichiers"))
		} else {
			btns = append(btns, st.Button.Render("[Tab] Défiler diff"))
		}
		if m.proposal != nil {
			btns = append(btns, st.Button.Render("[D] Proposition"))
		} else {
			btns = append(btns, st.Button.Render("[Esc] Retour"))
		}

		return lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Visionneuse Diff Unifié")+"  "+st.Muted.Render(fileLabel)+"  "+focusBadge+
				"  "+st.Muted.Render(fmt.Sprintf("%3.f%%", m.diffVP.ScrollPercent()*100)),
			"",
			m.diffVP.View(),
			"",
			strings.Join(btns, " "),
		)
	}

	// Vue proposition Conventional Commit
	var body []string
	if m.isError {
		body = append(body,
			st.Danger.Render("✗ Proposition IA indisponible"),
			"",
			st.Primary.Width(innerW).Render(m.errMsg),
			"",
			st.Muted.Render("Vous pouvez régénérer [R], imposer un type [T] ou rédiger manuellement [M]."),
		)
	} else if m.proposal != nil {
		tc := st.CommitTypeColor(m.proposal.Type)
		titleLine := st.Title.Render("◆ Proposition Conventional Commit")
		headerLine := st.Pill(strings.ToUpper(m.proposal.Type), tc)
		if m.proposal.Scope != "" {
			headerLine += " " + st.Muted.Render("("+m.proposal.Scope+")")
		}
		headerLine += "  " + st.Heading.Render(m.proposal.Subject)

		body = append(body, titleLine, "", headerLine)
		if strings.TrimSpace(m.proposal.Body) != "" {
			body = append(body, "", st.Secondary.Width(innerW).Render(m.proposal.Body))
		}
		if m.proposal.Metrics != nil && m.proposal.Metrics.TotalTokens > 0 {
			mt := m.proposal.Metrics
			body = append(body, "",
				st.Muted.Render(strings.Repeat("─", maxInt(20, innerW))),
				st.Muted.Render(fmt.Sprintf("Modèle %s  ·  %d tokens  ·  %.1fs  ·  %.1f tok/s",
					mt.Model, mt.TotalTokens, float64(mt.DurationMs)/1000.0, mt.TokensPerSecond)),
			)
		}
	}

	// Barre d'actions du commit
	type act struct {
		key      string
		label    string
		disabled bool
	}
	actions := []act{
		{"V", "Valider", m.isError},
		{"R", "Régénérer", false},
		{"T", "Type", false},
		{"M", "Éditer", false},
		{"D", "Diff", false},
		{"A", "Retour", false},
	}

	var btns []string
	for i, a := range actions {
		txt := fmt.Sprintf("[%s] %s", a.key, a.label)
		switch {
		case a.disabled:
			btns = append(btns, st.Muted.Render(txt))
		case i == m.actionCursor && i == 0:
			btns = append(btns, st.ButtonOK.Render(txt))
		case i == m.actionCursor:
			btns = append(btns, st.ButtonActive.Render(txt))
		default:
			btns = append(btns, st.Button.Render(txt))
		}
	}

	body = append(body, "", strings.Join(btns, " "))
	return strings.Join(body, "\n")
}

func (m *CommitModel) renderYesNoModal(title, msg, yesLabel, noLabel string, st theme.Styles) string {
	yesBtn := st.Button.Render(yesLabel)
	noBtn := st.ButtonActive.Render(noLabel)
	if m.confirmYes {
		yesBtn = st.ButtonOK.Render(yesLabel)
		noBtn = st.Button.Render(noLabel)
	}
	return st.Modal.Width(minInt(maxInt(48, m.width-8), 68)).Render(lipgloss.JoinVertical(lipgloss.Left,
		st.Title.Render("◆ "+title),
		"",
		st.Primary.Render(msg),
		"",
		lipgloss.JoinHorizontal(lipgloss.Center, yesBtn, "  ", noBtn),
	))
}

func (m *CommitModel) renderTypeModal(w int) string {
	st := m.styles
	var rows []string
	for i, opt := range views.ConventionalCommitTypes {
		cur := "  "
		style := st.Secondary
		if i == m.typeCursor {
			cur = st.Accent.Render("▎ ")
			style = st.Heading
		}
		pill := st.Pill(opt.Type, st.CommitTypeColor(opt.Type))
		rows = append(rows, fmt.Sprintf("%s%s %-10s %s", cur, st.KeyCap.Render(fmt.Sprintf("%d", i+1)), pill, style.Render(opt.Description)))
	}
	return st.Modal.Width(minInt(w-6, 72)).Render(lipgloss.JoinVertical(lipgloss.Left,
		st.Title.Render("◆ Imposer un type Conventional Commit"),
		"",
		strings.Join(rows, "\n"),
		"",
		st.Muted.Render("1-9 ou Entrée : sélectionner  ·  Esc : annuler"),
	))
}

func (m *CommitModel) renderManualEditModal(w int) string {
	st := m.styles
	row := func(idx int, label string, content string) string {
		marker := "  "
		if m.editFocus == idx {
			marker = st.Accent.Render("▎ ")
		}
		return marker + st.Muted.Width(10).Render(label) + " " + content
	}
	saveBtn := st.Button.Render("[Ctrl+S] Enregistrer")
	if m.editFocus == 4 {
		saveBtn = st.ButtonOK.Render("[Entrée] Enregistrer")
	}
	return st.Modal.Width(minInt(w-6, 74)).Render(lipgloss.JoinVertical(lipgloss.Left,
		st.Title.Render("◆ Édition manuelle du message de commit"),
		"",
		row(0, "Type", m.editType.View()),
		row(1, "Portée", m.editScope.View()),
		row(2, "Sujet", m.editSubject.View()),
		"",
		row(3, "Corps", m.editBody.View()),
		"",
		lipgloss.JoinHorizontal(lipgloss.Center, saveBtn, "  ", st.Muted.Render("Tab : champ suivant  ·  Esc : annuler")),
	))
}
