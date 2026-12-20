package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gitelligence-bridge/models"
)

// DockerOllamaBaseURL est l'adresse locale exposée par le conteneur Ollama
// lancé via docker compose. Elle est utilisée à la place de l'URL distante du
// .env lorsque USE_DOCKER_LLM est actif.
const DockerOllamaBaseURL = "http://localhost:11435"

// EffectiveOllamaBaseURL renvoie l'URL réellement utilisée pour joindre Ollama.
// En mode Docker, le conteneur local expose le service sur localhost ; sinon,
// l'URL configurée dans le .env (serveur de l'IUT) est conservée.
func EffectiveOllamaBaseURL(cfg *models.ConfigResponse) string {
	if cfg == nil {
		return ""
	}
	if cfg.DockerLLM {
		return DockerOllamaBaseURL
	}
	return cfg.OllamaBaseURL
}

// BackendClient définit l'interface publique d'accès aux services du back-end.
// Les vues front-end dépendent exclusivement de cette interface.
type BackendClient interface {
	GetRepoStatus() (*models.RepoStatus, error)
	GetDiff() (*models.DiffResponse, error)
	StageAll() (*models.ActionResult, error)
	GenerateCommit(feedback string) (*models.CommitProposal, error)
	GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error)
	ApplyCommit(message string) (*models.ActionResult, error)
	Push() (*models.ActionResult, error)
	GetReleaseNotes(fromTag, toTag string) (*models.ReleaseNotesResponse, error)
	GetReleaseNotesWithProgress(fromTag, toTag string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error)
	GetRecentCommits(limit int) (*models.CommitsResponse, error)
	GetConfig() (*models.ConfigResponse, error)
	SaveConfig(baseURL, model string, timeout float64, mockInterface bool, mockAI ...bool) (*models.ActionResult, error)
	SaveConfigWithDockerLLM(baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAI ...bool) (*models.ActionResult, error)
	PingOllama() (*models.PingResponse, error)
	SaveMarkdownFile(relPath, content string) error
	IsMock() bool
	IsDockerLLM() bool
	DockerOllamaStatus() (*models.DockerStatusResponse, error)
	StartDockerOllama() (*models.ActionResult, error)
	StopDockerOllama() (*models.ActionResult, error)
	StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error)
	RestartDockerOllama() (*models.ActionResult, error)
	GetDockerLogs(tailLines int) (*models.DockerLogsResponse, error)

	// CancelGeneration interrompt la génération LLM en cours (commit, release
	// notes ou résolution de conflit), appelée depuis un autre goroutine que
	// celui de la génération. Celle-ci renvoie alors ErrGenerationCanceled.
	// Renvoie false si aucune génération n'était en cours.
	CancelGeneration() bool

	// Sprint Report : génération de compte-rendu de sprint structuré.
	GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error)
	GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error)

	// Résolution des conflits (merge, rebase, cherry-pick, revert).
	// Seules ApplyConflict, TakeSide et AbortOperation modifient le dépôt :
	// l'interface ne les appelle qu'après confirmation explicite.
	ListConflicts() (*models.ConflictListResponse, error)
	ResolveConflict(filePath string) (*models.ConflictResolution, error)
	ResolveConflictWithProgress(filePath string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error)
	ApplyConflict(filePath, resolvedContent string) (*models.ActionResult, error)
	TakeSide(filePath, side string) (*models.ActionResult, error)
	AbortOperation() (*models.ActionResult, error)

	// Intégration de branches (merge / rebase), #135. ListBranches et
	// AnalyzeIntegration ne modifient rien ; Integrate et ContinueRebase
	// modifient le dépôt et ne sont appelées qu'après confirmation explicite.
	// En cas de conflit, l'opération reste en cours pour l'écran des conflits.
	ListBranches() (*models.BranchListResponse, error)
	AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error)
	Integrate(target, strategy string) (*models.IntegrationResult, error)
	ContinueRebase() (*models.IntegrationResult, error)

	// Génération et création de Pull Request (#134).
	ListPRBranches() (*models.PRBranchesResponse, error)
	GeneratePR(baseBranch, feedback string) (*models.PRProposal, error)
	GeneratePRWithProgress(baseBranch, feedback string, onProgress func(models.GenerationProgress)) (*models.PRProposal, error)
	CreatePR(req models.CreatePRRequest) (*models.CreatePRResponse, error)

	// Review assistée de branche ou Pull Request par IA.
	ListReviewTargets() (*models.ReviewTargetsResponse, error)
	GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error)
	GeneratePRReviewWithProgress(opts models.PRReviewOptions, onProgress func(models.GenerationProgress)) (*models.PRReviewResult, error)
	PublishPRReview(prNumber int, verdict, body string) (*models.ActionResult, error)
}

// BridgeClient coordonne l'accès au backend en déléguant à PythonClient ou MockClient.
type BridgeClient struct {
	repoRoot           string
	appRoot            string
	forceMockInterface bool
	forceMockIA        bool
	forceDockerLLM     bool
	isMock             bool
	isDockerLLM        bool
	realClient         *PythonClient
	mockClient         *MockClient
}

// NewBackendClient instancie le client de pontage vers le backend.
func NewBackendClient(repoRoot string, forceMockInterface bool, forceMockIA bool) BackendClient {
	appRoot := FindAppRoot(repoRoot)
	if isTestDir(repoRoot) {
		appRoot = repoRoot
	}
	return NewBackendClientWithAppRoot(repoRoot, appRoot, forceMockInterface, forceMockIA)
}

// NewBackendClientWithAppRoot instancie le client en séparant le dépôt cible et la racine de l'application.
func NewBackendClientWithAppRoot(repoRoot, appRoot string, forceMockInterface bool, forceMockIA bool, forceDockerLLM ...bool) BackendClient {
	if appRoot == "" {
		if isTestDir(repoRoot) {
			appRoot = repoRoot
		} else {
			appRoot = FindAppRoot(repoRoot)
		}
	}
	mockActive := forceMockInterface || ReadMockSettingFromEnv(appRoot)
	if forceMockIA {
		_ = os.Setenv("MOCK_AI", "true")
	}
	// Ne forcer le mode Docker que si le flag CLI --docker-llm est explicitement
	// passé. Sinon, la valeur du .env n'est qu'un état initial : elle doit
	// pouvoir être modifiée depuis l'interface [M] sans redémarrage.
	dockerLLMForced := len(forceDockerLLM) > 0 && forceDockerLLM[0]
	dockerLLMActive := dockerLLMForced
	if dockerLLMForced {
		_ = os.Setenv("USE_DOCKER_LLM", "true")
	} else {
		dockerLLMActive = ReadDockerLLMSettingFromEnv(appRoot)
	}

	return &BridgeClient{
		repoRoot:           repoRoot,
		appRoot:            appRoot,
		forceMockInterface: forceMockInterface,
		forceMockIA:        forceMockIA,
		forceDockerLLM:     dockerLLMForced,
		isMock:             mockActive,
		isDockerLLM:        dockerLLMActive,
		realClient:         NewPythonClientWithAppRoot(repoRoot, appRoot),
		mockClient:         NewMockClientWithAppRoot(repoRoot, appRoot),
	}
}

// activeDelegate renvoie l'implémentation active.
func (b *BridgeClient) activeDelegate() BackendClient {
	if b.IsMock() {
		return b.mockClient
	}
	return b.realClient
}

// IsMock indique si le mode simulation de l'interface est actif.
func (b *BridgeClient) IsMock() bool {
	if b.forceMockInterface {
		return true
	}
	return b.isMock
}

// IsDockerLLM indique si l'usage du serveur Ollama via Docker est activé.
func (b *BridgeClient) IsDockerLLM() bool {
	if b.forceDockerLLM {
		return true
	}
	return b.isDockerLLM
}

// CancelGeneration interrompt la génération en cours. Les deux délégués sont
// sollicités : le mode mock peut avoir été basculé pendant la génération.
func (b *BridgeClient) CancelGeneration() bool {
	realCanceled := b.realClient.CancelGeneration()
	mockCanceled := b.mockClient.CancelGeneration()
	return realCanceled || mockCanceled
}

// GetRepoStatus délègue la récupération de l'état du dépôt au client actif
func (b *BridgeClient) GetRepoStatus() (*models.RepoStatus, error) {
	return b.activeDelegate().GetRepoStatus()
}

// GetDiff délègue l'analyse du diff au client actif
func (b *BridgeClient) GetDiff() (*models.DiffResponse, error) {
	return b.activeDelegate().GetDiff()
}

// StageAll délègue l'indexation au client actif
func (b *BridgeClient) StageAll() (*models.ActionResult, error) {
	return b.activeDelegate().StageAll()
}

// GenerateCommit délègue l'inférence du message de commit au client actif
func (b *BridgeClient) GenerateCommit(feedback string) (*models.CommitProposal, error) {
	return b.activeDelegate().GenerateCommit(feedback)
}

// GenerateCommitWithProgress délègue l'inférence avec remontée temps réel de la progression (tokens/durée).
func (b *BridgeClient) GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error) {
	return b.activeDelegate().GenerateCommitWithProgress(feedback, onProgress)
}

// ApplyCommit délègue l'exécution du commit au client actif
func (b *BridgeClient) ApplyCommit(message string) (*models.ActionResult, error) {
	return b.activeDelegate().ApplyCommit(message)
}

// Push délègue la poussée des commits au client actif
func (b *BridgeClient) Push() (*models.ActionResult, error) {
	return b.activeDelegate().Push()
}

// GetReleaseNotes délègue la génération des release notes au client actif
func (b *BridgeClient) GetReleaseNotes(fromTag, toTag string) (*models.ReleaseNotesResponse, error) {
	return b.activeDelegate().GetReleaseNotes(fromTag, toTag)
}

// GetReleaseNotesWithProgress délègue la génération des release notes avec remontée temps réel.
func (b *BridgeClient) GetReleaseNotesWithProgress(fromTag, toTag string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	return b.activeDelegate().GetReleaseNotesWithProgress(fromTag, toTag, onProgress)
}

// GetRecentCommits délègue la récupération des commits récents au client actif
func (b *BridgeClient) GetRecentCommits(limit int) (*models.CommitsResponse, error) {
	return b.activeDelegate().GetRecentCommits(limit)
}

// GetSprintReport délègue la génération du compte-rendu de sprint au client actif
func (b *BridgeClient) GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error) {
	return b.activeDelegate().GetSprintReport(sprintNumber, since, until, onProgress)
}

// GetSprintReportSync délègue la génération du compte-rendu de sprint (synchrone) au client actif
func (b *BridgeClient) GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error) {
	return b.activeDelegate().GetSprintReportSync(sprintNumber, since, until)
}

// PingOllama délègue le ping du serveur Ollama au client actif
func (b *BridgeClient) PingOllama() (*models.PingResponse, error) {
	return b.activeDelegate().PingOllama()
}

// SaveMarkdownFile délègue la sauvegarde locale au client actif
func (b *BridgeClient) SaveMarkdownFile(relPath, content string) error {
	return b.activeDelegate().SaveMarkdownFile(relPath, content)
}

// GetConfig lit la configuration depuis le fichier .env de l'application
func (b *BridgeClient) GetConfig() (*models.ConfigResponse, error) {
	cfg := LoadConfigFromEnv(b.appRoot, b.IsMock())
	if b.forceMockInterface {
		cfg.MockInterface = true
	}
	if b.forceMockIA {
		cfg.MockAI = true
	}
	cfg.DockerLLM = b.IsDockerLLM()
	return cfg, nil
}

// SaveConfig persiste la nouvelle configuration dans le .env applicatif et actualise l'état du client.
func (b *BridgeClient) SaveConfig(baseURL, model string, timeout float64, mockInterface bool, mockAI ...bool) (*models.ActionResult, error) {
	return b.SaveConfigWithDockerLLM(baseURL, model, timeout, mockInterface, b.IsDockerLLM(), mockAI...)
}

// SaveConfigWithDockerLLM persiste la configuration avec l'option USE_DOCKER_LLM explicite.
func (b *BridgeClient) SaveConfigWithDockerLLM(baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAI ...bool) (*models.ActionResult, error) {
	envPath := FindAppEnvPath(b.appRoot)
	if err := WriteEnvFileWithDockerLLM(envPath, baseURL, model, timeout, mockInterface, dockerLLM, mockAI...); err != nil {
		return nil, fmt.Errorf("impossible d'écrire dans le fichier .env applicatif : %w", err)
	}

	// Met à jour dynamiquement le mode si pas forcé par le flag --mockInterface
	if !b.forceMockInterface {
		b.isMock = mockInterface
	}
	b.isDockerLLM = dockerLLM
	// Aligne aussi la variable d'environnement du processus : sans cela, une
	// valeur USE_DOCKER_LLM héritée du shell pourrait continuer à être transmise
	// au backend Python alors que l'utilisateur vient de désactiver le mode.
	if !b.forceDockerLLM {
		_ = os.Setenv("USE_DOCKER_LLM", fmt.Sprintf("%t", dockerLLM))
	}
	if !b.forceMockIA && len(mockAI) > 0 {
		_ = os.Setenv("MOCK_AI", fmt.Sprintf("%t", mockAI[0]))
	}

	// Si en mode réel, tenter de notifier le backend Python
	if !b.IsMock() {
		_, _ = b.realClient.runPythonCommand(
			"--action", "save-config",
			"--base-url", baseURL,
			"--model", model,
			"--timeout", fmt.Sprintf("%f", timeout),
		)
	}

	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Configuration sauvegardée dans %s (USE_DOCKER_LLM=%t).", filepath.Base(envPath), b.IsDockerLLM()),
	}, nil
}

// DockerOllamaStatus interroge l'état du conteneur Ollama via le client actif.
// En mode mock, l'état est simulé et aucune commande Docker n'est exécutée.
func (b *BridgeClient) DockerOllamaStatus() (*models.DockerStatusResponse, error) {
	return b.activeDelegate().DockerOllamaStatus()
}

// StartDockerOllama lance le conteneur Ollama via docker compose en déléguant
// au client actif : le mode mock reste ainsi totalement isolé du système hôte.
func (b *BridgeClient) StartDockerOllama() (*models.ActionResult, error) {
	return b.activeDelegate().StartDockerOllama()
}

// StopDockerOllama arrête le conteneur Ollama via docker compose en déléguant
// au client actif (no-op en mode mock).
func (b *BridgeClient) StopDockerOllama() (*models.ActionResult, error) {
	return b.activeDelegate().StopDockerOllama()
}

// StopDockerOllamaWithVolumes arrête le conteneur Ollama via docker compose,
// avec suppression optionnelle des volumes (-v).
func (b *BridgeClient) StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error) {
	return b.activeDelegate().StopDockerOllamaWithVolumes(removeVolumes)
}

// RestartDockerOllama redémarre le conteneur Ollama via docker compose.
func (b *BridgeClient) RestartDockerOllama() (*models.ActionResult, error) {
	return b.activeDelegate().RestartDockerOllama()
}

// GetDockerLogs récupère les journaux d'exécution du conteneur Ollama.
func (b *BridgeClient) GetDockerLogs(tailLines int) (*models.DockerLogsResponse, error) {
	return b.activeDelegate().GetDockerLogs(tailLines)
}

// BuildForcedTypeFeedback construit la consigne de feedback respectant le motif attendu par le LLM (carte #58 / #42).
func BuildForcedTypeFeedback(chosenType, comment string) string {
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return fmt.Sprintf("type: %s", chosenType)
	}
	return fmt.Sprintf("type: %s. %s", chosenType, comment)
}

// ListConflicts délègue la liste des fichiers en conflit au client actif.
func (b *BridgeClient) ListConflicts() (*models.ConflictListResponse, error) {
	return b.activeDelegate().ListConflicts()
}

// ResolveConflict délègue la proposition de résolution IA (sans écriture) au client actif.
func (b *BridgeClient) ResolveConflict(filePath string) (*models.ConflictResolution, error) {
	return b.activeDelegate().ResolveConflict(filePath)
}

// ResolveConflictWithProgress délègue la proposition de résolution IA avec remontée temps réel (tokens/durée).
func (b *BridgeClient) ResolveConflictWithProgress(filePath string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	return b.activeDelegate().ResolveConflictWithProgress(filePath, onProgress)
}

// ApplyConflict délègue l'écriture d'une résolution validée au client actif.
func (b *BridgeClient) ApplyConflict(filePath, resolvedContent string) (*models.ActionResult, error) {
	return b.activeDelegate().ApplyConflict(filePath, resolvedContent)
}

// TakeSide délègue la résolution « garder une version entière » au client actif.
func (b *BridgeClient) TakeSide(filePath, side string) (*models.ActionResult, error) {
	return b.activeDelegate().TakeSide(filePath, side)
}

// AbortOperation délègue l'annulation de l'opération en cours au client actif.
func (b *BridgeClient) AbortOperation() (*models.ActionResult, error) {
	return b.activeDelegate().AbortOperation()
}

// ListBranches délègue la liste des branches intégrables au client actif.
func (b *BridgeClient) ListBranches() (*models.BranchListResponse, error) {
	return b.activeDelegate().ListBranches()
}

// AnalyzeIntegration délègue l'analyse (sans modification) d'une intégration au client actif.
func (b *BridgeClient) AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error) {
	return b.activeDelegate().AnalyzeIntegration(target)
}

// Integrate délègue le merge / rebase de target dans la branche courante au client actif.
func (b *BridgeClient) Integrate(target, strategy string) (*models.IntegrationResult, error) {
	return b.activeDelegate().Integrate(target, strategy)
}

// ContinueRebase délègue la poursuite du rebase en cours au client actif.
func (b *BridgeClient) ContinueRebase() (*models.IntegrationResult, error) {
	return b.activeDelegate().ContinueRebase()
}

// ListPRBranches délègue la liste des branches candidates pour une PR au client actif.
func (b *BridgeClient) ListPRBranches() (*models.PRBranchesResponse, error) {
	return b.activeDelegate().ListPRBranches()
}

// GeneratePR délègue la génération du titre et de la description de PR au client actif.
func (b *BridgeClient) GeneratePR(baseBranch, feedback string) (*models.PRProposal, error) {
	return b.activeDelegate().GeneratePR(baseBranch, feedback)
}

// GeneratePRWithProgress délègue la génération de PR avec remontée temps réel.
func (b *BridgeClient) GeneratePRWithProgress(baseBranch, feedback string, onProgress func(models.GenerationProgress)) (*models.PRProposal, error) {
	return b.activeDelegate().GeneratePRWithProgress(baseBranch, feedback, onProgress)
}

// CreatePR délègue la création de la Pull Request sur GitHub au client actif.
func (b *BridgeClient) CreatePR(req models.CreatePRRequest) (*models.CreatePRResponse, error) {
	return b.activeDelegate().CreatePR(req)
}

// ListReviewTargets délègue la liste des PRs ouvertes et branches disponibles.
func (b *BridgeClient) ListReviewTargets() (*models.ReviewTargetsResponse, error) {
	return b.activeDelegate().ListReviewTargets()
}

// GeneratePRReview délègue la génération d'une review IA.
func (b *BridgeClient) GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error) {
	return b.activeDelegate().GeneratePRReview(opts)
}

// GeneratePRReviewWithProgress délègue la génération avec progression en direct.
func (b *BridgeClient) GeneratePRReviewWithProgress(opts models.PRReviewOptions, onProgress func(models.GenerationProgress)) (*models.PRReviewResult, error) {
	return b.activeDelegate().GeneratePRReviewWithProgress(opts, onProgress)
}

// PublishPRReview délègue la publication explicitement demandée d'une review.
func (b *BridgeClient) PublishPRReview(prNumber int, verdict, body string) (*models.ActionResult, error) {
	return b.activeDelegate().PublishPRReview(prNumber, verdict, body)
}
