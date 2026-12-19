package tui

import (
	"time"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	tea "github.com/charmbracelet/bubbletea"
)

// Messages asynchrones échangés entre les goroutines backend et la boucle Bubble Tea.

type repoStatusMsg struct {
	status *models.RepoStatus
	err    error
}

type configLoadedMsg struct {
	cfg *models.ConfigResponse
	err error
}

type dockerStatusMsg struct {
	status *models.DockerStatusResponse
	err    error
}

type recentCommitsMsg struct {
	resp *models.CommitsResponse
	err  error
}

type startupPingMsg struct {
	ping *models.PingResponse
	err  error
}

type diffLoadedMsg struct {
	diff *models.DiffResponse
	err  error
}

type stageAllDoneMsg struct {
	res *models.ActionResult
	err error
}

type commitGeneratedMsg struct {
	streamID uint64
	proposal *models.CommitProposal
	err      error
}

type commitAppliedMsg struct {
	res *models.ActionResult
	err error
}

type pushDoneMsg struct {
	res *models.ActionResult
	err error
}

type commitsLoadedMsg struct {
	resp *models.CommitsResponse
	err  error
}

type releaseNotesGeneratedMsg struct {
	streamID uint64
	resp     *models.ReleaseNotesResponse
	err      error
}

type markdownSavedMsg struct {
	path string
	err  error
}

type sprintReportGeneratedMsg struct {
	streamID uint64
	resp     *models.SprintReportResponse
	err      error
}

type sprintReportSavedMsg struct {
	path string
	err  error
}

type reviewTargetsLoadedMsg struct {
	targets *models.ReviewTargetsResponse
	err     error
}

type prReviewGeneratedMsg struct {
	streamID uint64
	review   *models.PRReviewResult
	err      error
}

type prReviewSavedMsg struct {
	path string
	err  error
}

type prReviewPublishedMsg struct {
	result *models.ActionResult
	err    error
}

type prBranchesLoadedMsg struct {
	info *models.PRBranchesResponse
	err  error
}

type prPushDoneMsg struct {
	res *models.ActionResult
	err error
}

type prGeneratedMsg struct {
	streamID uint64
	proposal *models.PRProposal
	err      error
}

type prCreatedMsg struct {
	res *models.CreatePRResponse
	err error
}

type conflictsLoadedMsg struct {
	list *models.ConflictListResponse
	err  error
}

type conflictResolvedMsg struct {
	streamID uint64
	proposal *models.ConflictResolution
	err      error
}

type conflictActionDoneMsg struct {
	action string // "apply", "side", "finish", "abort"
	res    *models.ActionResult
	err    error
}

type editorFinishedMsg struct {
	tmpPath string
	orig    string
	err     error
}

type pingOllamaDoneMsg struct {
	ping *models.PingResponse
	err  error
}

type pythonVerifyDoneMsg struct {
	report *bridge.PythonEnvReport
	err    error
}

type configSavedMsg struct {
	res              *models.ActionResult
	err              error
	dockerLLM        bool
	dockerLLMChanged bool
	pyBinUpdated     bool
	pyBin            string
	pyBinErr         string
}

type dockerActionDoneMsg struct {
	started        bool
	removedVolumes bool
	res            *models.ActionResult
	err            error
}

type dockerLogsMsg struct {
	snap *bridge.DockerLogsSnapshot
}

type dockerLogsTickMsg time.Time

type modelSavedMsg struct {
	model string
	res   *models.ActionResult
	err   error
}

type providerSavedMsg struct {
	provider string
	model    string
	err      error
}

type openRepoModalMsg struct{}

type toastMsg struct {
	text    string
	isError bool
}

type generationBusyPopupMsg struct {
	detail string
}

type animTickMsg time.Time

type clearToastMsg struct{}

// Commandes asynchrones (goroutines gérées par Bubble Tea).

func loadRepoStatusCmd(client bridge.BackendClient) tea.Cmd {
	return func() tea.Msg {
		st, err := client.GetRepoStatus()
		return repoStatusMsg{status: st, err: err}
	}
}

func loadConfigCmd(client bridge.BackendClient) tea.Cmd {
	return func() tea.Msg {
		cfg, err := client.GetConfig()
		return configLoadedMsg{cfg: cfg, err: err}
	}
}

func loadDockerStatusCmd(client bridge.BackendClient) tea.Cmd {
	return func() tea.Msg {
		st, err := client.DockerOllamaStatus()
		return dockerStatusMsg{status: st, err: err}
	}
}

func loadRecentCommitsCmd(client bridge.BackendClient, limit int) tea.Cmd {
	return func() tea.Msg {
		resp, err := client.GetRecentCommits(limit)
		return recentCommitsMsg{resp: resp, err: err}
	}
}

func probeOllamaCmd(client bridge.BackendClient) tea.Cmd {
	return func() tea.Msg {
		ping, err := client.PingOllama()
		return startupPingMsg{ping: ping, err: err}
	}
}

func animTickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return animTickMsg(t)
	})
}

func clearToastAfterCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return clearToastMsg{}
	})
}

func loadDockerLogsCmd(appRoot string, running bool) tea.Cmd {
	return func() tea.Msg {
		return dockerLogsMsg{snap: bridge.ReadDockerOllamaLogs(appRoot, 80, running)}
	}
}

func dockerLogsTickCmd() tea.Cmd {
	return tea.Tick(1500*time.Millisecond, func(t time.Time) tea.Msg {
		return dockerLogsTickMsg(t)
	})
}

// Messages pour le studio d'intégration de branches (merge / rebase, #137).

type branchesLoadedMsg struct {
	resp *models.BranchListResponse
	err  error
}

type integrationAnalyzedMsg struct {
	analysis *models.IntegrationAnalysis
	err      error
}

type integrationDoneMsg struct {
	res *models.IntegrationResult
	err error
}

type integrationAbortDoneMsg struct {
	res *models.ActionResult
	err error
}

// openConflictsFromMergeMsg demande à AppModel de basculer vers le studio Conflits Git.
type openConflictsFromMergeMsg struct{}

// openCommitFromMergeMsg demande à AppModel de basculer vers le studio Commit IA.
type openCommitFromMergeMsg struct{}

type mergeQuickFixDoneMsg struct {
	action string
	output string
	err    error
}
