package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	"github.com/charmbracelet/x/ansi"
)

type conflictSubMode int

const (
	cfLoading conflictSubMode = iota
	cfClean
	cfFileList
	cfFileActions
	cfGenerating
	cfProposalView
	cfConfirmModal
	cfFinishMsgModal
	cfBusy
)

type conflictActionItem struct {
	id    string
	label string
}

// ConflictModel gère le studio [3] Résolution des Conflits Git en split-pane :
// liste des fichiers en conflit à gauche, inspecteur de sections et résolution IA
// streaming annulable (Esc) + éditeur externe natif (tea.ExecProcess) à droite.
type ConflictModel struct {
	client   bridge.BackendClient
	repoPath string
	styles   theme.Styles
	width    int
	height   int

	mode           conflictSubMode
	spin           spinner.Model
	animTick       int
	genStartTime   time.Time
	liveProg       models.GenerationProgress
	throughput     *core.RingBuffer[float64]
	streamSeq      uint64
	activeStream   *core.StreamSub[models.GenerationProgress]
	actionCursor   int
	proposalCursor int

	list         *models.ConflictListResponse
	fileCursor   int
	previewFocus bool
	selectedFile models.ConflictFile
	proposal     *models.ConflictResolution
	editContent  string
	wasEdited    bool
	vp           viewport.Model
	vpReady      bool
	previewVP    viewport.Model
	previewReady bool

	statusNote string
	statusErr  string

	// Confirmation sécurisée
	confirmKind     string // "apply", "ours", "theirs", "abort", "finish"
	confirmQuestion string
	confirmYes      bool

	// Saisie du message de commit de fin d'opération ([F])
	finishInput textinput.Model

	// Garde globale empêchant de lancer une génération concurrente
	isGenBusy func() bool
}

func newConflictModel(client bridge.BackendClient, st theme.Styles) ConflictModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.Warning

	fi := textinput.New()
	fi.Placeholder = "Message du commit de fusion..."
	fi.CharLimit = 200
	fi.Width = 54

	return ConflictModel{
		client:      client,
		styles:      st,
		spin:        sp,
		throughput:  core.NewRingBuffer[float64](24),
		finishInput: fi,
	}
}

// SetClient met à jour le client backend utilisé par le studio (ex: changement de dépôt).
func (m *ConflictModel) SetClient(client bridge.BackendClient) {
	m.cancelActiveStream()
	m.client = client
	m.repoPath = ""
	m.list = nil
	m.proposal = nil
}

// SetRepoPath renseigne le chemin du dépôt Git pour lire les marqueurs de conflit sur disque.
func (m *ConflictModel) SetRepoPath(path string) {
	m.repoPath = path
}

// SetStyles met à jour le thème du studio Conflits.
func (m *ConflictModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.Warning
	m.refreshProposalViewport()
	m.refreshPreviewViewport()
}

func (m *ConflictModel) leftPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return minInt(44, maxInt(32, m.width/3))
}

func (m *ConflictModel) rightPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return maxInt(44, m.width-m.leftPaneWidth()-5)
}

func (m *ConflictModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	vpW := maxInt(38, m.rightPaneWidth()-6)
	vpH := maxInt(3, h-11)
	if !m.vpReady {
		m.vp = viewport.New(vpW, vpH)
		m.vpReady = true
	} else {
		m.vp.Width = vpW
		m.vp.Height = vpH
	}
	if !m.previewReady {
		m.previewVP = viewport.New(vpW, vpH)
		m.previewReady = true
	} else {
		m.previewVP.Width = vpW
		m.previewVP.Height = vpH
	}
	if m.proposal != nil {
		m.refreshProposalViewport()
	}
	m.refreshPreviewViewport()
}

func (m *ConflictModel) Start() tea.Cmd {
	m.cancelActiveStream()
	m.mode = cfLoading
	m.statusNote = ""
	m.statusErr = ""
	m.fileCursor = 0
	return tea.Batch(m.spin.Tick, m.reloadListCmd())
}

func (m *ConflictModel) reloadListCmd() tea.Cmd {
	return func() tea.Msg {
		l, err := m.client.ListConflicts()
		return conflictsLoadedMsg{list: l, err: err}
	}
}

// SetGenerationBusyCheck injecte un prédicat indiquant si une génération IA est déjà active.
func (m *ConflictModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

// IsGenerating indique si une résolution IA de conflit est en cours.
func (m *ConflictModel) IsGenerating() bool {
	return m.mode == cfGenerating
}

// HasActiveSession indique si le studio possède une génération en cours ou une proposition prête.
func (m *ConflictModel) HasActiveSession() bool {
	return m.mode == cfGenerating || (m.mode == cfProposalView && m.proposal != nil)
}

func (m *ConflictModel) IsBlockingModal() bool {
	return m.mode != cfFileList && m.mode != cfClean && m.mode != cfGenerating
}

func (m *ConflictModel) cancelActiveStream() {
	if m.activeStream != nil {
		m.activeStream.Cancel()
		m.activeStream = nil
		cancelBackendGeneration(m.client)
	}
}

func (m *ConflictModel) refreshPreviewViewport() {
	if !m.previewReady || m.list == nil || len(m.list.Conflicts) == 0 {
		return
	}
	if m.fileCursor >= len(m.list.Conflicts) {
		m.fileCursor = maxInt(0, len(m.list.Conflicts)-1)
	}
	f := m.list.Conflicts[m.fileCursor]
	st := m.styles

	if f.IsBinary {
		m.previewVP.SetContent(st.Warning.Render("◆ Fichier binaire en conflit : utilisez [O] Ma version ou [T] Entrante."))
		return
	}
	if m.repoPath != "" {
		full := filepath.Join(m.repoPath, f.Path)
		if data, err := os.ReadFile(full); err == nil {
			m.previewVP.SetContent(components.RenderConflictFile(f.Path, string(data), m.previewVP.Width, st))
			return
		}
	}
	fallback := []string{
		st.KVRow("Chemin", st.Heading.Render(f.Path), 12),
		st.KVRow("Type", st.Pill(f.ConflictType, st.Theme.Warning), 12),
		st.KVRow("Sections", fmt.Sprintf("%d zone(s) en conflit", f.SectionCount), 12),
	}
	if f.Reason != "" {
		fallback = append(fallback, st.KVRow("Note", st.Secondary.Render(f.Reason), 12))
	}
	m.previewVP.SetContent(strings.Join(fallback, "\n"))
}

func (m *ConflictModel) refreshProposalViewport() {
	if !m.vpReady || m.proposal == nil {
		return
	}
	m.vp.SetContent(components.RenderConflictProposal(m.proposal, m.vp.Width, m.styles))
}

func (m *ConflictModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false

	case animTickMsg:
		if m.mode == cfGenerating {
			m.animTick++
			return animTickCmd(), false
		}
		return nil, false

	case core.StreamEvent[models.GenerationProgress]:
		if m.activeStream == nil || msg.StreamID != m.activeStream.ID() || m.mode != cfGenerating {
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

	case conflictsLoadedMsg:
		if msg.err != nil || msg.list == nil {
			m.statusErr = "Impossible de lister les conflits."
			if msg.err != nil {
				m.statusErr = msg.err.Error()
			}
			m.mode = cfClean
			return nil, false
		}
		m.list = msg.list
		if !m.list.InProgress && len(m.list.Conflicts) == 0 {
			m.mode = cfClean
			return nil, false
		}
		if m.fileCursor >= len(m.list.Conflicts) {
			m.fileCursor = maxInt(0, len(m.list.Conflicts)-1)
		}
		m.refreshPreviewViewport()
		if m.previewReady {
			m.previewVP.GotoTop()
		}
		m.mode = cfFileList
		return nil, false

	case conflictResolvedMsg:
		if msg.streamID != m.streamSeq {
			return nil, false
		}
		m.activeStream = nil
		if isGenerationCanceledErr(msg.err) {
			m.statusErr = ""
			m.statusNote = "Génération annulée par l'utilisateur."
			m.mode = cfFileActions
			return nil, false
		}
		if msg.err != nil || msg.proposal == nil || !msg.proposal.Success {
			detail := "aucune réponse du backend"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.proposal != nil && msg.proposal.Error != "" {
				detail = msg.proposal.Error
			}
			m.statusErr = "Proposition IA indisponible : " + detail
			ui.NotifyError(m.statusErr)
			m.mode = cfFileActions
			return nil, false
		}
		m.proposal = msg.proposal
		m.editContent = msg.proposal.ResolvedFullContent
		m.wasEdited = false
		m.statusErr = ""
		m.proposalCursor = 0
		m.refreshProposalViewport()
		m.vp.GotoTop()
		ui.NotifySuccess("Proposition de résolution prête : relisez-la avant de l'appliquer.")
		m.mode = cfProposalView
		return nil, false

	case conflictActionDoneMsg:
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			detail := "le backend a refusé l'opération"
			if msg.err != nil {
				detail = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				detail = msg.res.Error
			}
			m.statusErr = detail
			m.mode = cfFileList
			return nil, false
		}
		m.statusErr = ""
		m.statusNote = msg.res.Message
		return m.reloadListCmd(), false

	case editorFinishedMsg:
		defer os.Remove(msg.tmpPath)
		if msg.err != nil {
			m.statusErr = fmt.Sprintf("Impossible d'ouvrir l'éditeur : %v", msg.err)
			return nil, false
		}
		data, err := os.ReadFile(msg.tmpPath)
		if err == nil && string(data) != msg.orig {
			m.editContent = string(data)
			m.wasEdited = true
			m.statusNote = "Version modifiée prise en compte. Validez avec [V]."
		}
		return nil, false

	case tea.MouseMsg:
		if m.mode == cfProposalView && m.vpReady {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return cmd, false
		}
		if (m.mode == cfFileList || m.mode == cfFileActions) && m.previewReady {
			var cmd tea.Cmd
			m.previewVP, cmd = m.previewVP.Update(msg)
			return cmd, false
		}

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *ConflictModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := msg.String()

	switch m.mode {
	case cfLoading, cfBusy:
		return nil, false

	case cfGenerating:
		if k == "esc" {
			m.cancelActiveStream()
			m.streamSeq++
			m.mode = cfFileActions
			return func() tea.Msg { return toastMsg{text: "Résolution IA annulée", isError: false} }, false
		}
		return nil, false

	case cfClean:
		if k == "enter" || k == "esc" || k == "r" || k == "q" {
			return nil, true
		}
		return nil, false

	case cfFileList:
		canFinish := m.list != nil && len(m.list.Conflicts) == 0 && m.list.Operation != "rebase"
		switch k {
		case "esc", "r", "R":
			if m.previewFocus {
				m.previewFocus = false
				return nil, false
			}
			return nil, true
		case "tab":
			m.previewFocus = !m.previewFocus
		case "up", "k":
			if m.previewFocus && m.previewReady {
				var cmd tea.Cmd
				m.previewVP, cmd = m.previewVP.Update(msg)
				return cmd, false
			}
			if m.fileCursor > 0 {
				m.fileCursor--
				m.refreshPreviewViewport()
				if m.previewReady {
					m.previewVP.GotoTop()
				}
			}
		case "down", "j":
			if m.previewFocus && m.previewReady {
				var cmd tea.Cmd
				m.previewVP, cmd = m.previewVP.Update(msg)
				return cmd, false
			}
			if m.list != nil && m.fileCursor < len(m.list.Conflicts)-1 {
				m.fileCursor++
				m.refreshPreviewViewport()
				if m.previewReady {
					m.previewVP.GotoTop()
				}
			}
		case "pgup", "pgdown":
			if m.previewReady {
				var cmd tea.Cmd
				m.previewVP, cmd = m.previewVP.Update(msg)
				return cmd, false
			}
		case "enter":
			if m.list != nil && len(m.list.Conflicts) > 0 {
				m.selectedFile = m.list.Conflicts[m.fileCursor]
				m.previewFocus = false
				m.statusNote = ""
				m.statusErr = ""
				m.actionCursor = 0
				m.refreshPreviewViewport()
				if m.previewReady {
					m.previewVP.GotoTop()
				}
				m.mode = cfFileActions
			}
		case "f", "F":
			if canFinish {
				def := strings.TrimSpace(m.list.MergeMessage)
				if def == "" {
					def = fmt.Sprintf("chore: résolution des conflits (%s)", m.list.Operation)
				}
				m.finishInput.SetValue(def)
				m.finishInput.Focus()
				m.mode = cfFinishMsgModal
			}
		case "x", "X":
			if m.list != nil {
				m.confirmKind = "abort"
				m.confirmQuestion = fmt.Sprintf("Annuler l'opération (%s) ? Toutes les résolutions en cours seront perdues.", m.list.Operation)
				m.confirmYes = false
				m.mode = cfConfirmModal
			}
		}
		return nil, false

	case cfFileActions:
		items := m.fileActionItems()
		switch k {
		case "left", "h":
			if m.actionCursor > 0 {
				m.actionCursor--
			}
		case "right", "l":
			if m.actionCursor < len(items)-1 {
				m.actionCursor++
			}
		case "tab":
			if len(items) > 0 {
				m.actionCursor = (m.actionCursor + 1) % len(items)
			}
		case "shift+tab":
			if len(items) > 0 {
				m.actionCursor = (m.actionCursor - 1 + len(items)) % len(items)
			}
		case "enter", " ":
			if len(items) > 0 {
				idx := minInt(maxInt(0, m.actionCursor), len(items)-1)
				return m.triggerFileAction(items[idx].id), false
			}
		case "esc", "r", "R":
			return m.triggerFileAction("back"), false
		case "i", "I":
			return m.triggerFileAction("ai"), false
		case "o", "O":
			return m.triggerFileAction("ours"), false
		case "t", "T":
			return m.triggerFileAction("theirs"), false
		default:
			if m.previewReady {
				var cmd tea.Cmd
				m.previewVP, cmd = m.previewVP.Update(msg)
				return cmd, false
			}
		}
		return nil, false

	case cfProposalView:
		items := m.proposalActionItems()
		switch k {
		case "left", "h":
			if m.proposalCursor > 0 {
				m.proposalCursor--
			}
		case "right", "l":
			if m.proposalCursor < len(items)-1 {
				m.proposalCursor++
			}
		case "tab":
			if len(items) > 0 {
				m.proposalCursor = (m.proposalCursor + 1) % len(items)
			}
		case "shift+tab":
			if len(items) > 0 {
				m.proposalCursor = (m.proposalCursor - 1 + len(items)) % len(items)
			}
		case "enter", " ":
			if len(items) > 0 {
				idx := minInt(maxInt(0, m.proposalCursor), len(items)-1)
				return m.triggerProposalAction(items[idx].id), false
			}
		case "esc", "r", "R":
			return m.triggerProposalAction("back"), false
		case "v", "V":
			return m.triggerProposalAction("apply"), false
		case "e", "E":
			return m.triggerProposalAction("edit"), false
		case "o", "O":
			return m.triggerProposalAction("ours"), false
		case "t", "T":
			return m.triggerProposalAction("theirs"), false
		default:
			if m.vpReady {
				var cmd tea.Cmd
				m.vp, cmd = m.vp.Update(msg)
				return cmd, false
			}
		}
		return nil, false

	case cfFinishMsgModal:
		switch k {
		case "esc":
			m.mode = cfFileList
			return nil, false
		case "enter":
			m.confirmKind = "finish"
			m.confirmQuestion = fmt.Sprintf("Créer le commit « %s » pour terminer l'opération ?", strings.TrimSpace(m.finishInput.Value()))
			m.confirmYes = false
			m.mode = cfConfirmModal
			return nil, false
		}
		var cmd tea.Cmd
		m.finishInput, cmd = m.finishInput.Update(msg)
		return cmd, false

	case cfConfirmModal:
		switch k {
		case "esc", "n", "N":
			m.mode = cfFileList
			return nil, false
		case "left", "right", "tab", "h", "l":
			m.confirmYes = !m.confirmYes
		case "o", "O", "y", "Y":
			return m.executeConfirmedAction(), false
		case "enter":
			if !m.confirmYes {
				m.mode = cfFileList
				return nil, false
			}
			return m.executeConfirmedAction(), false
		}
	}
	return nil, false
}

func (m *ConflictModel) fileActionItems() []conflictActionItem {
	var items []conflictActionItem
	if m.selectedFile.ResolutionSupported {
		items = append(items, conflictActionItem{id: "ai", label: "[I] ◆ Proposition IA"})
	}
	if m.list != nil && m.list.Operation != "rebase" {
		items = append(items,
			conflictActionItem{id: "ours", label: "[O] Ma version"},
			conflictActionItem{id: "theirs", label: "[T] Entrante"},
		)
	}
	items = append(items, conflictActionItem{id: "back", label: "[R] Retour"})
	return items
}

func (m *ConflictModel) triggerFileAction(id string) tea.Cmd {
	canSide := m.list != nil && m.list.Operation != "rebase"
	switch id {
	case "ai":
		if m.selectedFile.ResolutionSupported {
			return m.startAIResolution()
		}
	case "ours":
		if canSide {
			m.confirmKind = "ours"
			m.confirmQuestion = fmt.Sprintf("Garder votre version de %s ? Les modifications entrantes seront perdues.", m.selectedFile.Path)
			m.confirmYes = false
			m.mode = cfConfirmModal
		}
	case "theirs":
		if canSide {
			m.confirmKind = "theirs"
			m.confirmQuestion = fmt.Sprintf("Garder la version entrante de %s ? Vos modifications seront perdues.", m.selectedFile.Path)
			m.confirmYes = false
			m.mode = cfConfirmModal
		}
	case "back":
		m.mode = cfFileList
	}
	return nil
}

func (m *ConflictModel) proposalActionItems() []conflictActionItem {
	items := []conflictActionItem{
		{id: "apply", label: "[V] Appliquer"},
		{id: "edit", label: "[E] Éditeur"},
	}
	if m.list != nil && m.list.Operation != "rebase" {
		items = append(items,
			conflictActionItem{id: "ours", label: "[O] Ma version"},
			conflictActionItem{id: "theirs", label: "[T] Entrante"},
		)
	}
	items = append(items, conflictActionItem{id: "back", label: "[R] Retour"})
	return items
}

func (m *ConflictModel) triggerProposalAction(id string) tea.Cmd {
	canSide := m.list != nil && m.list.Operation != "rebase"
	switch id {
	case "apply":
		if strings.Contains(m.editContent, "<<<<<<<") || strings.Contains(m.editContent, ">>>>>>>") {
			m.statusErr = "Le contenu contient encore des marqueurs de conflit (<<<<<<< / >>>>>>>). Modifiez-le avec [E]."
			return nil
		}
		m.confirmKind = "apply"
		m.confirmQuestion = fmt.Sprintf("Écrire cette résolution dans %s et le marquer comme résolu ?", m.selectedFile.Path)
		m.confirmYes = false
		m.mode = cfConfirmModal
	case "edit":
		return m.launchExternalEditor()
	case "ours":
		if canSide {
			m.confirmKind = "ours"
			m.confirmQuestion = fmt.Sprintf("Garder votre version de %s ?", m.selectedFile.Path)
			m.confirmYes = false
			m.mode = cfConfirmModal
		}
	case "theirs":
		if canSide {
			m.confirmKind = "theirs"
			m.confirmQuestion = fmt.Sprintf("Garder la version entrante de %s ?", m.selectedFile.Path)
			m.confirmYes = false
			m.mode = cfConfirmModal
		}
	case "back":
		m.mode = cfFileActions
	}
	return nil
}

func (m *ConflictModel) startAIResolution() tea.Cmd {
	if m.isGenBusy != nil && m.isGenBusy() {
		return func() tea.Msg {
			return generationBusyPopupMsg{detail: "Impossible de lancer une résolution IA de conflit tant qu'une génération IA est déjà en cours."}
		}
	}
	m.cancelActiveStream()
	m.streamSeq++
	seq := m.streamSeq
	sub := core.NewStreamSub[models.GenerationProgress](context.Background(), seq, 64)
	m.activeStream = sub

	m.mode = cfGenerating
	m.genStartTime = time.Now()
	m.liveProg = models.GenerationProgress{Phase: "context"}
	m.throughput.Clear()
	filePath := m.selectedFile.Path

	streamCmd := sub.Start(func(ctx context.Context, emit func(models.GenerationProgress)) tea.Msg {
		prop, err := m.client.ResolveConflictWithProgress(filePath, func(p models.GenerationProgress) {
			if ctx.Err() == nil {
				emit(p)
			}
		})
		return conflictResolvedMsg{streamID: seq, proposal: prop, err: err}
	})
	return tea.Batch(streamCmd, animTickCmd())
}

func (m *ConflictModel) launchExternalEditor() tea.Cmd {
	tmp, err := os.CreateTemp("", "gitelligence-conflict-*"+filepath.Ext(m.selectedFile.Path))
	if err != nil {
		m.statusErr = err.Error()
		return nil
	}
	tmpPath := tmp.Name()
	_, _ = tmp.WriteString(m.editContent)
	_ = tmp.Close()

	command := views.EditorCommand()
	c := exec.Command(command[0], append(command[1:], tmpPath)...)
	orig := m.editContent
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{tmpPath: tmpPath, orig: orig, err: err}
	})
}

func (m *ConflictModel) executeConfirmedAction() tea.Cmd {
	kind := m.confirmKind
	m.mode = cfBusy
	switch kind {
	case "apply":
		p, content := m.selectedFile.Path, m.editContent
		return func() tea.Msg {
			res, err := m.client.ApplyConflict(p, content)
			return conflictActionDoneMsg{action: "apply", res: res, err: err}
		}
	case "ours", "theirs":
		p := m.selectedFile.Path
		return func() tea.Msg {
			res, err := m.client.TakeSide(p, kind)
			return conflictActionDoneMsg{action: "side", res: res, err: err}
		}
	case "finish":
		msg := strings.TrimSpace(m.finishInput.Value())
		return func() tea.Msg {
			res, err := m.client.ApplyCommit(msg)
			return conflictActionDoneMsg{action: "finish", res: res, err: err}
		}
	case "abort":
		return func() tea.Msg {
			res, err := m.client.AbortOperation()
			return conflictActionDoneMsg{action: "abort", res: res, err: err}
		}
	}
	return nil
}

func (m *ConflictModel) View() string {
	st := m.styles
	w := maxInt(56, m.width)
	h := maxInt(14, m.height)

	header := st.Warning.Render("⇄  Résolution des Conflits Git") + "   " + st.Muted.Render("Merge · Rebase · Cherry-Pick")

	switch m.mode {
	case cfLoading:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Analyse des conflits en cours..."))
	case cfBusy:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Application de la résolution Git..."))
	case cfClean:
		lines := []string{st.Success.Render("✓ Aucun conflit Git en cours."), ""}
		if m.statusNote != "" {
			lines = append(lines, st.Primary.Render(m.statusNote), "")
		}
		if m.statusErr != "" {
			lines = append(lines, st.Danger.Render(m.statusErr), "")
		}
		lines = append(lines, st.ButtonActive.Render("[Entrée / Esc] Retour"))
		return lipgloss.JoinVertical(lipgloss.Left, header, "", st.Card.Width(minInt(w-4, 70)).Padding(1, 2).Render(strings.Join(lines, "\n")))
	}

	var base string
	if w < 100 {
		paneW := maxInt(44, w-2)
		paneH := maxInt(8, h-5)
		if m.mode == cfFileList && !m.previewFocus {
			pane := st.PaneFocused.Width(paneW).Height(paneH).Render(m.renderFileListPane(paneW - 4))
			base = lipgloss.JoinVertical(lipgloss.Left, header, "", pane)
		} else {
			pane := st.PaneFocused.Width(paneW).Height(paneH).Render(m.renderDetailPane(paneW - 4))
			base = lipgloss.JoinVertical(lipgloss.Left, header, "", pane)
		}
	} else {
		leftW := m.leftPaneWidth()
		rightW := m.rightPaneWidth()
		paneH := maxInt(10, h-5)

		leftStyle, rightStyle := st.Pane, st.PaneFocused
		if m.mode == cfFileList && !m.previewFocus {
			leftStyle, rightStyle = st.PaneFocused, st.Pane
		}

		leftPane := leftStyle.Width(leftW).Height(paneH).Render(m.renderFileListPane(leftW - 4))
		rightPane := rightStyle.Width(rightW).Height(paneH).Render(m.renderDetailPane(rightW - 4))
		base = lipgloss.JoinVertical(lipgloss.Left, header, "", lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane))
	}

	switch m.mode {
	case cfFinishMsgModal:
		modal := st.Modal.Width(minInt(w-6, 70)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Finaliser l'opération Git"),
			st.Muted.Render("Message du commit de clôture :"),
			"",
			m.finishInput.View(),
			"",
			st.Muted.Render("Entrée : continuer  ·  Esc : annuler"),
		))
		return components.CompositeOverlay(base, modal, w, h)

	case cfConfirmModal:
		yesBtn, noBtn := st.Button.Render("[O] Oui, confirmer"), st.ButtonActive.Render("[N] Non")
		if m.confirmYes {
			yesBtn, noBtn = st.ButtonDanger.Render("[O] Oui, confirmer"), st.Button.Render("[N] Non")
		}
		modal := st.ModalDanger.Width(minInt(w-6, 70)).Render(lipgloss.JoinVertical(lipgloss.Left,
			st.Warning.Render("⚠ Confirmation de sécurité"),
			"",
			st.Primary.Width(minInt(w-12, 62)).Render(m.confirmQuestion),
			"",
			lipgloss.JoinHorizontal(lipgloss.Center, yesBtn, "  ", noBtn),
		))
		return components.CompositeOverlay(base, modal, w, h)
	}

	return base
}

func (m *ConflictModel) renderFileListPane(innerW int) string {
	st := m.styles
	op := "OPÉRATION"
	if m.list != nil && m.list.Operation != "" {
		op = strings.ToUpper(m.list.Operation)
	}

	lines := []string{
		st.Pill(op, st.Theme.Warning) + "  " + st.Heading.Render(fmt.Sprintf("%d fichier(s)", len(m.list.Conflicts))),
		st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
	}
	if m.statusNote != "" {
		lines = append(lines, st.Success.Render("✓ "+ansi.Truncate(m.statusNote, innerW-4, "…")))
	}
	if m.statusErr != "" {
		lines = append(lines, st.Danger.Render("✗ "+ansi.Truncate(m.statusErr, innerW-4, "…")))
	}

	if m.list != nil && len(m.list.Conflicts) > 0 {
		maxRows := maxInt(4, m.height-13)
		start := 0
		if m.fileCursor >= maxRows {
			start = m.fileCursor - maxRows + 1
		}
		end := minInt(len(m.list.Conflicts), start+maxRows)

		for i := start; i < end; i++ {
			f := m.list.Conflicts[i]
			selected := i == m.fileCursor
			cur := "  "
			nameStyle := st.Secondary
			if selected {
				cur = st.Accent.Render("▎ ")
				nameStyle = st.Heading
			}
			badge := lipgloss.NewStyle().Bold(true).Foreground(st.Theme.Warning).Render("!")
			if f.IsBinary {
				badge = lipgloss.NewStyle().Bold(true).Foreground(st.Theme.Info).Render("B")
			}
			tag := st.Pill(fmt.Sprintf("%d sect.", f.SectionCount), st.Theme.AccentSecondary)
			if !f.ResolutionSupported {
				tag = st.Pill("MANUEL", st.Theme.Warning)
			}
			avail := maxInt(10, innerW-lipgloss.Width(cur)-lipgloss.Width(badge)-lipgloss.Width(tag)-4)
			name := ansi.Truncate(f.Path, avail, "…")
			lines = append(lines, fmt.Sprintf("%s%s %s  %s", cur, badge, nameStyle.Render(name), tag))
		}
		if len(m.list.Conflicts) > maxRows {
			lines = append(lines, st.Muted.Render(fmt.Sprintf("  %d–%d / %d fichier(s)", start+1, end, len(m.list.Conflicts))))
		}
	} else {
		lines = append(lines, st.Success.Render("Tous les fichiers sont résolus."))
	}

	var acts []string
	if m.list != nil && len(m.list.Conflicts) == 0 && m.list.Operation != "rebase" {
		acts = append(acts, st.ButtonOK.Render("[F] Finaliser"))
	}
	acts = append(acts, st.ButtonDanger.Render("[X] Annuler op."), st.Button.Render("[R] Retour"))
	lines = append(lines, "", ansi.Truncate(strings.Join(acts, " "), maxInt(16, innerW), "…"))
	lines = append(lines, st.Muted.Render(ansi.Truncate("↑/↓ fichier  ·  Tab aperçu  ·  Entrée résoudre", maxInt(16, innerW), "…")))
	return strings.Join(lines, "\n")
}

func (m *ConflictModel) renderDetailPane(innerW int) string {
	st := m.styles
	switch m.mode {
	case cfFileList:
		if m.list == nil || len(m.list.Conflicts) == 0 {
			return st.Success.Render("✓ Prêt à finaliser l'opération avec [F].")
		}
		f := m.list.Conflicts[m.fileCursor]
		focusBadge := st.Muted.Render("Focus : Fichiers")
		if m.previewFocus {
			focusBadge = st.Accent.Render("Focus : Aperçu")
		}
		meta := ansi.Truncate(
			st.Title.Render("◆ "+f.Path)+"  "+
				st.Pill(f.ConflictType, st.Theme.Warning)+"  "+
				focusBadge+"  "+
				st.Muted.Render(fmt.Sprintf("%3.f%%", m.previewVP.ScrollPercent()*100)),
			maxInt(20, innerW), "…",
		)
		return lipgloss.JoinVertical(lipgloss.Left,
			meta,
			st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
			m.previewVP.View(),
			"",
			st.Muted.Render(ansi.Truncate("Entrée : résoudre ce fichier  ·  Tab : focus  ·  ↑/↓ / PgUp/PgDn : défiler", maxInt(20, innerW), "…")),
		)

	case cfFileActions:
		var btns []string
		if !m.selectedFile.ResolutionSupported {
			btns = append(btns, st.Muted.Render("[I] IA indisponible"))
		}
		items := m.fileActionItems()
		cursor := minInt(maxInt(0, m.actionCursor), maxInt(0, len(items)-1))
		for i, item := range items {
			if i == cursor {
				btns = append(btns, st.ButtonActive.Render(item.label))
			} else {
				btns = append(btns, st.Button.Render(item.label))
			}
		}
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ "+m.selectedFile.Path)+"  "+
				st.Muted.Render(fmt.Sprintf("%s  ·  %d section(s)  ·  %3.f%%", m.selectedFile.ConflictType, m.selectedFile.SectionCount, m.previewVP.ScrollPercent()*100)),
			strings.Join(btns, " "),
			st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
			m.previewVP.View(),
		)

	case cfGenerating:
		return components.RenderTelemetryPanel(
			"Résolution IA : "+m.selectedFile.Path,
			m.liveProg,
			time.Since(m.genStartTime),
			m.throughput,
			m.animTick,
			innerW,
			st,
		)

	case cfProposalView:
		var btns []string
		items := m.proposalActionItems()
		cursor := minInt(maxInt(0, m.proposalCursor), maxInt(0, len(items)-1))
		for i, item := range items {
			switch {
			case i == cursor && item.id == "apply":
				btns = append(btns, st.ButtonOK.Render(item.label))
			case i == cursor:
				btns = append(btns, st.ButtonActive.Render(item.label))
			default:
				btns = append(btns, st.Button.Render(item.label))
			}
		}
		editedTag := ""
		if m.wasEdited {
			editedTag = "  " + st.Pill("ÉDITÉ MANUELLEMENT", st.Theme.Gold)
		}
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Résolution : "+m.selectedFile.Path)+editedTag+"  "+st.Muted.Render(fmt.Sprintf("%3.f%%", m.vp.ScrollPercent()*100)),
			m.vp.View(),
			"",
			strings.Join(btns, " "),
		)
	}
	return ""
}
