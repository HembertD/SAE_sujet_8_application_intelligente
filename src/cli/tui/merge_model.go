package tui

import (
	"fmt"
	"strings"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui/theme"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type mergeStep int

const (
	mergeStepLoadingBranches mergeStep = iota
	mergeStepSelectBranch
	mergeStepAnalyzing
	mergeStepStrategy
	mergeStepConfirm
	mergeStepRunning
	mergeStepDone
	mergeStepConflicts
	mergeStepError
)

type branchOption struct {
	name     string
	isRemote bool
}

type strategyOption struct {
	id    string
	label string
	desc  string
}

var integrationStrategies = []strategyOption{
	{
		id:    "merge",
		label: "Merge",
		desc:  "Fusion standard (fast-forward si possible, sinon commit de merge).",
	},
	{
		id:    "merge-no-ff",
		label: "Merge --no-ff",
		desc:  "Crée toujours un commit de merge pour conserver la trace de la branche.",
	},
	{
		id:    "rebase",
		label: "Rebase",
		desc:  "Réapplique vos commits au-dessus de la cible pour un historique linéaire.",
	},
}

// MergeModel gère le studio TUI d'intégration de branches (merge / rebase, #137).
type MergeModel struct {
	client bridge.BackendClient
	styles theme.Styles
	width  int
	height int

	step       mergeStep
	spin       spinner.Model
	status     *models.RepoStatus
	repoPath   string
	errMessage string

	branches       []branchOption
	currentBranch  string
	branchCursor   int
	selectedTarget string

	analysis       *models.IntegrationAnalysis
	strategyCursor int
	selectedStrat  string

	result        *models.IntegrationResult
	activeSession bool
	aborting      bool

	diagnosis  mergeDiagnosis
	fixCursor  int
	fixingBusy bool
	scrollY    int
}

func newMergeModel(client bridge.BackendClient, st theme.Styles) MergeModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(st.Theme.AccentPrimary)
	return MergeModel{
		client: client,
		styles: st,
		spin:   sp,
	}
}

func (m *MergeModel) SetStyles(st theme.Styles) {
	m.styles = st
	m.spin.Style = lipgloss.NewStyle().Foreground(st.Theme.AccentPrimary)
}

func (m *MergeModel) SetSize(w, h int) {
	m.width = w
	m.height = h
}

func (m *MergeModel) SetClient(c bridge.BackendClient) {
	m.client = c
}

func (m *MergeModel) HasActiveSession() bool {
	return m.activeSession
}

func (m *MergeModel) IsBlockingModal() bool {
	return m.step == mergeStepConfirm
}

// Start initialise le flux d'intégration de branches.
func (m *MergeModel) Start(status *models.RepoStatus) tea.Cmd {
	m.status = status
	if status != nil {
		m.repoPath = status.RepoPath
	}
	m.activeSession = true
	m.errMessage = ""
	m.analysis = nil
	m.result = nil
	m.aborting = false
	m.branchCursor = 0
	m.strategyCursor = 0

	if status != nil && status.HasOperationInProgress() {
		m.step = mergeStepConflicts
		return nil
	}

	m.step = mergeStepLoadingBranches
	return tea.Batch(m.spin.Tick, loadBranchesCmd(m.client))
}

func loadBranchesCmd(client bridge.BackendClient) tea.Cmd {
	return func() tea.Msg {
		resp, err := client.ListBranches()
		return branchesLoadedMsg{resp: resp, err: err}
	}
}

func analyzeIntegrationCmd(client bridge.BackendClient, target string) tea.Cmd {
	return func() tea.Msg {
		analysis, err := client.AnalyzeIntegration(target)
		return integrationAnalyzedMsg{analysis: analysis, err: err}
	}
}

func runIntegrationCmd(client bridge.BackendClient, target, strategy string) tea.Cmd {
	return func() tea.Msg {
		res, err := client.Integrate(target, strategy)
		return integrationDoneMsg{res: res, err: err}
	}
}

func abortIntegrationCmd(client bridge.BackendClient) tea.Cmd {
	return func() tea.Msg {
		res, err := client.AbortOperation()
		return integrationAbortDoneMsg{res: res, err: err}
	}
}

func (m *MergeModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		if m.step == mergeStepLoadingBranches || m.step == mergeStepAnalyzing || m.step == mergeStepRunning || m.aborting || m.fixingBusy {
			var cmd tea.Cmd
			m.spin, cmd = m.spin.Update(msg)
			return cmd, false
		}
		return nil, false

	case branchesLoadedMsg:
		if m.step != mergeStepLoadingBranches {
			return nil, false
		}
		if msg.err != nil || msg.resp == nil || !msg.resp.Success {
			errTxt := "Impossible de lister les branches."
			if msg.err != nil {
				errTxt = msg.err.Error()
			} else if msg.resp != nil && msg.resp.Error != "" {
				errTxt = msg.resp.Error
			}
			m.errMessage = errTxt
			m.diagnosis = diagnoseMergeIssue(errTxt)
			m.fixCursor = 0
			m.step = mergeStepError
			return nil, false
		}
		m.branches = buildBranchOptions(msg.resp)
		m.currentBranch = msg.resp.Current
		if m.currentBranch == "" && m.status != nil {
			m.currentBranch = m.status.Branch
		}
		m.branchCursor = 0
		m.step = mergeStepSelectBranch
		return nil, false

	case integrationAnalyzedMsg:
		if m.step != mergeStepAnalyzing {
			return nil, false
		}
		if msg.err != nil || msg.analysis == nil || !msg.analysis.Success {
			errTxt := "Impossible d'analyser l'intégration."
			if msg.err != nil {
				errTxt = msg.err.Error()
			} else if msg.analysis != nil && msg.analysis.Error != "" {
				errTxt = msg.analysis.Error
			}
			m.errMessage = errTxt
			m.diagnosis = diagnoseMergeIssue(errTxt)
			m.fixCursor = 0
			m.step = mergeStepError
			return nil, false
		}
		m.analysis = msg.analysis
		m.strategyCursor = recommendedStrategyIndex(msg.analysis.Recommended)
		if len(msg.analysis.Blockers) > 0 {
			m.diagnosis = diagnoseMergeIssue(strings.Join(msg.analysis.Blockers, "\n"))
			m.fixCursor = 0
		}
		m.step = mergeStepStrategy
		return nil, false

	case integrationDoneMsg:
		if m.step != mergeStepRunning {
			return nil, false
		}
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			errTxt := "Échec de l'intégration."
			if msg.err != nil {
				errTxt = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				errTxt = msg.res.Error
			}
			m.errMessage = errTxt
			m.diagnosis = diagnoseMergeIssue(errTxt)
			m.fixCursor = 0
			m.step = mergeStepError
			return nil, false
		}
		m.result = msg.res
		if msg.res.Status == "conflicts" {
			m.step = mergeStepConflicts
		} else {
			m.step = mergeStepDone
		}
		return nil, false

	case integrationAbortDoneMsg:
		m.aborting = false
		if msg.err != nil || msg.res == nil || !msg.res.Success {
			errTxt := "Impossible d'annuler l'opération en cours."
			if msg.err != nil {
				errTxt = msg.err.Error()
			} else if msg.res != nil && msg.res.Error != "" {
				errTxt = msg.res.Error
			}
			m.errMessage = errTxt
			m.diagnosis = diagnoseMergeIssue(errTxt)
			m.fixCursor = 0
			m.step = mergeStepError
			return nil, false
		}
		m.activeSession = false
		return nil, true

	case mergeQuickFixDoneMsg:
		m.fixingBusy = false
		if msg.err != nil {
			errTxt := msg.err.Error()
			if msg.output != "" {
				errTxt = msg.output
			}
			m.errMessage = errTxt
			m.diagnosis = diagnoseMergeIssue(errTxt)
			m.fixCursor = 0
			m.step = mergeStepError
			return nil, false
		}
		if msg.action == "fetch" {
			m.step = mergeStepLoadingBranches
			return tea.Batch(m.spin.Tick, loadBranchesCmd(m.client)), false
		}
		if m.selectedTarget != "" {
			m.step = mergeStepAnalyzing
			return tea.Batch(m.spin.Tick, analyzeIntegrationCmd(m.client, m.selectedTarget)), false
		}
		return m.Start(m.status), false

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil, false
}

func (m *MergeModel) handleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	k := msg.String()

	switch k {
	case "pgup", "ctrl+u":
		m.scrollY = maxInt(0, m.scrollY-5)
		return nil, false
	case "pgdown", "ctrl+d":
		m.scrollY += 5
		return nil, false
	}

	switch m.step {
	case mergeStepSelectBranch:
		switch k {
		case "esc", "q":
			m.activeSession = false
			return nil, true
		case "up", "k":
			if m.branchCursor > 0 {
				m.branchCursor--
			}
		case "down", "j":
			if m.branchCursor < len(m.branches)-1 {
				m.branchCursor++
			}
		case "r":
			m.step = mergeStepLoadingBranches
			return tea.Batch(m.spin.Tick, loadBranchesCmd(m.client)), false
		case "enter":
			if len(m.branches) == 0 {
				return nil, false
			}
			m.selectedTarget = m.branches[m.branchCursor].name
			m.step = mergeStepAnalyzing
			return tea.Batch(m.spin.Tick, analyzeIntegrationCmd(m.client, m.selectedTarget)), false
		}

	case mergeStepStrategy:
		if m.analysis != nil && len(m.analysis.Blockers) > 0 && len(m.diagnosis.actions) > 0 {
			switch k {
			case "esc", "b":
				m.step = mergeStepSelectBranch
				return nil, false
			case "q":
				m.activeSession = false
				return nil, true
			case "up", "k":
				if m.fixCursor > 0 {
					m.fixCursor--
				}
				return nil, false
			case "down", "j":
				if m.fixCursor < len(m.diagnosis.actions)-1 {
					m.fixCursor++
				}
				return nil, false
			case "enter":
				return m.executeFixAction(m.diagnosis.actions[m.fixCursor].id), false
			}
		}
		switch k {
		case "esc", "b":
			m.step = mergeStepSelectBranch
			return nil, false
		case "q":
			m.activeSession = false
			return nil, true
		case "up", "k":
			if m.strategyCursor > 0 {
				m.strategyCursor--
			}
		case "down", "j":
			if m.strategyCursor < len(integrationStrategies)-1 {
				m.strategyCursor++
			}
		case "enter":
			if m.analysis == nil || len(m.analysis.Blockers) > 0 || m.analysis.Behind == 0 {
				m.step = mergeStepSelectBranch
				return nil, false
			}
			m.selectedStrat = integrationStrategies[m.strategyCursor].id
			m.step = mergeStepConfirm
			return nil, false
		}

	case mergeStepConfirm:
		switch k {
		case "y", "o", "enter":
			m.step = mergeStepRunning
			return tea.Batch(m.spin.Tick, runIntegrationCmd(m.client, m.selectedTarget, m.selectedStrat)), false
		case "n", "esc":
			m.step = mergeStepStrategy
			return nil, false
		}

	case mergeStepConflicts:
		if m.aborting {
			return nil, false
		}
		switch k {
		case "c", "enter":
			m.activeSession = false
			return func() tea.Msg { return openConflictsFromMergeMsg{} }, false
		case "a":
			m.aborting = true
			return tea.Batch(m.spin.Tick, abortIntegrationCmd(m.client)), false
		case "esc", "q":
			m.activeSession = false
			return nil, true
		}

	case mergeStepDone:
		switch k {
		case "enter", "esc", "q":
			m.activeSession = false
			return nil, true
		case "r":
			return m.Start(m.status), false
		}

	case mergeStepError:
		if m.fixingBusy {
			return nil, false
		}
		if len(m.diagnosis.actions) > 0 {
			switch k {
			case "up", "k":
				if m.fixCursor > 0 {
					m.fixCursor--
				}
				return nil, false
			case "down", "j":
				if m.fixCursor < len(m.diagnosis.actions)-1 {
					m.fixCursor++
				}
				return nil, false
			case "enter":
				return m.executeFixAction(m.diagnosis.actions[m.fixCursor].id), false
			}
		}
		switch k {
		case "enter", "esc", "q":
			m.activeSession = false
			return nil, true
		case "r":
			return m.Start(m.status), false
		}
	}

	return nil, false
}

func buildBranchOptions(resp *models.BranchListResponse) []branchOption {
	var out []branchOption
	seen := make(map[string]bool)
	for _, b := range resp.Local {
		if b == "" || b == resp.Current || seen[b] {
			continue
		}
		seen[b] = true
		out = append(out, branchOption{name: b, isRemote: false})
	}
	for _, b := range resp.Remote {
		if b == "" || b == resp.Current || seen[b] {
			continue
		}
		seen[b] = true
		out = append(out, branchOption{name: b, isRemote: true})
	}
	return out
}

func recommendedStrategyIndex(rec string) int {
	for i, s := range integrationStrategies {
		if s.id == rec {
			return i
		}
	}
	return 0
}

func mergePanel(w int, border lipgloss.Color) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(1, 2).
		Width(w)
}

func (m *MergeModel) View() string {
	st := m.styles
	th := st.Theme
	w := maxInt(60, m.width-4)

	header := lipgloss.NewStyle().Bold(true).Foreground(th.AccentPrimary).Render("🔀 Intégration de branches (Merge / Rebase)")
	sub := st.Muted.Render("Fusionner ou rebaser une branche dans la branche courante avec analyse préalable.")

	var body string
	switch m.step {
	case mergeStepLoadingBranches:
		body = fmt.Sprintf("%s Récupération des branches du dépôt...", m.spin.View())

	case mergeStepSelectBranch:
		body = m.renderBranchSelect(w)

	case mergeStepAnalyzing:
		body = fmt.Sprintf("%s Analyse de l'intégration de %s...", m.spin.View(), st.Accent.Render(m.selectedTarget))

	case mergeStepStrategy:
		body = m.renderStrategyStep(w)

	case mergeStepConfirm:
		body = m.renderConfirmStep(w)

	case mergeStepRunning:
		body = fmt.Sprintf("%s Exécution de %s avec %s...", m.spin.View(), st.Accent.Render(m.selectedStrat), st.Accent.Render(m.selectedTarget))

	case mergeStepDone:
		body = m.renderDoneStep(w)

	case mergeStepConflicts:
		body = m.renderConflictsStep(w)

	case mergeStepError:
		if m.fixingBusy {
			body = mergePanel(w, th.Border).Render(fmt.Sprintf("%s Application de la solution...", m.spin.View()))
		} else {
			body = m.renderDiagnosisPanel(w, "[r] Réessayer   [Échap] Accueil")
		}
	}

	full := lipgloss.JoinVertical(lipgloss.Left, header, sub, "", body)
	if m.height <= 4 {
		return full
	}
	lines := strings.Split(full, "\n")
	maxH := m.height - 2
	if len(lines) <= maxH {
		m.scrollY = 0
		return full
	}

	// Ajustement automatique du scroll pour garder la zone active visible
	maxOffset := len(lines) - maxH
	offset := m.scrollY
	if m.step == mergeStepError || (m.step == mergeStepStrategy && m.analysis != nil && len(m.analysis.Blockers) > 0) {
		if m.fixCursor > 0 {
			offset = minInt(maxOffset, maxInt(offset, maxOffset))
		}
	} else if m.step == mergeStepStrategy && m.strategyCursor > 0 {
		offset = minInt(maxOffset, maxInt(offset, maxOffset/2))
	} else if m.step == mergeStepSelectBranch && m.branchCursor > 3 {
		offset = minInt(maxOffset, m.branchCursor-3)
	}
	if offset < 0 {
		offset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	m.scrollY = offset

	visible := strings.Join(lines[offset:offset+maxH], "\n")
	if offset > 0 {
		visible = st.Muted.Render("▲ Faites défiler vers le haut (PgUp)") + "\n" + visible
	}
	if offset < maxOffset {
		visible = visible + "\n" + st.Muted.Render("▼ Faites défiler vers le bas (PgDn)")
	}
	return visible
}

func (m *MergeModel) renderBranchSelect(w int) string {
	st := m.styles
	th := st.Theme

	if len(m.branches) == 0 {
		return mergePanel(w, th.Border).Render(
			st.Muted.Render("Aucune autre branche disponible à intégrer.") + "\n\n" +
				st.Muted.Render("[r] Actualiser   [Échap] Retour"),
		)
	}

	var lines []string
	title := "Sélectionnez la branche à intégrer dans la branche courante :"
	if m.currentBranch != "" {
		title = fmt.Sprintf("Sélectionnez la branche à intégrer dans la branche courante (%s) :", m.currentBranch)
	}
	lines = append(lines, lipgloss.NewStyle().Bold(true).Render(title))
	lines = append(lines, "")

	for i, b := range m.branches {
		cursor := "  "
		nameStyle := lipgloss.NewStyle().Foreground(th.TextSecondary)
		if i == m.branchCursor {
			cursor = lipgloss.NewStyle().Bold(true).Foreground(th.AccentPrimary).Render("▸ ")
			nameStyle = lipgloss.NewStyle().Bold(true).Foreground(th.TextPrimary)
		}
		badge := st.Pill("locale", th.Success)
		if b.isRemote {
			badge = st.Pill("distante", th.AccentSecondary)
		}
		lines = append(lines, fmt.Sprintf("%s%s  %s", cursor, nameStyle.Render(b.name), badge))
	}

	lines = append(lines, "")
	lines = append(lines, st.Muted.Render("[↑/↓] Choisir   [Entrée] Analyser   [r] Actualiser   [Échap] Accueil"))
	return mergePanel(w, th.Border).Render(strings.Join(lines, "\n"))
}

func (m *MergeModel) renderStrategyStep(w int) string {
	st := m.styles
	th := st.Theme
	a := m.analysis
	if a == nil {
		return ""
	}

	var parts []string

	summary := fmt.Sprintf("%s ← %s   |   %s   |   %s",
		lipgloss.NewStyle().Bold(true).Foreground(th.TextPrimary).Render(a.CurrentBranch),
		lipgloss.NewStyle().Bold(true).Foreground(th.AccentPrimary).Render(a.Target),
		st.Pill(fmt.Sprintf("%d en avance", a.Ahead), th.AccentSecondary),
		st.Pill(fmt.Sprintf("%d en retard", a.Behind), th.Warning),
	)
	if a.CanFastForward {
		summary += "   " + st.Pill("fast-forward possible", th.Success)
	}
	parts = append(parts, mergePanel(w, th.Border).Render(summary))

	if len(a.Blockers) > 0 {
		parts = append(parts, m.renderDiagnosisPanel(w, "[Échap] Choisir une autre branche"))
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	if a.Behind == 0 {
		info := lipgloss.NewStyle().Foreground(th.Success).Render("✔ "+a.Reason) + "\n\n" +
			st.Muted.Render("[Entrée/Échap] Choisir une autre branche")
		parts = append(parts, mergePanel(w, th.Success).Render(info))
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	var stratLines []string
	stratLines = append(stratLines, lipgloss.NewStyle().Bold(true).Render("Choisissez la stratégie d'intégration :"))
	if a.Reason != "" {
		stratLines = append(stratLines, st.Muted.Render("Analyse : "+a.Reason))
	}
	stratLines = append(stratLines, "")

	for i, s := range integrationStrategies {
		cursor := "  "
		labelStyle := lipgloss.NewStyle().Foreground(th.TextSecondary)
		if i == m.strategyCursor {
			cursor = lipgloss.NewStyle().Bold(true).Foreground(th.AccentPrimary).Render("▸ ")
			labelStyle = lipgloss.NewStyle().Bold(true).Foreground(th.TextPrimary)
		}
		recBadge := ""
		if s.id == a.Recommended {
			recBadge = " " + st.Pill("★ Recommandée", th.Success)
		}
		stratLines = append(stratLines, fmt.Sprintf("%s%s%s", cursor, labelStyle.Render(s.label), recBadge))
		stratLines = append(stratLines, "    "+st.Muted.Render(s.desc))
	}

	parts = append(parts, mergePanel(w, th.Border).Render(strings.Join(stratLines, "\n")))

	// Bandeau d'avertissement explicite si Rebase est sélectionné sur une branche déjà poussée
	if integrationStrategies[m.strategyCursor].id == "rebase" && a.CurrentPublished {
		warn := lipgloss.NewStyle().Bold(true).Foreground(th.Warning).Render("⚠ Attention : réécriture d'historique") + "\n" +
			fmt.Sprintf("La branche '%s' est déjà poussée sur le dépôt distant. Un rebase réécrit %d commit(s) déjà partagés et nécessitera un « git push --force-with-lease ».",
				a.CurrentBranch, a.Ahead)
		parts = append(parts, mergePanel(w, th.Warning).Render(warn))
	}

	parts = append(parts, st.Muted.Render("[↑/↓] Stratégie   [Entrée] Continuer   [Échap] Changer de branche"))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m *MergeModel) renderConfirmStep(w int) string {
	st := m.styles
	th := st.Theme

	var lines []string
	lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(th.Warning).Render("Confirmation requise"))
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("Voulez-vous exécuter %s de '%s' dans '%s' ?",
		lipgloss.NewStyle().Bold(true).Render(m.selectedStrat),
		m.selectedTarget,
		m.analysis.CurrentBranch,
	))
	if m.selectedStrat == "rebase" && m.analysis != nil && m.analysis.CurrentPublished {
		lines = append(lines, "")
		lines = append(lines, lipgloss.NewStyle().Foreground(th.Warning).Render("⚠ Cette opération réécrit l'historique d'une branche déjà poussée."))
	}
	lines = append(lines, "")
	lines = append(lines, st.Muted.Render("[o/Entrée] Confirmer et lancer   [n/Échap] Annuler"))
	return mergePanel(w, th.Warning).Render(strings.Join(lines, "\n"))
}

func (m *MergeModel) renderDoneStep(w int) string {
	st := m.styles
	th := st.Theme
	res := m.result

	title := lipgloss.NewStyle().Bold(true).Foreground(th.Success).Render("✔ Intégration terminée")
	var details []string
	if res != nil {
		if res.Message != "" {
			details = append(details, res.Message)
		}
		if res.Sha != "" {
			details = append(details, fmt.Sprintf("Commit résultant : %s", st.Accent.Render(res.Sha)))
		}
		if res.FastForward {
			details = append(details, "Mode : fast-forward")
		}
	}
	details = append(details, "", st.Muted.Render("[Entrée/Échap] Retour à l'accueil   [r] Nouvelle intégration"))
	return mergePanel(w, th.Success).Render(title + "\n\n" + strings.Join(details, "\n"))
}

func (m *MergeModel) executeFixAction(actionID string) tea.Cmd {
	switch actionID {
	case "commit":
		m.activeSession = false
		return func() tea.Msg { return openCommitFromMergeMsg{} }
	case "conflicts":
		m.activeSession = false
		return func() tea.Msg { return openConflictsFromMergeMsg{} }
	case "abort":
		m.aborting = true
		m.step = mergeStepConflicts
		return tea.Batch(m.spin.Tick, abortIntegrationCmd(m.client))
	case "merge_noff":
		m.selectedStrat = "merge-no-ff"
		m.step = mergeStepRunning
		return tea.Batch(m.spin.Tick, runIntegrationCmd(m.client, m.selectedTarget, "merge-no-ff"))
	case "rebase":
		m.selectedStrat = "rebase"
		m.step = mergeStepRunning
		return tea.Batch(m.spin.Tick, runIntegrationCmd(m.client, m.selectedTarget, "rebase"))
	default:
		m.fixingBusy = true
		return tea.Batch(m.spin.Tick, runMergeQuickFixCmd(m.repoPath, actionID, m.selectedTarget))
	}
}

func (m *MergeModel) renderDiagnosisPanel(w int, footerHint string) string {
	st := m.styles
	th := st.Theme
	d := m.diagnosis

	var lines []string
	lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(th.Danger).Render("⛔ "+d.title))
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Bold(true).Render("Pourquoi : ")+d.cause)
	lines = append(lines, lipgloss.NewStyle().Bold(true).Render("Solution : ")+st.Muted.Render(d.solution))

	if len(d.actions) > 0 {
		lines = append(lines, "")
		lines = append(lines, lipgloss.NewStyle().Bold(true).Render("Options disponibles :"))
		for i, act := range d.actions {
			cursor := "  "
			labelStyle := lipgloss.NewStyle().Foreground(th.TextSecondary)
			if i == m.fixCursor {
				cursor = lipgloss.NewStyle().Bold(true).Foreground(th.AccentPrimary).Render("▸ ")
				labelStyle = lipgloss.NewStyle().Bold(true).Foreground(th.TextPrimary)
			}
			lines = append(lines, fmt.Sprintf("%s%s", cursor, labelStyle.Render(act.label)))
			lines = append(lines, "    "+st.Muted.Render(act.desc))
		}
		lines = append(lines, "", st.Muted.Render("[↑/↓] Choisir une option   [Entrée] Exécuter   "+footerHint))
	} else {
		lines = append(lines, "", st.Muted.Render(footerHint))
	}

	return mergePanel(w, th.Danger).Render(strings.Join(lines, "\n"))
}

func (m *MergeModel) renderConflictsStep(w int) string {
	st := m.styles
	th := st.Theme

	if m.aborting {
		return mergePanel(w, th.Border).Render(fmt.Sprintf("%s Annulation de l'opération en cours...", m.spin.View()))
	}

	count := 0
	if m.result != nil && m.result.ConflictCount > 0 {
		count = m.result.ConflictCount
	} else if m.status != nil && m.status.ConflictCount > 0 {
		count = m.status.ConflictCount
	}

	title := lipgloss.NewStyle().Bold(true).Foreground(th.Danger).Render("⚔ Conflits détectés")
	msg := "L'opération s'est arrêtée sur des conflits."
	if count > 0 {
		msg = fmt.Sprintf("L'opération s'est arrêtée sur %d fichier(s) en conflit.", count)
	}
	actions := st.Muted.Render("[c/Entrée] Résoudre les conflits (IA)   [a] Annuler l'opération (abort)   [Échap] Accueil")
	return mergePanel(w, th.Danger).Render(title + "\n\n" + msg + "\n\n" + actions)
}
