package bridge

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gitelligence-bridge/models"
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

	// gen permet d'interrompre une génération simulée, comme en mode réel.
	gen generationCanceller

	// Champs de surcharge pour les tests unitaires
	CustomRepoStatus     *models.RepoStatus
	CustomDiff           *models.DiffResponse
	CustomCommitProposal *models.CommitProposal
	CustomReleaseNotes   *models.ReleaseNotesResponse
	CustomCommits        *models.CommitsResponse
	CustomPing           *models.PingResponse
	CustomPRBranches     *models.PRBranchesResponse
	CustomPRProposal     *models.PRProposal
	CustomCreatePR       *models.CreatePRResponse
	CustomError          error

	// État simulé des conflits : un merge de démonstration, initialisé au
	// premier appel de ListConflicts, que les résolutions vident au fur et à
	// mesure. CustomConflicts permet aux tests d'imposer un autre état.
	CustomConflicts   *models.ConflictListResponse
	conflictsLoaded   bool
	conflictOperation string
	conflictFiles     []models.ConflictFile
}

const mockMergeMessage = "Merge branch 'feature/oauth' into interface-cli"

// mockConflictSections renvoie les sections simulées d'un fichier texte en conflit.
func mockConflictSections() []models.ConflictSection {
	return []models.ConflictSection{
		{
			SectionIndex: 0,
			StartLine:    12,
			EndLine:      18,
			Ours:         "def login(user):\n    return authenticate(user, timeout=30)\n",
			Theirs:       "def login(user, token=None):\n    return authenticate(user, token=token)\n",
			ResolvedCode: "def login(user, token=None):\n    return authenticate(user, token=token, timeout=30)\n",
			Explanation:  "Garde le paramètre token de la branche entrante et le timeout de la branche courante.",
		},
	}
}

func (m *MockClient) loadConflicts() {
	if m.conflictsLoaded {
		return
	}
	m.conflictsLoaded = true
	if m.CustomConflicts != nil {
		m.conflictOperation = m.CustomConflicts.Operation
		m.conflictFiles = append([]models.ConflictFile(nil), m.CustomConflicts.Conflicts...)
		return
	}
	m.conflictOperation = "merge"
	m.conflictFiles = []models.ConflictFile{
		{Path: "src/auth/login.py", ConflictType: "both_modified", ResolutionSupported: true, SectionCount: 1},
		{Path: "assets/logo.png", ConflictType: "both_modified", IsBinary: true, Reason: "fichier binaire"},
		{Path: "docs/old_api.md", ConflictType: "deleted_by_them", Reason: "fichier supprimé d'un côté et modifié de l'autre"},
	}
}

func (m *MockClient) removeConflict(filePath string) bool {
	for i, f := range m.conflictFiles {
		if f.Path == filePath {
			m.conflictFiles = append(m.conflictFiles[:i], m.conflictFiles[i+1:]...)
			return true
		}
	}
	return false
}

// ListConflicts renvoie le merge simulé et les fichiers encore en conflit.
func (m *MockClient) ListConflicts() (*models.ConflictListResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.loadConflicts()
	m.sleep(200 * time.Millisecond)
	inProgress := m.conflictOperation != "" && m.conflictOperation != "none"
	msg := ""
	if inProgress {
		msg = mockMergeMessage
		if m.CustomConflicts != nil {
			msg = m.CustomConflicts.MergeMessage
		}
	}
	op := m.conflictOperation
	if op == "" {
		op = "none"
	}
	return &models.ConflictListResponse{
		Success:      true,
		Operation:    op,
		InProgress:   inProgress,
		MergeMessage: msg,
		Conflicts:    append([]models.ConflictFile(nil), m.conflictFiles...),
	}, nil
}

// ResolveConflict simule une proposition IA, sans rien écrire.
func (m *MockClient) ResolveConflict(filePath string) (*models.ConflictResolution, error) {
	return m.ResolveConflictWithProgress(filePath, nil)
}

// ResolveConflictWithProgress simule la proposition IA avec progression temps réel.
func (m *MockClient) ResolveConflictWithProgress(filePath string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	ctx, done := m.gen.begin()
	defer done()

	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.loadConflicts()
	for _, f := range m.conflictFiles {
		if f.Path != filePath {
			continue
		}
		if !f.ResolutionSupported {
			return nil, fmt.Errorf("résolution assistée impossible pour '%s' : %s", filePath, f.Reason)
		}
		metrics, err := m.simulateGenerationStream(ctx, "mock-ia", 420, 38, 96, 1200*time.Millisecond, onProgress)
		if err != nil {
			return nil, err
		}
		sections := mockConflictSections()
		return &models.ConflictResolution{
			Success:             true,
			FilePath:            filePath,
			Sections:            sections,
			ResolvedFullContent: "from auth import authenticate\n\n\n" + sections[0].ResolvedCode,
			Metrics:             metrics,
		}, nil
	}
	return nil, fmt.Errorf("'%s' n'est pas un fichier en conflit dans ce dépôt", filePath)
}

// ApplyConflict simule l'écriture d'une résolution validée.
func (m *MockClient) ApplyConflict(filePath, resolvedContent string) (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.loadConflicts()
	if strings.Contains(resolvedContent, "<<<<<<<") || strings.Contains(resolvedContent, ">>>>>>>") {
		return nil, fmt.Errorf("le contenu proposé pour '%s' contient encore des marqueurs de conflit", filePath)
	}
	if !m.removeConflict(filePath) {
		return nil, fmt.Errorf("'%s' n'est pas un fichier en conflit dans ce dépôt", filePath)
	}
	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Résolution appliquée : '%s' est marqué comme résolu (simulation).", filePath),
	}, nil
}

// TakeSide simule la conservation d'une version entière du fichier.
func (m *MockClient) TakeSide(filePath, side string) (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.loadConflicts()
	if side != "ours" && side != "theirs" {
		return nil, fmt.Errorf("side doit valoir 'ours' ou 'theirs', reçu '%s'", side)
	}
	if m.conflictOperation == "rebase" {
		return nil, fmt.Errorf("pendant un rebase, ours et theirs sont inversés : résolvez ce fichier manuellement")
	}
	var target *models.ConflictFile
	for i := range m.conflictFiles {
		if m.conflictFiles[i].Path == filePath {
			target = &m.conflictFiles[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("'%s' n'est pas un fichier en conflit dans ce dépôt", filePath)
	}
	result := "kept"
	if (side == "ours" && target.ConflictType == "deleted_by_us") || (side == "theirs" && target.ConflictType == "deleted_by_them") {
		result = "deleted"
	}
	m.removeConflict(filePath)
	return &models.ActionResult{
		Success: true,
		Result:  result,
		Message: fmt.Sprintf("'%s' résolu (simulation, %s).", filePath, result),
	}, nil
}

// AbortOperation simule l'annulation de l'opération en cours.
func (m *MockClient) AbortOperation() (*models.ActionResult, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	m.loadConflicts()
	if m.conflictOperation == "" || m.conflictOperation == "none" {
		return nil, fmt.Errorf("aucune opération en cours à annuler")
	}
	op := m.conflictOperation
	m.conflictOperation = "none"
	m.conflictFiles = nil
	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("%s annulé : le dépôt est revenu à l'état d'avant l'opération (simulation).", op),
	}, nil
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

// CancelGeneration interrompt la génération simulée en cours, qui renvoie
// alors ErrGenerationCanceled. Renvoie false si rien n'était en cours.
func (m *MockClient) CancelGeneration() bool {
	return m.gen.cancelCurrent()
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

	status := &models.RepoStatus{
		IsGitRepo:     true,
		RepoPath:      m.repoRoot,
		Branch:        "interface-cli",
		StagedCount:   3,
		UnstagedCount: 1,
		Operation:     "none",
	}
	// Le merge simulé n'apparaît qu'une fois l'écran des conflits ouvert : le
	// reste du mode mock (commit, release notes) garde son comportement habituel.
	if m.conflictsLoaded && m.conflictOperation != "" && m.conflictOperation != "none" {
		status.Operation = m.conflictOperation
		status.ConflictCount = len(m.conflictFiles)
		status.MergeMessage = mockMergeMessage
	}
	return status, nil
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
	ctx context.Context,
	modelName string,
	promptTokens int,
	thinkingTokens int,
	outputTokens int,
	totalDelay time.Duration,
	onProgress func(models.GenerationProgress),
) (*models.GenerationMetrics, error) {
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
			// Attente interruptible : CancelGeneration doit répondre
			// immédiatement, même au milieu d'une étape simulée.
			select {
			case <-ctx.Done():
				return nil, ErrGenerationCanceled
			case <-time.After(stepDelay):
			}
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
	}, nil
}

// GenerateCommit renvoie une proposition de commit au format Conventional Commits.
func (m *MockClient) GenerateCommit(feedback string) (*models.CommitProposal, error) {
	return m.GenerateCommitWithProgress(feedback, nil)
}

// GenerateCommitWithProgress simule la génération d'un commit avec remontée temps réel.
func (m *MockClient) GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error) {
	ctx, done := m.gen.begin()
	defer done()

	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomCommitProposal != nil {
		return m.CustomCommitProposal, nil
	}

	metrics, err := m.simulateGenerationStream(ctx, "mock-ia", 312, 42, 64, 1400*time.Millisecond, onProgress)
	if err != nil {
		return nil, err
	}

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
	// Comme le vrai backend : un commit est refusé tant qu'il reste des
	// conflits, et il termine le merge simulé sinon.
	if m.conflictsLoaded && m.conflictOperation != "none" && m.conflictOperation != "" {
		if len(m.conflictFiles) > 0 {
			return &models.ActionResult{
				Success: false,
				Error:   fmt.Sprintf("%d fichier(s) encore en conflit : résolvez-les avant de commiter", len(m.conflictFiles)),
			}, nil
		}
		m.conflictOperation = "none"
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
	ctx, done := m.gen.begin()
	defer done()

	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomReleaseNotes != nil {
		return m.CustomReleaseNotes, nil
	}

	metrics, err := m.simulateGenerationStream(ctx, "mock-ia", 540, 56, 148, 1600*time.Millisecond, onProgress)
	if err != nil {
		return nil, err
	}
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

// GetSprintReport génère un sprint report simulé
func (m *MockClient) GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error) {
	return m.GetSprintReportSync(sprintNumber, since, until)
}

// GetSprintReportSync version synchrone pour le mock
func (m *MockClient) GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}

	m.sleep(500 * time.Millisecond)

	markdown := fmt.Sprintf("# Sprint #%d : Sprint simulé\n\n**Période** : %s -> %s\n\n## Objectifs du Sprint\n- Objectif simulé 1\n- Objectif simulé 2\n\n## User Stories réalisées\n| ID | User Story | Commits | Auteur(s) |\n|----|------------|---------|-----------|\n| US-1 | User story simulée | `abc1234` | Auteur Test |\n\n## Livrables / DoR & DoD\n| Livrable | Description | DoR | DoD |\n|----------|-------------|-----|-----|\n| Livrable simulé | Description simulée | Oui | Oui |\n\n## Métriques du Sprint\n- **Commits** : 3\n- **Auteurs** : Auteur Test\n- **Fichiers modifiés** : 5\n- **Lignes ajoutées** : +100\n- **Lignes supprimées** : -50\n", sprintNumber, since, until)

	return &models.SprintReportResponse{
		Success:      true,
		SprintNumber: sprintNumber,
		Since:        since,
		Until:        until,
		Markdown:     markdown,
		CommitCount:  3,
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
	return m.StopDockerOllamaWithVolumes(false)
}

// StopDockerOllamaWithVolumes arrête le conteneur Ollama en mode mock.
func (m *MockClient) StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error) {
	m.dockerRunning = false
	msg := "Mode mock : arrêt du conteneur Ollama simulé."
	if removeVolumes {
		msg = "Mode mock : arrêt du conteneur Ollama et suppression des volumes simulés."
	}
	return &models.ActionResult{
		Success: true,
		Message: msg,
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

// RestartDockerOllama redémarre le conteneur Ollama (opération no-op en mock).
func (m *MockClient) RestartDockerOllama() (*models.ActionResult, error) {
	m.dockerRunning = true
	return &models.ActionResult{
		Success: true,
		Message: "Mode mock : redémarrage du conteneur Ollama simulé.",
	}, nil
}

// GetDockerLogs renvoie des logs simulés réalistes du conteneur Ollama.
func (m *MockClient) GetDockerLogs(tailLines int) (*models.DockerLogsResponse, error) {
	if !m.dockerRunning {
		return &models.DockerLogsResponse{
			Success:   true,
			Logs:      "2026-11-18T15:30:00Z [docker] Conteneur gitelligence-ollama arrêté.\n2026-11-18T15:30:01Z [docker] En attente d'une commande de démarrage...",
			TailLines: tailLines,
			Running:   false,
		}, nil
	}

	mockLogs := `2026-11-18T15:30:00Z [entrypoint] Démarre le serveur Ollama en arrière-plan...
2026-11-18T15:30:01Z [entrypoint] Waiting for Ollama server... (1/30)
2026-11-18T15:30:02Z [ollama] Listening on 0.0.0.0:11434 (schema: http)
2026-11-18T15:30:02Z [ollama] GPU compute capability not detected, running CPU inference
2026-11-18T15:30:03Z [entrypoint] Ollama server is ready.
2026-11-18T15:30:03Z [entrypoint] Modèle configuré : gemma4:12b
2026-11-18T15:30:04Z [entrypoint] Model gemma4:12b already present.
2026-11-18T15:30:05Z [ollama] Health check passed: ollama list returned 0
2026-11-18T15:30:10Z [ollama] [GIN] 200 | 127.0.0.1 | GET /api/tags
2026-11-18T15:30:15Z [ollama] [GIN] 200 | 127.0.0.1 | POST /api/generate`

	return &models.DockerLogsResponse{
		Success:     true,
		Logs:        mockLogs,
		TailLines:   tailLines,
		Running:     true,
		ContainerID: "mock-container-ollama-84920",
	}, nil
}

// ListPRBranches renvoie une liste simulée de branches cibles pour une Pull Request.
func (m *MockClient) ListPRBranches() (*models.PRBranchesResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomPRBranches != nil {
		return m.CustomPRBranches, nil
	}
	m.sleep(150 * time.Millisecond)
	return &models.PRBranchesResponse{
		Success:         true,
		CurrentBranch:   "feat/pr-demo",
		IsPushed:        true,
		DefaultBase:     "dev",
		BaseBranches:    []string{"dev", "main"},
		GHAvailable:     true,
		GHAuthenticated: true,
	}, nil
}

// GeneratePR simule la génération d'une proposition de Pull Request.
func (m *MockClient) GeneratePR(baseBranch, feedback string) (*models.PRProposal, error) {
	return m.GeneratePRWithProgress(baseBranch, feedback, nil)
}

// GeneratePRWithProgress simule la génération d'une PR avec progression temps réel.
func (m *MockClient) GeneratePRWithProgress(baseBranch, feedback string, onProgress func(models.GenerationProgress)) (*models.PRProposal, error) {
	ctx, done := m.gen.begin()
	defer done()

	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomPRProposal != nil {
		return m.CustomPRProposal, nil
	}
	if strings.TrimSpace(baseBranch) == "" {
		baseBranch = "dev"
	}

	metrics, err := m.simulateGenerationStream(ctx, "mock-ia", 510, 42, 130, 1000*time.Millisecond, onProgress)
	if err != nil {
		return nil, err
	}

	title := "feat(pr): ajout de la génération automatique de Pull Request"
	if fb := strings.TrimSpace(feedback); fb != "" {
		title = fmt.Sprintf("feat(pr): %s", fb)
	}
	body := "## Contexte\n\n" +
		"Cette Pull Request simulée illustre la génération automatique de description.\n\n" +
		"## Changements clés\n\n" +
		"- Ajout du générateur de titre et de description Markdown.\n" +
		"- Exposition des actions backend et bridge Go.\n\n" +
		"## Tests et validation\n\n" +
		"- Tests unitaires Python et Go validés.\n\n" +
		"## Références\n\n" +
		"- Refs #134"

	return &models.PRProposal{
		Success:     true,
		Title:       title,
		Body:        body,
		BaseBranch:  baseBranch,
		HeadBranch:  "feat/pr-demo",
		CommitCount: 3,
		Metrics:     metrics,
	}, nil
}

// CreatePR simule la création d'une Pull Request sur GitHub.
func (m *MockClient) CreatePR(req models.CreatePRRequest) (*models.CreatePRResponse, error) {
	if m.CustomError != nil {
		return nil, m.CustomError
	}
	if m.CustomCreatePR != nil {
		return m.CustomCreatePR, nil
	}
	if strings.TrimSpace(req.Title) == "" {
		return nil, fmt.Errorf("le titre de la Pull Request ne peut pas être vide")
	}
	m.sleep(200 * time.Millisecond)
	url := "https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/999"
	return &models.CreatePRResponse{
		Success: true,
		URL:     url,
		Draft:   req.Draft,
		Message: fmt.Sprintf("Mode mock : Pull Request créée avec succès (%s).", url),
	}, nil
}
