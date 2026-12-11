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

// DockerStatusResponse décrit l'état détaillé du conteneur Ollama piloté par Docker Compose.
type DockerStatusResponse struct {
	Success     bool   `json:"success"`
	Running     bool   `json:"running"`
	ContainerID string `json:"container_id,omitempty"`
	State       string `json:"state,omitempty"`        // ex: "running", "restarting", "exited", "not_created", "starting"
	Health      string `json:"health,omitempty"`       // ex: "healthy", "unhealthy", "starting", "none"
	StatusText  string `json:"status_text,omitempty"`  // Message lisible pour l'humain
	IsReady     bool   `json:"is_ready"`               // true si le conteneur tourne et Ollama est prêt à servir
	IsPulling   bool   `json:"is_pulling"`             // true si un téléchargement de modèle est en cours
	PullInfo    string `json:"pull_info,omitempty"`    // Dernier log relatif à l'avancement du téléchargement
	TargetModel string `json:"target_model,omitempty"` // Modèle configuré pour le conteneur
	Error       string `json:"error,omitempty"`
}

// DockerLogsResponse contient les logs du conteneur Ollama récupérés depuis Docker Compose.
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
	OllamaBaseURL       string  `json:"ollama_base_url"`
	OllamaModel         string  `json:"ollama_model"`
	TimeoutS            float64 `json:"timeout_s"`
	MockInterface       bool    `json:"mock_interface"`
	MockAI              bool    `json:"mock_ai"`
	DockerLLM           bool    `json:"docker_llm"`
	EnableNotifications bool    `json:"enable_notifications"`
	PythonBin           string  `json:"python_bin,omitempty"`
	ResolvedPythonBin   string  `json:"resolved_python_bin,omitempty"`
}

// PingResponse contient le diagnostic de joignabilité du serveur Ollama IUT.
type PingResponse struct {
	Success         bool     `json:"success"`
	Reachable       bool     `json:"reachable"`
	LatencyMs       int64    `json:"latency_ms"`
	InstalledModels []string `json:"installed_models"`
	Error           string   `json:"error,omitempty"`
}
