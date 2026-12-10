package bridge

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"sae-git-bridge/models"
)

var forcedTypePattern = regexp.MustCompile(`(?i)(?:c'est|c'était|il faut que ce soit|je veux|je voudrais|mets(?: ça)?(?: en)?|type\s*[:=])\s*(?:un\s+|une\s+|du\s+|de\s+)?(feat|fix|chore|docs|refactor|test|perf|build|ci)\b`)

func extractForcedType(feedback string) string {
	matches := forcedTypePattern.FindAllStringSubmatch(feedback, -1)
	if len(matches) == 0 {
		return ""
	}
	typesFound := make(map[string]bool)
	for _, m := range matches {
		if len(m) > 1 {
			typesFound[strings.ToLower(m[1])] = true
		}
	}
	if len(typesFound) == 1 {
		for t := range typesFound {
			return t
		}
	}
	return ""
}

// MockClient fournit une implémentation de BackendClient pour les tests et le mode hors-ligne.
type MockClient struct {
	repoRoot      string
	appRoot       string
	SimulateDelay bool
	dockerRunning bool

	// Champs de surcharge pour les tests unitaires
	CustomRepoStatus     *models.RepoStatus
	CustomDiff           *models.DiffResponse
	CustomCommitProposal *models.CommitProposal
	CustomReleaseNotes   *models.ReleaseNotesResponse
	CustomCommits        *models.CommitsResponse
	CustomPing           *models.PingResponse
	CustomError          error
}

// NewMockClient instancie un client de test avec les données types du projet.
func NewMockClient(repoRoot string) *MockClient {
	return NewMockClientWithAppRoot(repoRoot, repoRoot)
}

// NewMockClientWithAppRoot instancie un client de test en séparant dépôt cible et application.
func NewMockClientWithAppRoot(repoRoot, appRoot string) *MockClient {
	if appRoot == "" {
		appRoot = repoRoot
	}
	return &MockClient{
		repoRoot:      repoRoot,
		appRoot:       appRoot,
		SimulateDelay: true,
	}
}

func (m *MockClient) sleep(d time.Duration) {
	if m.SimulateDelay {
		time.Sleep(d)
	}
}

// IsMock indique si le mode démo / test est actif.
func (m *MockClient) IsMock() bool {
	return true
}

// GetRepoStatus renvoie l'état du dépôt Git.
func (m *MockClient) GetRepoStatus() (*models.RepoStatus, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomRepoStatus != nil {
		return m.CustomRepoStatus, nil
	}

	return &models.RepoStatus{
		IsGitRepo:     true,
		RepoPath:      m.repoRoot,
		Branch:        "interface-cli",
		StagedCount:   3,
		UnstagedCount: 1,
	}, nil
}

// GetDiff renvoie les fichiers indexés et les indicateurs de filtrage.
func (m *MockClient) GetDiff() (*models.DiffResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomDiff != nil {
		return m.CustomDiff, nil
	}

	m.sleep(200 * time.Millisecond)
	return &models.DiffResponse{
		Success:     true,
		StagedCount: 3,
		Files: []models.DiffFile{
			{
				Path:             "src/auth/login.py",
				Status:           "M",
				Added:            24,
				Removed:          3,
				Binary:           false,
				HasSecretsMasked: false,
			},
			{
				Path:             "src/auth/token_vault.py",
				Status:           "A",
				Added:            58,
				Removed:          0,
				Binary:           false,
				HasSecretsMasked: true, // Données sensibles masquées
			},
			{
				Path:             "assets/banner.png",
				Status:           "A",
				Added:            0,
				Removed:          0,
				Binary:           true, // Fichier binaire exclu
				HasSecretsMasked: false,
			},
		},
	}, nil
}

// StageAll indexe l'ensemble des modifications locales.
func (m *MockClient) StageAll() (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.sleep(300 * time.Millisecond)
	return &models.ActionResult{
		Success: true,
		Message: "Tous les fichiers ont été indexés (git add -A)",
	}, nil
}

// simulateGenerationStream simule une inférence progressive avec tokens et chronomètre.
func (m *MockClient) simulateGenerationStream(
	modelName string,
	promptTokens int,
	thinkingTokens int,
	outputTokens int,
	totalDelay time.Duration,
	onProgress func(models.GenerationProgress),
) *models.GenerationMetrics {
	start := time.Now()
	type stepSpec struct {
		phase     string
		thinking  int
		output    int
		estimated bool
	}
	steps := []stepSpec{
		{phase: "prompt", thinking: 0, output: 0, estimated: true},
		{phase: "thinking", thinking: thinkingTokens / 3, output: 0, estimated: true},
		{phase: "thinking", thinking: (thinkingTokens * 2) / 3, output: 0, estimated: true},
		{phase: "thinking", thinking: thinkingTokens, output: 0, estimated: true},
		{phase: "generating", thinking: thinkingTokens, output: outputTokens / 4, estimated: true},
		{phase: "generating", thinking: thinkingTokens, output: (outputTokens * 2) / 4, estimated: true},
		{phase: "generating", thinking: thinkingTokens, output: (outputTokens * 3) / 4, estimated: true},
		{phase: "generating", thinking: thinkingTokens, output: outputTokens, estimated: false},
	}

	if m.SimulateDelay {
		stepDelay := totalDelay / time.Duration(len(steps))
		for _, s := range steps {
			m.sleep(stepDelay)
			if onProgress != nil {
				elapsed := time.Since(start)
				completion := s.thinking + s.output
				tps := 0.0
				if completion > 0 && elapsed > 0 {
					tps = float64(completion) / elapsed.Seconds()
				}
				onProgress(models.GenerationProgress{
					Event:            "progress",
					Phase:            s.phase,
					Model:            modelName,
					Attempt:          1,
					PromptTokens:     promptTokens,
					CompletionTokens: completion,
					TotalTokens:      promptTokens + completion,
					ThinkingTokens:   s.thinking,
					OutputTokens:     s.output,
					ElapsedMs:        elapsed.Milliseconds(),
					TokensPerSecond:  tps,
					PromptEstimated:  s.estimated,
				})
			}
		}
	} else if onProgress != nil {
		completion := thinkingTokens + outputTokens
		onProgress(models.GenerationProgress{
			Event:            "progress",
			Phase:            "generating",
			Model:            modelName,
			Attempt:          1,
			PromptTokens:     promptTokens,
			CompletionTokens: completion,
			TotalTokens:      promptTokens + completion,
			ThinkingTokens:   thinkingTokens,
			OutputTokens:     outputTokens,
			ElapsedMs:        0,
			TokensPerSecond:  0,
			PromptEstimated:  false,
		})
	}

	elapsedMs := time.Since(start).Milliseconds()
	completionTotal := thinkingTokens + outputTokens
	tps := 0.0
	if elapsedMs > 0 {
		tps = float64(completionTotal) / (float64(elapsedMs) / 1000.0)
	}
	return &models.GenerationMetrics{
		Model:            modelName,
		PromptTokens:     promptTokens,
		CompletionTokens: completionTotal,
		TotalTokens:      promptTokens + completionTotal,
		ThinkingTokens:   thinkingTokens,
		OutputTokens:     outputTokens,
		DurationMs:       elapsedMs,
		TokensPerSecond:  tps,
		Attempts:         1,
	}
}

// GenerateCommit renvoie une proposition de commit au format Conventional Commits.
func (m *MockClient) GenerateCommit(feedback string) (*models.CommitProposal, error) {
	return m.GenerateCommitWithProgress(feedback, nil)
}

// GenerateCommitWithProgress simule la génération d'un commit avec remontée temps réel.
func (m *MockClient) GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomCommitProposal != nil {
		return m.CustomCommitProposal, nil
	}

	metrics := m.simulateGenerationStream("mock-ia", 312, 42, 64, 1400*time.Millisecond, onProgress)

	commitType := "refactor"
	if forced := extractForcedType(feedback); forced != "" {
		commitType = forced
	}

	if strings.TrimSpace(feedback) != "" {
		return &models.CommitProposal{
			Success:      true,
			Type:         commitType,
			Scope:        "auth",
			Subject:      "simplification du flux d'authentification et masquage des secrets",
			Body:         fmt.Sprintf("Ajusté suite à la consigne : \"%s\".\nRevue des fonctions de token et séparation des couches.", feedback),
			RawFormatted: fmt.Sprintf("%s(auth): simplification du flux d'authentification et masquage des secrets", commitType),
			Metrics:      metrics,
		}, nil
	}

	return &models.CommitProposal{
		Success:      true,
		Type:         "feat",
		Scope:        "auth",
		Subject:      "ajout de l'authentification OAuth2 sécurisée",
		Body:         "Intègre la gestion des jetons d'accès et filtre automatiquement les variables d'environnement sensibles.",
		RawFormatted: "feat(auth): ajout de l'authentification OAuth2 sécurisée\n\nIntègre la gestion des jetons d'accès et filtre automatiquement les variables d'environnement sensibles.",
		Metrics:      metrics,
	}, nil
}

// ApplyCommit applique le commit sur la branche courante.
func (m *MockClient) ApplyCommit(message string) (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.sleep(400 * time.Millisecond)
	return &models.ActionResult{
		Success: true,
		Sha:     "7a9e2f4",
		Message: "Commit appliqué avec succès sur la branche courante.",
	}, nil
}

// Push envoie les modifications vers la branche distante.
func (m *MockClient) Push() (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.sleep(800 * time.Millisecond)
	return &models.ActionResult{
		Success: true,
		Message: "Modifications poussées avec succès vers origin/interface-cli.",
	}, nil
}

// GetReleaseNotes synthétise les notes de version Markdown entre deux tags.
func (m *MockClient) GetReleaseNotes(fromTag, toTag string) (*models.ReleaseNotesResponse, error) {
	return m.GetReleaseNotesWithProgress(fromTag, toTag, nil)
}

// GetReleaseNotesWithProgress simule la génération de release notes avec progression temps réel.
func (m *MockClient) GetReleaseNotesWithProgress(fromTag, toTag string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomReleaseNotes != nil {
		return m.CustomReleaseNotes, nil
	}

	metrics := m.simulateGenerationStream("mock-ia", 540, 56, 148, 1600*time.Millisecond, onProgress)
	md := fmt.Sprintf(`# Release Notes (%s ➔ %s)
Date : %s

### 🚀 Nouveautés (Features)
- **feat(cli)**: interface utilisateur interactive en Go avec moteur ANSI TrueColor.
- **feat(auth)**: support du renouvellement automatique des sessions OAuth2.

### 🐛 Corrections de bogues (Fixes)
- **fix(git)**: filtrage et masquage strict des clés API et fichiers .env sensibles.
- **fix(parser)**: exclusion propre des fichiers binaires du calcul de diff.

### 📚 Documentation & Maintenance
- **docs**: mise à jour des guides d'architecture et du Trello d'équipe.
`, fromTag, toTag, time.Now().Format("2006-01-02"))

	return &models.ReleaseNotesResponse{
		Success:     true,
		FromTag:     fromTag,
		ToTag:       toTag,
		Markdown:    md,
		CommitCount: 14,
		Metrics:     metrics,
	}, nil
}

// GetRecentCommits renvoie une liste simulée de commits pour l'interface de sélection
func (m *MockClient) GetRecentCommits(limit int) (*models.CommitsResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomCommits != nil {
		return m.CustomCommits, nil
	}

	m.sleep(200 * time.Millisecond)

	mockCommits := []models.CommitItem{
		{Sha: "02b90a2", Message: "fix(cli): fiabiliser la saisie utilisateur et restructurer le flux", Author: "Maxence", Date: "2026-10-16", Tag: "HEAD"},
		{Sha: "76f5c21", Message: "feat(cli): masquer et interdire la validation en cas d'erreur", Author: "Maxence", Date: "2026-10-16"},
		{Sha: "10fd08c", Message: "refactor(cli): supprimer la fonction obsolète PrintError", Author: "Maxence", Date: "2026-10-16"},
		{Sha: "b171f48", Message: "refactor: renommer l'application et l'interface en gitelligence", Author: "Maxence", Date: "2026-10-14", Tag: "v1.1.0"},
		{Sha: "752dd9c", Message: "feat(cli): restreindre les options de mock derrière un flag dev", Author: "Maxence", Date: "2026-10-13"},
		{Sha: "ec99b12", Message: "refactor(config): supprimer le paramètre langue de la configuration", Author: "Maxence", Date: "2026-10-12"},
		{Sha: "d4ef987", Message: "Ajout du sprint N°5  (#41)", Author: "Maxence", Date: "2026-10-12"},
		{Sha: "8af691d", Message: "feat(llm-client): force deterministiquement le type Conventional Commit", Author: "Enzo", Date: "2026-10-12", Tag: "v1.0.0"},
		{Sha: "63cdd60", Message: "ci: retire l'activation auto de Pages (scope admin)", Author: "Dorian", Date: "2026-10-12"},
		{Sha: "ca5118e", Message: "Merge branch 'main' into dev", Author: "Dorian", Date: "2026-10-09"},
	}

	if limit > 0 && limit < len(mockCommits) {
		mockCommits = mockCommits[:limit]
	}

	return &models.CommitsResponse{
		Success: true,
		Commits: mockCommits,
	}, nil
}

// GetConfig lit la configuration actuelle depuis le fichier .env applicatif.
func (m *MockClient) GetConfig() (*models.ConfigResponse, error) {
	return LoadConfigFromEnv(m.appRoot, true), nil
}

// SaveConfig met à jour le fichier .env applicatif.
func (m *MockClient) SaveConfig(baseURL, model string, timeout float64, mockInterface bool, mockAI ...bool) (*models.ActionResult, error) {
	envPath := FindAppEnvPath(m.appRoot)
	if err := WriteEnvFile(envPath, baseURL, model, timeout, mockInterface, mockAI...); err != nil {
		return nil, fmt.Errorf("impossible d'écrire dans le fichier .env applicatif : %w", err)
	}

	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Configuration sauvegardée dans %s.", filepath.Base(envPath)),
	}, nil
}

// PingOllama vérifie la joignabilité du serveur Ollama.
func (m *MockClient) PingOllama() (*models.PingResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomPing != nil {
		return m.CustomPing, nil
	}

	m.sleep(500 * time.Millisecond)
	return &models.PingResponse{
		Success:   true,
		Reachable: true,
		LatencyMs: 42,
		InstalledModels: []string{
			"gemma4:26b",
			"gemma4:12b",
			"mistral:latest",
			"codellama:7b",
		},
	}, nil
}

// SaveMarkdownFile enregistre le fichier Markdown exporté dans le dépôt, à un
// chemin relatif à sa racine, en créant les dossiers intermédiaires.
func (m *MockClient) SaveMarkdownFile(relPath, content string) error {
	return writeFileInRepo(m.repoRoot, relPath, content)
}

// IsDockerLLM indique si le mode Docker LLM est actif (toujours false en mock).
func (m *MockClient) IsDockerLLM() bool {
	return false
}

// DockerOllamaStatus renvoie l'état simulé du conteneur Ollama.
func (m *MockClient) DockerOllamaStatus() (*models.DockerStatusResponse, error) {
	return &models.DockerStatusResponse{
		Success: true,
		Running: m.dockerRunning,
	}, nil
}

// StartDockerOllama lance le conteneur Ollama (opération no-op en mock).
func (m *MockClient) StartDockerOllama() (*models.ActionResult, error) {
	m.dockerRunning = true
	return &models.ActionResult{
		Success: true,
		Message: "Mode mock : démarrage du conteneur Ollama simulé.",
	}, nil
}

// StopDockerOllama arrête le conteneur Ollama (opération no-op en mock).
func (m *MockClient) StopDockerOllama() (*models.ActionResult, error) {
	m.dockerRunning = false
	return &models.ActionResult{
		Success: true,
		Message: "Mode mock : arrêt du conteneur Ollama simulé.",
	}, nil
}

// SaveConfigWithDockerLLM persiste la configuration avec l'option USE_DOCKER_LLM (mock).
func (m *MockClient) SaveConfigWithDockerLLM(baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAI ...bool) (*models.ActionResult, error) {
	envPath := FindAppEnvPath(m.appRoot)
	if err := WriteEnvFileWithDockerLLM(envPath, baseURL, model, timeout, mockInterface, dockerLLM, mockAI...); err != nil {
		return nil, fmt.Errorf("impossible d'écrire dans le fichier .env applicatif : %w", err)
	}
	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Configuration sauvegardée dans %s (USE_DOCKER_LLM=%t).", filepath.Base(envPath), dockerLLM),
	}, nil
}
