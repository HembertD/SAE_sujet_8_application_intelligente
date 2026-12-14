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
	"github.com/charmbracelet/x/ansi"
)

type rnSubMode int

const (
	rnLoadingCommits rnSubMode = iota
	rnPickStart
	rnPickEnd
	rnGenerating
	rnViewer
	rnDone
)

// ReleaseNotesModel gère le studio [2] Release Notes en split-pane :
// explorateur de commits avec recherche floue (core.FuzzyMatch) à gauche,
// télémétrie streaming annulable (Esc) et lecteur Markdown typographique à droite.
type ReleaseNotesModel struct {
	client bridge.BackendClient
	styles theme.Styles
	width  int
	height int

	mode         rnSubMode
	spin         spinner.Model
	animTick     int
	genStartTime time.Time
	liveProg     models.GenerationProgress
	throughput   *core.RingBuffer[float64]
	streamSeq    uint64
	activeStream *core.StreamSub[models.GenerationProgress]

	commits     []models.CommitItem
	cursor      int
	search      textinput.Model
	searchFocus bool
	startCommit models.CommitItem
	endCommit   models.CommitItem

	notes     *models.ReleaseNotesResponse
	vp        viewport.Model
	vpReady   bool
	isError   bool
	errMsg    string
	doneMsg   string
	doneErr   string
	actionIdx int // 0:S, 1:R

	// Garde globale empêchant de lancer une génération concurrente
	isGenBusy func() bool
}

func newReleaseNotesModel(client bridge.BackendClient, st theme.Styles) ReleaseNotesModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.AccentAlt

	si := textinput.New()
	si.Placeholder = "Filtrer (SHA, tag, message, auteur)..."
	si.CharLimit = 80
	si.Width = 40
	si.Prompt = "/ "

	return ReleaseNotesModel{
		client:     client,
		styles:     st,
		spin:       sp,
		throughput: core.NewRingBuffer[float64](24),
		search:     si,
	}
}

// SetClient met à jour le client backend utilisé par le studio (ex: changement de dépôt).
func (m *ReleaseNotesModel) SetClient(client bridge.BackendClient) {
	m.cancelActiveStream()
	m.client = client
	m.commits = nil
	m.notes = nil
}

// SetStyles met à jour le thème du studio Release Notes.
func (m *ReleaseNotesModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = st.AccentAlt
	m.refreshMarkdownViewport()
}

func (m *ReleaseNotesModel) leftPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return minInt(50, maxInt(36, (m.width*42)/100))
}

func (m *ReleaseNotesModel) rightPaneWidth() int {
	if m.width < 100 {
		return maxInt(44, m.width-2)
	}
	return maxInt(44, m.width-m.leftPaneWidth()-5)
}

func (m *ReleaseNotesModel) SetSize(w, h int) {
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
	if m.notes != nil && m.notes.Markdown != "" {
		m.refreshMarkdownViewport()
	}
}

func (m *ReleaseNotesModel) Start() tea.Cmd {
	m.cancelActiveStream()
	m.mode = rnLoadingCommits
	m.commits = nil
	m.cursor = 0
	m.search.SetValue("")
	m.search.Blur()
	m.searchFocus = false
	m.notes = nil
	m.isError = false
	m.errMsg = ""
	m.doneMsg = ""
	m.doneErr = ""
	m.actionIdx = 0

	return tea.Batch(m.spin.Tick, func() tea.Msg {
		resp, err := m.client.GetRecentCommits(0)
		return commitsLoadedMsg{resp: resp, err: err}
	})
}

// SetGenerationBusyCheck injecte un prédicat indiquant si une génération IA est déjà active.
func (m *ReleaseNotesModel) SetGenerationBusyCheck(fn func() bool) {
	m.isGenBusy = fn
}

// IsGenerating indique si une génération IA de release notes est en cours.
func (m *ReleaseNotesModel) IsGenerating() bool {
	return m.mode == rnGenerating
}

// HasActiveSession indique si le studio possède une génération en cours ou un résultat prêt.
func (m *ReleaseNotesModel) HasActiveSession() bool {
	return m.mode == rnGenerating || (m.mode == rnViewer && m.notes != nil)
}

func (m *ReleaseNotesModel) IsBlockingModal() bool {
	return m.searchFocus || m.mode == rnLoadingCommits
}

func (m *ReleaseNotesModel) visibleCommits() []models.CommitItem {
	q := strings.TrimSpace(m.search.Value())
	if q == "" {
		return m.commits
	}
	scored := core.FuzzyMatch(q, m.commits, func(c models.CommitItem) string {
		return c.Tag + " " + c.Sha + " " + c.Message + " " + c.Author
	})
	out := make([]models.CommitItem, len(scored))
	for i, s := range scored {
		out[i] = s.Item
	}
	return out
}

func (m *ReleaseNotesModel) refreshMarkdownViewport() {
	if !m.vpReady || m.notes == nil {
		return
	}
	rendered := components.RenderMarkdown(m.notes.Markdown, maxInt(36, m.vp.Width-2), m.styles)
	m.vp.SetContent(rendered)
}

func (m *ReleaseNotesModel) cancelActiveStream() {
	if m.activeStream != nil {
		m.activeStream.Cancel()
		m.activeStream = nil
		cancelBackendGeneration(m.client)
	}
}

func (m *ReleaseNotesModel) startGeneration() tea.Cmd {
	if m.isGenBusy != nil && m.isGenBusy() {
		return func() tea.Msg {
			return generationBusyPopupMsg{detail: "Impossible de générer des Release Notes tant qu'une génération IA est déjà en cours."}
		}
	}
	m.cancelActiveStream()
	m.streamSeq++
	seq := m.streamSeq
	sub := core.NewStreamSub[models.GenerationProgress](context.Background(), seq, 64)
	m.activeStream = sub

	m.mode = rnGenerating
	m.genStartTime = time.Now()
	m.liveProg = models.GenerationProgress{Phase: "context"}
	m.throughput.Clear()

	fromRef, toRef := m.startCommit.Sha, m.endCommit.Sha
	streamCmd := sub.Start(func(ctx context.Context, emit func(models.GenerationProgress)) tea.Msg {
		resp, err := m.client.GetReleaseNotesWithProgress(fromRef, toRef, func(p models.GenerationProgress) {
			if ctx.Err() == nil {
				emit(p)
			}
		})
		return releaseNotesGeneratedMsg{streamID: seq, resp: resp, err: err}
	})
	return tea.Batch(streamCmd, animTickCmd())
}

func (m *ReleaseNotesModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd, false

	case animTickMsg:
		if m.mode == rnGenerating {
			m.animTick++
			return animTickCmd(), false
		}
		return nil, false

	case core.StreamEvent[models.GenerationProgress]:
		if m.activeStream == nil || msg.StreamID != m.activeStream.ID() || m.mode != rnGenerating {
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

	case commitsLoadedMsg:
		if msg.err != nil || msg.resp == nil || !msg.resp.Success || len(msg.resp.Commits) == 0 {
			m.mode = rnDone
			m.doneErr = "Aucun commit trouvé dans ce dépôt Git."
			if msg.err != nil {
				m.doneErr = msg.err.Error()
			} else if msg.resp != nil && msg.resp.Error != "" {
				m.doneErr = msg.resp.Error
			}
			return nil, false
		}
		m.commits = msg.resp.Commits
		m.cursor = 0
		m.mode = rnPickStart
		return nil, false

	case releaseNotesGeneratedMsg:
		if msg.streamID != m.streamSeq {
			return nil, false
		}
		m.activeStream = nil
		if isGenerationCanceledErr(msg.err) {
			m.errMsg = ""
			m.isError = false
			m.mode = rnPickEnd
			return nil, false
		}
		m.notes = msg.resp
		m.isError = (msg.err != nil) || (msg.resp != nil && (!msg.resp.Success || msg.resp.Markdown == ""))
		if m.isError {
			m.errMsg = "délai d'attente dépassé (timeout) ou aucune réponse du serveur LLM"
			if msg.err != nil {
				m.errMsg = msg.err.Error()
			} else if msg.resp != nil && msg.resp.Error != "" {
				m.errMsg = msg.resp.Error
			}
			m.actionIdx = 1
			ui.NotifyError("Échec de la génération des release notes : " + m.errMsg)
		} else {
			m.actionIdx = 0
			m.refreshMarkdownViewport()
			m.vp.GotoTop()
			ui.NotifySuccess("Release notes générées avec succès !")
		}
		m.mode = rnViewer
		return nil, false

	case markdownSavedMsg:
		m.mode = rnDone
		if msg.err != nil {
			m.doneErr = fmt.Sprintf("Erreur lors de l'enregistrement de %s : %v", msg.path, msg.err)
		} else {
			m.doneMsg = fmt.Sprintf("Release notes enregistrées dans %s !", msg.path)
		}
		return nil, false

	case tea.MouseMsg:
		if m.mode == rnViewer && m.vpReady {
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return cmd, false
		}

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *ReleaseNotesModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := msg.String()

	switch m.mode {
	case rnLoadingCommits:
		return nil, false

	case rnGenerating:
		if k == "esc" {
			m.cancelActiveStream()
			m.streamSeq++
			m.mode = rnPickEnd
			return func() tea.Msg { return toastMsg{text: "Génération annulée", isError: false} }, false
		}
		return nil, false

	case rnDone:
		if k == "enter" || k == "esc" || k == "r" || k == "q" {
			return nil, true
		}
		return nil, false

	case rnPickStart, rnPickEnd:
		if m.searchFocus {
			switch k {
			case "esc":
				m.searchFocus = false
				m.search.Blur()
				m.search.SetValue("")
				m.cursor = 0
				return nil, false
			case "enter":
				m.searchFocus = false
				m.search.Blur()
				return nil, false
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.cursor = 0
			return cmd, false
		}

		vis := m.visibleCommits()
		switch k {
		case "esc", "q":
			if m.search.Value() != "" {
				m.search.SetValue("")
				m.cursor = 0
				return nil, false
			}
			if m.mode == rnPickEnd {
				m.mode = rnPickStart
				return nil, false
			}
			return nil, true
		case "/":
			m.searchFocus = true
			m.search.Focus()
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(vis)-1 {
				m.cursor++
			}
		case "pgup":
			m.cursor = maxInt(0, m.cursor-8)
		case "pgdown":
			m.cursor = minInt(maxInt(0, len(vis)-1), m.cursor+8)
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			m.cursor = maxInt(0, len(vis)-1)
		case "enter":
			if len(vis) == 0 {
				return nil, false
			}
			if m.mode == rnPickStart {
				m.startCommit = vis[m.cursor]
				m.search.SetValue("")
				m.cursor = 0
				m.mode = rnPickEnd
				return nil, false
			}
			m.endCommit = vis[m.cursor]
			return m.startGeneration(), false
		}
		return nil, false

	case rnViewer:
		switch k {
		case "s", "S":
			if !m.isError && m.notes != nil {
				outPath := views.ReleaseNotesFilePath(m.startCommit, m.endCommit)
				content := m.notes.Markdown
				return func() tea.Msg {
					err := m.client.SaveMarkdownFile(outPath, content)
					return markdownSavedMsg{path: outPath, err: err}
				}, false
			}
		case "r", "R", "esc":
			return nil, true
		case "left", "h", "right", "l", "tab":
			if !m.isError {
				m.actionIdx = 1 - m.actionIdx
			}
		case "enter":
			if m.actionIdx == 0 && !m.isError && m.notes != nil {
				outPath := views.ReleaseNotesFilePath(m.startCommit, m.endCommit)
				content := m.notes.Markdown
				return func() tea.Msg {
					err := m.client.SaveMarkdownFile(outPath, content)
					return markdownSavedMsg{path: outPath, err: err}
				}, false
			}
			return nil, true
		default:
			if m.vpReady {
				var cmd tea.Cmd
				m.vp, cmd = m.vp.Update(msg)
				return cmd, false
			}
		}
	}
	return nil, false
}

func (m *ReleaseNotesModel) View() string {
	st := m.styles
	w := maxInt(56, m.width)
	h := maxInt(14, m.height)

	header := st.AccentAlt.Render("◇  Release Notes Studio") + "   " + st.Muted.Render("Explorateur Flou & Rendu Markdown")

	switch m.mode {
	case rnLoadingCommits:
		return lipgloss.JoinVertical(lipgloss.Left, header, "", m.spin.View()+" "+st.Secondary.Render("Chargement de l'historique des commits..."))

	case rnDone:
		box := st.Modal
		body := ""
		if m.doneErr != "" {
			box = st.ModalDanger
			body = lipgloss.JoinVertical(lipgloss.Left,
				st.Danger.Render("✗ Impossible de continuer"),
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

	leftFocused := m.mode == rnPickStart || m.mode == rnPickEnd
	if w < 100 {
		paneW := maxInt(44, w-2)
		paneH := maxInt(8, h-5)
		if leftFocused {
			pane := st.PaneFocused.Width(paneW).Height(paneH).Render(m.renderTimelinePane(paneW - 4))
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

	leftPane := leftStyle.Width(leftW).Height(paneH).Render(m.renderTimelinePane(leftW - 4))
	rightPane := rightStyle.Width(rightW).Height(paneH).Render(m.renderPreviewPane(rightW - 4))

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane),
	)
}

func (m *ReleaseNotesModel) renderTimelinePane(innerW int) string {
	st := m.styles
	stepTitle := "Étape 1/2 — Choisissez le commit de DÉPART"
	if m.mode == rnPickEnd {
		stepTitle = fmt.Sprintf("Étape 2/2 — Choisissez le commit d'ARRIVÉE (depuis %s)", shortRef(m.startCommit))
	} else if m.mode == rnGenerating || m.mode == rnViewer {
		stepTitle = fmt.Sprintf("Intervalle : %s  ›  %s", shortRef(m.startCommit), shortRef(m.endCommit))
	}

	searchView := st.Muted.Render("Tapez [/] pour filtrer les commits")
	if m.searchFocus || m.search.Value() != "" {
		searchView = m.search.View()
	}

	vis := m.visibleCommits()
	var rows []string
	maxRows := maxInt(4, m.height-12)
	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := minInt(len(vis), start+maxRows)

	for i := start; i < end; i++ {
		c := vis[i]
		isCur := i == m.cursor && (m.mode == rnPickStart || m.mode == rnPickEnd)
		prefix := "  "
		if isCur {
			prefix = st.Accent.Render("▎ ")
		}

		sha := c.Sha
		if len(sha) > 7 {
			sha = sha[:7]
		}
		tagBadge := ""
		if c.Tag != "" {
			tagBadge = " " + st.Pill(c.Tag, st.Theme.Gold)
		}
		marker := ""
		if m.mode != rnPickStart && c.Sha == m.startCommit.Sha {
			marker = " " + st.Pill("DÉPART", st.Theme.Success)
		}

		msg := ansi.Truncate(c.Message, maxInt(12, innerW-22), "…")
		line := fmt.Sprintf("%s%s%s %s%s", prefix, st.AccentAlt.Render(sha), tagBadge, st.Secondary.Render(msg), marker)
		if isCur {
			line = fmt.Sprintf("%s%s%s %s%s", prefix, st.Accent.Render(sha), tagBadge, st.Heading.Render(msg), marker)
		}
		rows = append(rows, line)
	}
	if len(vis) == 0 {
		rows = append(rows, st.Muted.Render("  Aucun commit ne correspond au filtre."))
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		st.Title.Render(stepTitle),
		st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
		searchView,
		"",
		strings.Join(rows, "\n"),
		"",
		st.Muted.Render("↑/↓ naviguer  ·  / recherche floue  ·  Entrée choisir"),
	)
}

func (m *ReleaseNotesModel) renderPreviewPane(innerW int) string {
	st := m.styles
	switch m.mode {
	case rnPickStart, rnPickEnd:
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Heading.Render("Aperçu de la Synthèse"),
			st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
			"",
			st.Secondary.Width(innerW).Render("Sélectionnez les deux bornes dans la timeline à gauche."),
			"",
			st.KVRow("Départ", renderCommitRef(m.startCommit, st), 10),
			st.KVRow("Arrivée", renderCommitRef(m.endCommit, st), 10),
		)

	case rnGenerating:
		return components.RenderTelemetryPanel(
			"Synthèse des Release Notes",
			m.liveProg,
			time.Since(m.genStartTime),
			m.throughput,
			m.animTick,
			innerW,
			st,
		)

	case rnViewer:
		if m.isError {
			return lipgloss.JoinVertical(lipgloss.Left,
				st.Danger.Render("✗ Échec de génération"),
				"",
				st.Primary.Width(innerW).Render(m.errMsg),
				"",
				st.ButtonActive.Render("[R / Entrée] Retour"),
			)
		}
		saveBtn, backBtn := st.Button.Render("[S] Enregistrer .md"), st.Button.Render("[R] Retour")
		if m.actionIdx == 0 {
			saveBtn = st.ButtonOK.Render("[S] Enregistrer .md")
		} else {
			backBtn = st.ButtonActive.Render("[R] Retour")
		}
		info := st.Muted.Render(fmt.Sprintf("%d commit(s) analysé(s)  ·  Défilement %3.f%%", m.notes.CommitCount, m.vp.ScrollPercent()*100))
		return lipgloss.JoinVertical(lipgloss.Left,
			st.Title.Render("◆ Changelog généré")+"   "+info,
			st.Muted.Render(strings.Repeat("─", maxInt(16, innerW))),
			m.vp.View(),
			"",
			lipgloss.JoinHorizontal(lipgloss.Center, saveBtn, "  ", backBtn),
		)
	}
	return ""
}

func shortRef(c models.CommitItem) string {
	if c.Tag != "" {
		return c.Tag
	}
	if len(c.Sha) > 7 {
		return c.Sha[:7]
	}
	return c.Sha
}

func renderCommitRef(c models.CommitItem, st theme.Styles) string {
	if c.Sha == "" {
		return st.Muted.Render("non sélectionné")
	}
	return st.AccentAlt.Render(shortRef(c)) + "  " + st.Secondary.Render(ansi.Truncate(c.Message, 32, "…"))
}
