package models

// RepoStatus représente l'état brut du dépôt Git fourni par le backend Python.
type RepoStatus struct {
	IsGitRepo     bool   `json:"is_git_repo"`
	RepoPath      string `json:"repo_path"`
	Branch        string `json:"branch"`
	StagedCount   int    `json:"staged_count"`
	UnstagedCount int    `json:"unstaged_count"`
	// Operation vaut "none", "merge", "rebase", "cherry-pick" ou "revert".
	Operation     string `json:"operation,omitempty"`
	ConflictCount int    `json:"conflict_count"`
	MergeMessage  string `json:"merge_message,omitempty"`
	Error         string `json:"error,omitempty"`
}

// HasOperationInProgress indique si un merge, rebase, cherry-pick ou revert est en cours.
func (s *RepoStatus) HasOperationInProgress() bool {
	return s != nil && s.Operation != "" && s.Operation != "none"
}

// ConflictFile décrit un fichier en conflit renvoyé par l'action list-conflicts.
type ConflictFile struct {
	Path                string `json:"path"`
	ConflictType        string `json:"conflict_type"` // both_modified, both_added, deleted_by_us, deleted_by_them...
	ResolutionSupported bool   `json:"resolution_supported"`
	IsBinary            bool   `json:"is_binary"`
	Reason              string `json:"reason,omitempty"`
	SectionCount        int    `json:"section_count"`
}

// ConflictListResponse contient l'opération en cours et ses fichiers en conflit.
type ConflictListResponse struct {
	Success      bool           `json:"success"`
	Error        string         `json:"error,omitempty"`
	Operation    string         `json:"operation"`
	InProgress   bool           `json:"in_progress"`
	MergeMessage string         `json:"merge_message,omitempty"`
	Conflicts    []ConflictFile `json:"conflicts"`
}

// ConflictSection est une zone <<<<<<< / >>>>>>> avec la résolution proposée par l'IA.
type ConflictSection struct {
	SectionIndex int    `json:"section_index"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
	Base         string `json:"base,omitempty"`
	Ours         string `json:"ours"`
	Theirs       string `json:"theirs"`
	ResolvedCode string `json:"resolved_code"`
	Explanation  string `json:"explanation"`
}

// ConflictResolution est la proposition de l'IA pour un fichier. Rien n'est écrit
// sur disque tant que l'utilisateur ne l'a pas validée (action apply-conflict).
type ConflictResolution struct {
	Success             bool               `json:"success"`
	Error               string             `json:"error,omitempty"`
	FilePath            string             `json:"file_path"`
	Sections            []ConflictSection  `json:"sections"`
	ResolvedFullContent string             `json:"resolved_full_content"`
	Metrics             *GenerationMetrics `json:"metrics,omitempty"`
}

// DiffFile représente un fichier modifié analysé et assaini par le backend.
type DiffFile struct {
	Path             string `json:"path"`
	Status           string `json:"status"` // M, A, D, R, etc.
	Added            int    `json:"added"`
	Removed          int    `json:"removed"`
	Binary           bool   `json:"binary"`
	Patch            string `json:"patch"`
	HasSecretsMasked bool   `json:"has_secrets_masked"`
}

// DiffResponse contient la liste des fichiers en attente et les métadonnées.
type DiffResponse struct {
	Success     bool       `json:"success"`
	Error       string     `json:"error,omitempty"`
	Files       []DiffFile `json:"files"`
	StagedCount int        `json:"staged_count"`
}

// GenerationMetrics regroupe les métriques d'exécution et de consommation de tokens d'un appel LLM.
type GenerationMetrics struct {
	Model                string  `json:"model"`
	PromptTokens         int     `json:"prompt_tokens"`
	CompletionTokens     int     `json:"completion_tokens"`
	TotalTokens          int     `json:"total_tokens"`
	ThinkingTokens       int     `json:"thinking_tokens,omitempty"`
	OutputTokens         int     `json:"output_tokens,omitempty"`
	DurationMs           int64   `json:"duration_ms"`
	ServerDurationMs     int64   `json:"server_duration_ms,omitempty"`
	LoadDurationMs       int64   `json:"load_duration_ms,omitempty"`
	PromptEvalDurationMs int64   `json:"prompt_eval_duration_ms,omitempty"`
	EvalDurationMs       int64   `json:"eval_duration_ms,omitempty"`
	TokensPerSecond      float64 `json:"tokens_per_second"`
	Attempts             int     `json:"attempts,omitempty"`
}

// GenerationProgress représente un événement de progression émis en temps réel par le backend.
type GenerationProgress struct {
	Event            string  `json:"event"`
	Phase            string  `json:"phase"`
	Detail           string  `json:"detail,omitempty"`
	Model            string  `json:"model,omitempty"`
	Attempt          int     `json:"attempt,omitempty"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	TotalTokens      int     `json:"total_tokens"`
	ThinkingTokens   int     `json:"thinking_tokens,omitempty"`
	OutputTokens     int     `json:"output_tokens,omitempty"`
	ElapsedMs        int64   `json:"elapsed_ms"`
	TokensPerSecond  float64 `json:"tokens_per_second"`
	PromptEstimated  bool    `json:"prompt_estimated,omitempty"`
}

// CommitProposal représente la suggestion de commit au format Conventional Commits.
type CommitProposal struct {
	Success      bool               `json:"success"`
	Error        string             `json:"error,omitempty"`
	Type         string             `json:"type"`
	Scope        string             `json:"scope,omitempty"`
	Subject      string             `json:"subject"`
	Body         string             `json:"body,omitempty"`
	RawFormatted string             `json:"raw_formatted"`
	Metrics      *GenerationMetrics `json:"metrics,omitempty"`
}

// ActionResult représente le retour d'une action exécutée par Python (commit, stage, push, save).
type ActionResult struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Sha     string `json:"sha,omitempty"`
	Error   string `json:"error,omitempty"`
	// Result précise l'issue de take-side : "kept" (version gardée) ou "deleted" (fichier supprimé).
	Result string `json:"result,omitempty"`
}

// DockerStatusResponse décrit l'état du conteneur Ollama piloté par Docker Compose.
type DockerStatusResponse struct {
	Success     bool   `json:"success"`
	Running     bool   `json:"running"`
	ContainerID string `json:"container_id,omitempty"`
	Error       string `json:"error,omitempty"`
}

// DockerLogsResponse contient les dernières lignes de logs du conteneur Ollama.
type DockerLogsResponse struct {
	Success     bool   `json:"success"`
	Logs        string `json:"logs"`
	TailLines   int    `json:"tail_lines"`
	Running     bool   `json:"running"`
	ContainerID string `json:"container_id,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ReleaseNotesResponse contient le texte Markdown synthétisé par le LLM.
type ReleaseNotesResponse struct {
	Success     bool               `json:"success"`
	Error       string             `json:"error,omitempty"`
	FromTag     string             `json:"from_tag"`
	ToTag       string             `json:"to_tag"`
	Markdown    string             `json:"markdown"`
	CommitCount int                `json:"commit_count"`
	Metrics     *GenerationMetrics `json:"metrics,omitempty"`
}

// CommitItem représente un commit dans l'historique Git.
type CommitItem struct {
	Sha     string `json:"sha"`
	Message string `json:"message"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Tag     string `json:"tag,omitempty"`
}

// CommitsResponse contient la liste des commits renvoyée par le backend Python.
type CommitsResponse struct {
	Success bool         `json:"success"`
	Error   string       `json:"error,omitempty"`
	Commits []CommitItem `json:"commits"`
}

// ConfigResponse contient les paramètres lus ou écrits dans le .env par Python.
type ConfigResponse struct {
	Success             bool    `json:"success"`
	Error               string  `json:"error,omitempty"`
	LLMProvider         string  `json:"llm_provider"`
	LLMAPIKey           string  `json:"-"` // Jamais sérialisé en JSON brut
	LLMAPIKeySet        bool    `json:"llm_api_key_set"`
	LLMModel            string  `json:"llm_model,omitempty"`
	LLMBaseURL          string  `json:"llm_base_url,omitempty"`
	LLMReasoningEffort  string  `json:"llm_reasoning_effort,omitempty"`
	OllamaBaseURL       string  `json:"ollama_base_url"`
	OllamaModel         string  `json:"ollama_model"`
	OpenAIAPIKey        string  `json:"-"` // Jamais sérialisé en JSON brut
	OpenAIAPIKeySet     bool    `json:"openai_api_key_set"`
	OpenAIModel         string  `json:"openai_model"`
	OpenAIBaseURL       string  `json:"openai_base_url"`
	AnthropicAPIKey     string  `json:"-"` // Jamais sérialisé en JSON brut
	AnthropicAPIKeySet  bool    `json:"anthropic_api_key_set"`
	AnthropicModel      string  `json:"anthropic_model"`
	AnthropicBaseURL    string  `json:"anthropic_base_url"`
	TimeoutS            float64 `json:"timeout_s"`
	MockInterface       bool    `json:"mock_interface"`
	MockAI              bool    `json:"mock_ai"`
	DockerLLM           bool    `json:"docker_llm"`
	EnableNotifications bool    `json:"enable_notifications"`
	PythonBin           string  `json:"python_bin,omitempty"`
	ResolvedPythonBin   string  `json:"resolved_python_bin,omitempty"`
}

// PingResponse contient le diagnostic de joignabilité du fournisseur LLM actif.
type PingResponse struct {
	Success         bool     `json:"success"`
	Reachable       bool     `json:"reachable"`
	LatencyMs       int64    `json:"latency_ms"`
	InstalledModels []string `json:"installed_models"`
	Provider        string   `json:"provider,omitempty"`
	Error           string   `json:"error,omitempty"`
}

// SprintReportResponse contient le compte-rendu de sprint généré par le LLM.
type SprintReportResponse struct {
	Success      bool               `json:"success"`
	Error        string             `json:"error,omitempty"`
	SprintNumber int                `json:"sprint_number"`
	Since        string             `json:"since"`
	Until        string             `json:"until"`
	Markdown     string             `json:"markdown"`
	CommitCount  int                `json:"commit_count"`
	Metrics      *GenerationMetrics `json:"metrics,omitempty"`
}

// BranchListResponse liste les branches pouvant être intégrées dans la branche courante (#135).
type BranchListResponse struct {
	Success bool     `json:"success"`
	Error   string   `json:"error,omitempty"`
	Current string   `json:"current"`
	Local   []string `json:"local"`
	Remote  []string `json:"remote"`
}

// IntegrationAnalysis décrit l'intégration d'une branche dans la branche courante,
// avant toute modification : écarts de commits, blocages et stratégie recommandée.
type IntegrationAnalysis struct {
	Success       bool   `json:"success"`
	Error         string `json:"error,omitempty"`
	CurrentBranch string `json:"current_branch"`
	Target        string `json:"target"`
	// Ahead : commits propres à la branche courante. Behind : commits de la cible à intégrer.
	Ahead            int      `json:"ahead"`
	Behind           int      `json:"behind"`
	CanFastForward   bool     `json:"can_fast_forward"`
	CurrentPublished bool     `json:"current_published"`
	UsesMergeCommits bool     `json:"uses_merge_commits"`
	Blockers         []string `json:"blockers"`
	// Recommended vaut "merge", "rebase" ou "none" (rien à intégrer ou intégration bloquée).
	Recommended string `json:"recommended"`
	Reason      string `json:"reason"`
}

// IntegrationResult est le résultat d'un merge / rebase ou de la poursuite d'un rebase.
type IntegrationResult struct {
	Success  bool   `json:"success"`
	Error    string `json:"error,omitempty"`
	Strategy string `json:"strategy"`
	// Status vaut "up_to_date", "done" ou "conflicts" (opération en pause, à résoudre).
	Status        string `json:"status"`
	Sha           string `json:"sha,omitempty"`
	FastForward   bool   `json:"fast_forward,omitempty"`
	ConflictCount int    `json:"conflict_count,omitempty"`
	Message       string `json:"message,omitempty"`
}

// PRBranchesResponse décrit la branche courante, les branches cibles candidates
// et la disponibilité de GitHub CLI (`gh`) pour créer une Pull Request.
type PRBranchesResponse struct {
	Success         bool     `json:"success"`
	CurrentBranch   string   `json:"current_branch"`
	IsPushed        bool     `json:"is_pushed"`
	DefaultBase     string   `json:"default_base"`
	BaseBranches    []string `json:"base_branches"`
	GHAvailable     bool     `json:"gh_available"`
	GHAuthenticated bool     `json:"gh_authenticated"`
	GHError         string   `json:"gh_error,omitempty"`
	Error           string   `json:"error,omitempty"`
}

// PRProposal contient le titre et le corps Markdown générés par le LLM pour une PR.
type PRProposal struct {
	Success     bool               `json:"success"`
	Error       string             `json:"error,omitempty"`
	Title       string             `json:"title"`
	Body        string             `json:"body"`
	BaseBranch  string             `json:"base_branch"`
	HeadBranch  string             `json:"head_branch"`
	CommitCount int                `json:"commit_count"`
	Metrics     *GenerationMetrics `json:"metrics,omitempty"`
}

// CreatePRRequest regroupe les paramètres validés par l'utilisateur pour créer une PR.
type CreatePRRequest struct {
	BaseBranch string   `json:"base_branch"`
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	Draft      bool     `json:"draft"`
	Reviewers  []string `json:"reviewers,omitempty"`
	Labels     []string `json:"labels,omitempty"`
}

// CreatePRResponse contient le résultat de la création d'une Pull Request via `gh`.
type CreatePRResponse struct {
	Success bool   `json:"success"`
	URL     string `json:"url,omitempty"`
	Draft   bool   `json:"draft"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ReviewTargetPR décrit une Pull Request proposée comme cible de review.
type ReviewTargetPR struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	HeadRef string `json:"head_ref"`
	BaseRef string `json:"base_ref"`
	Author  string `json:"author"`
	URL     string `json:"url"`
}

// ReviewTargetsResponse regroupe les PRs ouvertes et les branches disponibles.
type ReviewTargetsResponse struct {
	Success         bool             `json:"success"`
	Error           string           `json:"error,omitempty"`
	GHAvailable     bool             `json:"gh_available"`
	GHWarning       string           `json:"gh_warning,omitempty"`
	PRs             []ReviewTargetPR `json:"prs"`
	LocalBranches   []string         `json:"local_branches"`
	RemoteBranches  []string         `json:"remote_branches"`
	CurrentBranch   string           `json:"current_branch"`
	RecommendedBase string           `json:"recommended_base"`
}

// PRReviewCheckSummary résume l'exécution optionnelle des vérifications.
type PRReviewCheckSummary struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
	Passed   bool   `json:"passed"`
	Output   string `json:"output"`
}

// PRReviewOptions configure une review de branche ou de Pull Request.
type PRReviewOptions struct {
	BaseRef     string
	HeadRef     string
	PRNumber    int
	RunChecks   bool
	CheckCmd    string
	UseWorktree bool
}

// PRReviewResult contient le rapport structuré généré par le backend.
type PRReviewResult struct {
	Success        bool                  `json:"success"`
	Error          string                `json:"error,omitempty"`
	BaseRef        string                `json:"base_ref"`
	HeadRef        string                `json:"head_ref"`
	PRNumber       int                   `json:"pr_number,omitempty"`
	PRTitle        string                `json:"pr_title,omitempty"`
	CommitCount    int                   `json:"commit_count"`
	Summary        string                `json:"summary"`
	Positives      []string              `json:"positives"`
	BlockingIssues []string              `json:"blocking_issues"`
	Suggestions    []string              `json:"suggestions"`
	Verdict        string                `json:"verdict"`
	Markdown       string                `json:"markdown"`
	CheckSummary   *PRReviewCheckSummary `json:"check_summary,omitempty"`
	Metrics        *GenerationMetrics    `json:"metrics,omitempty"`
}
