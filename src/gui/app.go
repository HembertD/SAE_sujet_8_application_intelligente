package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	stdRuntime "runtime"
	"strings"
	"sync"
	"time"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-bridge/notifications"
)

// ConflictFilePreview transporte le contenu brut d'un fichier en conflit pour l'affichage type VS Code.
type ConflictFilePreview struct {
	Success   bool   `json:"success"`
	FilePath  string `json:"file_path"`
	Content   string `json:"content"`
	IsBinary  bool   `json:"is_binary"`
	Truncated bool   `json:"truncated"`
	Error     string `json:"error,omitempty"`
}

// GenerationProgressEvent associe un événement de progression LLM à son contexte UI (commit, release-notes, sprint-report, conflict).
type GenerationProgressEvent struct {
	Kind string `json:"kind"`
	models.GenerationProgress
}

// App structure centrale orchestrant l'application Wails et le pontage vers le backend Python.
type App struct {
	ctx                context.Context
	repoRoot           string
	appRoot            string
	devMode            bool
	forceMockInterface bool
	forceMockIA        bool
	forceDockerLLM     bool
	client             bridge.BackendClient
	mu                 sync.RWMutex

	progressMu   sync.RWMutex
	lastProgress *GenerationProgressEvent
	progressSubs map[chan GenerationProgressEvent]struct{}
}

// NewApp instancie une nouvelle structure d'application Wails avec les paramètres spécifiés.
func NewApp(repoRoot, appRoot string, devMode, forceMockInterface, forceMockIA, forceDockerLLM bool) *App {
	app := &App{
		repoRoot:           repoRoot,
		appRoot:            appRoot,
		devMode:            devMode,
		forceMockInterface: forceMockInterface,
		forceMockIA:        forceMockIA,
		forceDockerLLM:     forceDockerLLM,
		progressSubs:       make(map[chan GenerationProgressEvent]struct{}),
	}
	app.initClient()
	return app
}

// startup est appelé par Wails au démarrage du cycle de vie de l'application.
func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	appRoot := a.appRoot
	a.mu.Unlock()
	notifications.SetNotificationsEnabled(bridge.ReadEnableNotificationsFromEnv(appRoot))
}

// initClient initialise ou réinitialise le BackendClient en fonction du dépôt actuel.
func (a *App) initClient() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initClientLocked()
}

// initClientLocked réinitialise a.client ; l'appelant doit détenir a.mu.Lock().
func (a *App) initClientLocked() {
	if a.appRoot == "" {
		a.appRoot = bridge.FindAppRoot()
	}
	a.client = bridge.NewBackendClientWithAppRoot(
		a.repoRoot,
		a.appRoot,
		a.forceMockInterface,
		a.forceMockIA,
		a.forceDockerLLM,
	)
}

// emitProgress enregistre la progression temps réel et la diffuse au frontend (Wails + abonnés SSE).
func (a *App) emitProgress(kind string, p models.GenerationProgress) {
	ev := GenerationProgressEvent{
		Kind:               kind,
		GenerationProgress: p,
	}
	a.progressMu.Lock()
	evCopy := ev
	a.lastProgress = &evCopy
	for ch := range a.progressSubs {
		select {
		case ch <- ev:
		default:
		}
	}
	a.progressMu.Unlock()

	a.emitWailsEvent("generation:progress", ev)
}

// subscribeProgress enregistre un canal d'écoute pour les événements SSE de progression.
func (a *App) subscribeProgress() (chan GenerationProgressEvent, func()) {
	ch := make(chan GenerationProgressEvent, 16)
	a.progressMu.Lock()
	if a.progressSubs == nil {
		a.progressSubs = make(map[chan GenerationProgressEvent]struct{})
	}
	a.progressSubs[ch] = struct{}{}
	a.progressMu.Unlock()

	unsubscribe := func() {
		a.progressMu.Lock()
		delete(a.progressSubs, ch)
		close(ch)
		a.progressMu.Unlock()
	}
	return ch, unsubscribe
}

// GetGenerationProgress renvoie le dernier événement de progression LLM reçu (ou nil).
func (a *App) GetGenerationProgress() *GenerationProgressEvent {
	a.progressMu.RLock()
	defer a.progressMu.RUnlock()
	if a.lastProgress == nil {
		return nil
	}
	cp := *a.lastProgress
	return &cp
}

// ChooseDirectory ouvre un sélecteur natif de répertoire du système d'exploitation.
func (a *App) ChooseDirectory() (string, error) {
	return a.browseDirectoryDialog()
}

// SetTargetRepo modifie le dépôt cible analysé et réinitialise le client de pontage.
func (a *App) SetTargetRepo(repoPath string) (*models.RepoStatus, error) {
	if repoPath == "" {
		return nil, fmt.Errorf("chemin de dépôt vide")
	}
	a.mu.Lock()
	a.repoRoot = repoPath
	a.initClientLocked()
	a.mu.Unlock()
	return a.GetRepoStatus()
}

// GetTargetRepo renvoie le chemin du dépôt Git actuellement analysé.
func (a *App) GetTargetRepo() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.repoRoot
}

// GetAppRoot renvoie le chemin de la racine de l'application Gitelligence.
func (a *App) GetAppRoot() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.appRoot
}

// IsDevMode indique si le mode développeur est actif.
func (a *App) IsDevMode() bool {
	return a.devMode
}

// GetRepoStatus interroge l'état du dépôt Git courant.
func (a *App) GetRepoStatus() (*models.RepoStatus, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.GetRepoStatus()
}

// GetDiff récupère la liste des fichiers modifiés et les patchs de diff.
func (a *App) GetDiff() (*models.DiffResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.GetDiff()
}

// StageAll indexe l'ensemble des modifications dans le staging area Git (git add -A).
func (a *App) StageAll() (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.StageAll()
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Tous les fichiers ont été indexés (git add -A)")
	}
	return res, err
}

// CancelGeneration interrompt immédiatement la génération LLM en cours.
// Renvoie false si aucune génération n'était active.
func (a *App) CancelGeneration() bool {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return false
	}
	return client.CancelGeneration()
}

// GenerateCommit sollicite le backend et le LLM pour générer une proposition Conventional Commits.
func (a *App) GenerateCommit(feedback string) (*models.CommitProposal, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}

	// Vérification de l'index Git : ne jamais indexer silencieusement (git add -A) sans action explicite.
	status, err := client.GetRepoStatus()
	if err == nil && status != nil {
		if status.StagedCount == 0 && status.UnstagedCount > 0 {
			errUnstaged := fmt.Errorf("aucune modification indexée : utilisez d'abord le bouton « Tout indexer (git add -A) » avant de générer le commit")
			notifications.NotifyCommitGenerated(false, errUnstaged.Error())
			return nil, errUnstaged
		} else if status.StagedCount == 0 && status.UnstagedCount == 0 {
			errEmpty := fmt.Errorf("aucune modification détectée dans le dépôt (ni indexée, ni non-indexée)")
			notifications.NotifyCommitGenerated(false, errEmpty.Error())
			return nil, errEmpty
		}
	}

	proposal, err := client.GenerateCommitWithProgress(feedback, func(p models.GenerationProgress) {
		a.emitProgress("commit", p)
	})
	if err != nil {
		if !errors.Is(err, bridge.ErrGenerationCanceled) {
			notifications.NotifyCommitGenerated(false, err.Error())
		}
		return nil, err
	}
	if proposal != nil && !proposal.Success {
		notifications.NotifyCommitGenerated(false, proposal.Error)
	} else {
		notifications.NotifyCommitGenerated(true)
	}
	return proposal, nil
}

// ImposeCommitType régénère une proposition de commit en imposant un type Conventional Commit strict (comme l'option [T] du CLI).
func (a *App) ImposeCommitType(chosenType string, comment string) (*models.CommitProposal, error) {
	feedback := bridge.BuildForcedTypeFeedback(chosenType, comment)
	return a.GenerateCommit(feedback)
}

// ApplyCommit applique et enregistre le commit Git avec le message final validé.
func (a *App) ApplyCommit(message string) (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.ApplyCommit(message)
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Commit créé et enregistré avec succès !")
	}
	return res, err
}

// Push pousse les commits locaux vers le dépôt distant (git push).
func (a *App) Push() (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.Push()
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Branches poussées vers le dépôt distant avec succès !")
	}
	return res, err
}

// GetReleaseNotes génère les release notes Markdown pour la plage de tags ou commits spécifiée.
func (a *App) GetReleaseNotes(fromTag, toTag string) (*models.ReleaseNotesResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	notes, err := client.GetReleaseNotesWithProgress(fromTag, toTag, func(p models.GenerationProgress) {
		a.emitProgress("release-notes", p)
	})
	if err != nil {
		if !errors.Is(err, bridge.ErrGenerationCanceled) {
			notifications.NotifyReleaseNotesGenerated(false, err.Error())
		}
		return nil, err
	}
	if notes != nil && !notes.Success {
		notifications.NotifyReleaseNotesGenerated(false, notes.Error)
	} else {
		notifications.NotifyReleaseNotesGenerated(true)
	}
	return notes, nil
}

// GetSprintReport génère un compte rendu de sprint structuré en Markdown via le backend.
func (a *App) GetSprintReport(sprintNumber int, since, until string) (*models.SprintReportResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	if sprintNumber < 1 {
		sprintNumber = 1
	}
	report, err := client.GetSprintReport(sprintNumber, since, until, func(p models.GenerationProgress) {
		a.emitProgress("sprint-report", p)
	})
	if err != nil {
		if !errors.Is(err, bridge.ErrGenerationCanceled) {
			notifications.NotifyReleaseNotesGenerated(false, err.Error())
		}
		return nil, err
	}
	if report != nil && !report.Success {
		notifications.NotifyReleaseNotesGenerated(false, report.Error)
	} else {
		notifications.NotifySuccess(fmt.Sprintf("Compte rendu du sprint %d généré avec succès !", sprintNumber))
	}
	return report, nil
}

// SaveSprintReportMarkdown enregistre le compte rendu de sprint dans le dépôt (ex. sprint/sprint-01.md).
func (a *App) SaveSprintReportMarkdown(sprintNumber int, content string) error {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return fmt.Errorf("client non initialisé")
	}
	if sprintNumber < 1 {
		sprintNumber = 1
	}
	relPath := filepath.Join("sprint", fmt.Sprintf("sprint-%02d.md", sprintNumber))
	err := client.SaveMarkdownFile(relPath, content)
	if err == nil {
		notifications.NotifySuccess(fmt.Sprintf("Compte rendu %s enregistré avec succès !", relPath))
	}
	return err
}

// GetRecentCommits renvoie l'historique des commits récents du dépôt.
func (a *App) GetRecentCommits(limit int) (*models.CommitsResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.GetRecentCommits(limit)
}

// ListBranches renvoie les branches locales et distantes du dépôt cible.
func (a *App) ListBranches() (*models.BranchListResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.ListBranches()
}

// AnalyzeIntegration analyse l'intégration d'une branche cible dans la branche courante.
func (a *App) AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.AnalyzeIntegration(target)
}

// Integrate exécute un merge ou un rebase de la branche cible avec la stratégie choisie.
func (a *App) Integrate(target, strategy string) (*models.IntegrationResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.Integrate(target, strategy)
	if err != nil {
		notifications.NotifyError(fmt.Sprintf("Échec intégration '%s' (%s) : %s", target, strategy, err.Error()))
		return nil, err
	}
	if res != nil && res.Success {
		if res.Status == "conflicts" {
			notifications.NotifyError(fmt.Sprintf("Conflits détectés lors de l'intégration de '%s' (%d fichier(s))", target, res.ConflictCount))
		} else {
			notifications.NotifySuccess(fmt.Sprintf("Intégration de '%s' (%s) terminée avec succès !", target, strategy))
		}
	}
	return res, nil
}

// RunMergeQuickFix exécute une action rapide de déblocage Git (stash, stash_u, restore, fetch, unrelated)
// sur le dépôt cible actif.
func (a *App) RunMergeQuickFix(action, target string) (string, error) {
	a.mu.RLock()
	repoPath := strings.TrimSpace(a.repoRoot)
	mockMode := a.forceMockInterface
	a.mu.RUnlock()

	var args []string
	switch action {
	case "stash":
		args = []string{"stash"}
	case "stash_u":
		args = []string{"stash", "-u"}
	case "restore":
		args = []string{"restore", "."}
	case "fetch":
		args = []string{"fetch", "--all"}
	case "unrelated":
		if strings.TrimSpace(target) == "" {
			return "", fmt.Errorf("branche cible manquante pour --allow-unrelated-histories")
		}
		args = []string{"merge", target, "--allow-unrelated-histories"}
	default:
		return "", fmt.Errorf("action rapide inconnue : %s", action)
	}

	if mockMode {
		return fmt.Sprintf("Action '%s' simulée avec succès.", action), nil
	}

	if repoPath == "" {
		return "", fmt.Errorf("chemin du dépôt Git non défini")
	}

	cmd := exec.Command("git", args...)
	cmd.Dir = repoPath
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg != "" {
			return msg, fmt.Errorf("%s", msg)
		}
		return "", err
	}
	return msg, nil
}

// ListConflicts renvoie la liste des conflits Git en cours (merge/rebase/cherry-pick).
func (a *App) ListConflicts() (*models.ConflictListResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.ListConflicts()
}

// GetConflictFilePreview lit le contenu brut d'un fichier en conflit pour l'affichage colorisé façon VS Code.
func (a *App) GetConflictFilePreview(filePath string) (*ConflictFilePreview, error) {
	a.mu.RLock()
	client := a.client
	repoRoot := a.repoRoot
	a.mu.RUnlock()

	cleanRel := strings.TrimSpace(filePath)
	if cleanRel == "" {
		return nil, fmt.Errorf("chemin de fichier vide")
	}

	if client != nil && client.IsMock() {
		if strings.HasSuffix(strings.ToLower(cleanRel), ".png") || strings.HasSuffix(strings.ToLower(cleanRel), ".ico") {
			return &ConflictFilePreview{
				Success:  true,
				FilePath: cleanRel,
				IsBinary: true,
			}, nil
		}
		if cleanRel == "docs/old_api.md" {
			return &ConflictFilePreview{
				Success:  true,
				FilePath: cleanRel,
				Content:  "# Ancienne API\n\nCe fichier a été modifié localement mais supprimé sur la branche entrante.\nUtilisez « Garder Ours » ou « Garder Theirs » pour trancher.\n",
			}, nil
		}
		mockContent := "from auth import authenticate\n\n\n" +
			"<<<<<<< HEAD\n" +
			"def login(user):\n" +
			"    return authenticate(user, timeout=30)\n" +
			"=======\n" +
			"def login(user, token=None):\n" +
			"    return authenticate(user, token=token)\n" +
			">>>>>>> feature/oauth\n"
		return &ConflictFilePreview{
			Success:  true,
			FilePath: cleanRel,
			Content:  mockContent,
		}, nil
	}

	if repoRoot == "" {
		return nil, fmt.Errorf("dépôt cible non configuré")
	}
	absRepo, err := filepath.Abs(repoRoot)
	if err != nil {
		return nil, err
	}
	target := filepath.Join(absRepo, filepath.FromSlash(cleanRel))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	relCheck, err := filepath.Rel(absRepo, absTarget)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("chemin hors du dépôt refusé : %s", cleanRel)
	}

	raw, err := os.ReadFile(absTarget)
	if err != nil {
		return &ConflictFilePreview{
			Success:  false,
			FilePath: cleanRel,
			Error:    err.Error(),
		}, nil
	}

	probeLen := len(raw)
	if probeLen > 8192 {
		probeLen = 8192
	}
	if bytes.IndexByte(raw[:probeLen], 0) >= 0 {
		return &ConflictFilePreview{
			Success:  true,
			FilePath: cleanRel,
			IsBinary: true,
		}, nil
	}

	const maxPreviewBytes = 512 * 1024
	truncated := false
	if len(raw) > maxPreviewBytes {
		raw = raw[:maxPreviewBytes]
		truncated = true
	}

	return &ConflictFilePreview{
		Success:   true,
		FilePath:  cleanRel,
		Content:   string(raw),
		Truncated: truncated,
	}, nil
}

// ResolveConflict demande au LLM une proposition de résolution pour un fichier en conflit (sans modifier le disque).
func (a *App) ResolveConflict(filePath string) (*models.ConflictResolution, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.ResolveConflictWithProgress(filePath, func(p models.GenerationProgress) {
		a.emitProgress("conflict", p)
	})
	if err != nil {
		if !errors.Is(err, bridge.ErrGenerationCanceled) {
			notifications.NotifyError(fmt.Sprintf("Échec résolution du conflit '%s' : %s", filePath, err.Error()))
		}
		return nil, err
	}
	notifications.NotifySuccess(fmt.Sprintf("Résolution proposée pour '%s'", filePath))
	return res, nil
}

// ApplyConflictResolution écrit la résolution validée sur disque et marque le conflit comme résolu (git add).
func (a *App) ApplyConflictResolution(filePath, resolvedContent string) (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.ApplyConflict(filePath, resolvedContent)
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess(fmt.Sprintf("Conflit résolu pour '%s'", filePath))
	}
	return res, err
}

// TakeSide résout un conflit en conservant intégralement une version ('ours' ou 'theirs').
func (a *App) TakeSide(filePath, side string) (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.TakeSide(filePath, side)
	if err != nil {
		notifications.NotifyError(fmt.Sprintf("Échec conservation '%s' pour '%s' : %s", side, filePath, err.Error()))
		return nil, err
	}
	if res != nil && res.Success {
		notifications.NotifySuccess(fmt.Sprintf("Conflit '%s' résolu (%s)", filePath, side))
	}
	return res, nil
}

// AbortOperation annule l'opération Git en cours (merge, rebase, cherry-pick ou revert).
func (a *App) AbortOperation() (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.AbortOperation()
	if err != nil {
		notifications.NotifyError(fmt.Sprintf("Échec annulation de l'opération : %s", err.Error()))
		return nil, err
	}
	if res != nil && res.Success {
		notifications.NotifySuccess("Opération Git annulée avec succès.")
	}
	return res, nil
}

// GetConfig charge les options de configuration applicative depuis le .env.
func (a *App) GetConfig() (*models.ConfigResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.GetConfig()
}

// SaveConfig enregistre les modifications de configuration dans le .env et réinitialise le client.
// Hors mode développeur (--dev), les paramètres de mock existants sont conservés sans modification.
func (a *App) SaveConfig(baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAI bool) (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	devMode := a.devMode
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	if !devMode {
		if currentCfg, errCfg := client.GetConfig(); errCfg == nil && currentCfg != nil {
			mockInterface = currentCfg.MockInterface
			mockAI = currentCfg.MockAI
		} else {
			mockInterface = false
			mockAI = false
		}
	}
	res, err := client.SaveConfigWithDockerLLM(baseURL, model, timeout, mockInterface, dockerLLM, mockAI)
	if err == nil && res != nil && res.Success {
		a.initClient()
	}
	return res, err
}

// SaveLLMKeyConfig enregistre une clé API Cloud (avec détection automatique du fournisseur),
// un modèle optionnel et une URL de base optionnelle dans le .env, puis réinitialise le client.
func (a *App) SaveLLMKeyConfig(apiKey, model, baseURL string) (*models.ActionResult, error) {
	a.mu.RLock()
	appRoot := a.appRoot
	client := a.client
	a.mu.RUnlock()

	trimmedKey := strings.TrimSpace(apiKey)
	if trimmedKey == "" && client != nil {
		if currentCfg, errCfg := client.GetConfig(); errCfg == nil && currentCfg != nil {
			trimmedKey = strings.TrimSpace(bridge.ActiveAPIKey(currentCfg))
		}
	}
	if trimmedKey == "" {
		return &models.ActionResult{Success: false, Error: "Veuillez saisir une clé API."}, nil
	}

	provider := bridge.DetectProviderFromAPIKey(trimmedKey)
	chosenModel := strings.TrimSpace(model)
	if chosenModel == "" {
		if info, ok := bridge.LookupCloudProvider(provider); ok {
			chosenModel = info.DefaultModel
		}
	}

	cleanBaseURL := strings.TrimSpace(baseURL)
	if cleanBaseURL == "" {
		cleanBaseURL = "clear"
	}

	if err := bridge.WriteLLMKeyConfig(appRoot, provider, trimmedKey, chosenModel, cleanBaseURL); err != nil {
		return &models.ActionResult{Success: false, Error: err.Error()}, err
	}
	a.initClient()
	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Mode Clé API activé (%s — modèle : %s).", bridge.ProviderDisplayName(provider), chosenModel),
	}, nil
}

// SetOllamaProvider bascule la configuration active vers le fournisseur local/serveur Ollama.
func (a *App) SetOllamaProvider() (*models.ActionResult, error) {
	a.mu.RLock()
	appRoot := a.appRoot
	a.mu.RUnlock()

	if err := bridge.WriteLLMKeyConfig(appRoot, "ollama", "", "", ""); err != nil {
		return &models.ActionResult{Success: false, Error: err.Error()}, err
	}
	a.initClient()
	return &models.ActionResult{Success: true, Message: "Mode Ollama activé."}, nil
}

// SaveNotifications enregistre le paramètre ENABLE_NOTIFICATIONS dans le .env et met à jour l'état runtime.
func (a *App) SaveNotifications(enabled bool) (*models.ActionResult, error) {
	a.mu.RLock()
	appRoot := a.appRoot
	a.mu.RUnlock()
	notifications.SetNotificationsEnabled(enabled)
	if err := bridge.WriteNotificationsSetting(appRoot, enabled); err != nil {
		return &models.ActionResult{Success: false, Error: err.Error()}, err
	}
	return &models.ActionResult{Success: true, Message: "Paramètre de notifications enregistré."}, nil
}

// VerifyPythonEnvironment teste en profondeur l'environnement Python résolu pour l'application (comme l'option [P] du CLI).
func (a *App) VerifyPythonEnvironment() (*bridge.PythonEnvReport, error) {
	a.mu.RLock()
	appRoot := a.appRoot
	a.mu.RUnlock()
	return bridge.VerifyPythonEnvironment(appRoot)
}

// VerifyPythonCandidate teste un interpréteur Python candidat avant acceptation (comme l'option [M] du CLI).
func (a *App) VerifyPythonCandidate(candidatePyBin string, isAuto bool) (*bridge.PythonEnvReport, error) {
	a.mu.RLock()
	appRoot := a.appRoot
	a.mu.RUnlock()
	return bridge.VerifyPythonCandidate(appRoot, candidatePyBin, isAuto)
}

// SavePythonBin met à jour l'interpréteur Python dans le .env applicatif et réinitialise le client.
func (a *App) SavePythonBin(candidatePyBin string, isAuto bool) (*models.ActionResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	targetBin := candidatePyBin
	if isAuto {
		targetBin = ""
	}

	report, err := bridge.VerifyPythonCandidate(a.appRoot, targetBin, isAuto)
	if err != nil || (report != nil && !report.Success) {
		errMsg := "environnement Python invalide"
		if err != nil {
			errMsg = err.Error()
		} else if report != nil && len(report.MissingDeps) > 0 {
			errMsg = fmt.Sprintf("dépendances manquantes : %v", report.MissingDeps)
		} else if report != nil && report.AppLoadError != "" {
			errMsg = report.AppLoadError
		}
		return &models.ActionResult{
			Success: false,
			Error:   errMsg,
		}, fmt.Errorf("%s", errMsg)
	}

	if errWrite := bridge.WritePythonBinSetting(a.appRoot, targetBin); errWrite != nil {
		return &models.ActionResult{
			Success: false,
			Error:   errWrite.Error(),
		}, errWrite
	}

	// Réinitialise le client pour activer le nouvel interpréteur
	a.initClientLocked()

	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Interpréteur Python validé et configuré avec succès (%s, Python %s) !", report.Mode, report.Version),
	}, nil
}

// PingOllama teste la joignabilité et la latence du serveur Ollama.
func (a *App) PingOllama() (*models.PingResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.PingOllama()
}

// SaveReleaseNotesMarkdown enregistre le contenu des release notes dans un fichier Markdown sur le disque.
func (a *App) SaveReleaseNotesMarkdown(filename, content string) error {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return fmt.Errorf("client non initialisé")
	}
	err := client.SaveMarkdownFile(filename, content)
	if err == nil {
		notifications.NotifySuccess(fmt.Sprintf("Fichier %s enregistré avec succès !", filename))
	}
	return err
}

// DockerOllamaStatus inspecte l'état du conteneur Ollama Docker Compose.
func (a *App) DockerOllamaStatus() (*models.DockerStatusResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.DockerOllamaStatus()
}

// StartDockerOllama démarre le conteneur Docker Ollama.
func (a *App) StartDockerOllama() (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.StartDockerOllama()
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Conteneur Ollama démarré avec succès !")
	}
	return res, err
}

// StopDockerOllama arrête le conteneur Docker Ollama.
func (a *App) StopDockerOllama() (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.StopDockerOllama()
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Conteneur Ollama arrêté !")
	}
	return res, err
}

// StopDockerOllamaWithVolumes arrête et supprime le conteneur Docker Ollama,
// et supprime les volumes associés si removeVolumes vaut true (docker compose down -v).
func (a *App) StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.StopDockerOllamaWithVolumes(removeVolumes)
	if err == nil && res != nil && res.Success {
		if removeVolumes {
			notifications.NotifySuccess("Conteneur Ollama et volumes supprimés !")
		} else {
			notifications.NotifySuccess("Conteneur Ollama arrêté !")
		}
	}
	return res, err
}

// RestartDockerOllama redémarre le conteneur Docker Ollama.
func (a *App) RestartDockerOllama() (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	res, err := client.RestartDockerOllama()
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Conteneur Ollama redémarré !")
	}
	return res, err
}

// GetDockerLogs récupère les dernières lignes de log du conteneur Ollama.
func (a *App) GetDockerLogs(tailLines int) (*models.DockerLogsResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.GetDockerLogs(tailLines)
}

// ListPRBranches récupère la branche courante, les branches cibles candidates
// et l'état de GitHub CLI (`gh`) pour la création de Pull Request.
func (a *App) ListPRBranches() (*models.PRBranchesResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.ListPRBranches()
}

// GeneratePR génère le titre et le corps Markdown d'une Pull Request via le backend
// tout en émettant les événements de progression temps réel (contexte "pr").
func (a *App) GeneratePR(baseBranch, feedback string) (*models.PRProposal, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	proposal, err := client.GeneratePRWithProgress(baseBranch, feedback, func(p models.GenerationProgress) {
		a.emitProgress("pr", p)
	})
	if err != nil {
		return nil, err
	}
	return proposal, nil
}

// CreatePR crée une Pull Request sur GitHub via le backend (gh pr create).
func (a *App) CreatePR(req models.CreatePRRequest) (*models.CreatePRResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	if strings.TrimSpace(req.BaseBranch) == "" {
		return nil, fmt.Errorf("la branche cible est obligatoire")
	}
	if strings.TrimSpace(req.Title) == "" {
		return nil, fmt.Errorf("le titre de la Pull Request est obligatoire")
	}
	res, err := client.CreatePR(req)
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess("Pull Request créée avec succès !")
	}
	return res, err
}

// ListReviewTargets récupère les Pull Requests ouvertes et les branches candidates
// pour lancer une review de code assistée par IA.
func (a *App) ListReviewTargets() (*models.ReviewTargetsResponse, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	return client.ListReviewTargets()
}

// GeneratePRReview lance l'analyse et la génération du rapport de review de Pull Request
// via le backend en émettant les événements de progression (contexte "pr-review").
func (a *App) GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	opts.UseWorktree = true
	res, err := client.GeneratePRReviewWithProgress(opts, func(p models.GenerationProgress) {
		a.emitProgress("pr-review", p)
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// PublishPRReview publie le rapport de review sur GitHub via gh pour une Pull Request donnée.
func (a *App) PublishPRReview(prNumber int, verdict, body string) (*models.ActionResult, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("client non initialisé")
	}
	if prNumber <= 0 {
		return nil, fmt.Errorf("le numéro de Pull Request doit être strictement positif")
	}
	if strings.TrimSpace(verdict) == "" {
		return nil, fmt.Errorf("le verdict de la review est obligatoire")
	}
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("le contenu de la review est obligatoire")
	}
	res, err := client.PublishPRReview(prNumber, verdict, body)
	if err == nil && res != nil && res.Success {
		notifications.NotifySuccess(fmt.Sprintf("Review publiée sur la Pull Request #%d !", prNumber))
	}
	return res, err
}

// GetSystemSpecs renvoie des métriques matérielles et d'exécution du système.
func (a *App) GetSystemSpecs() map[string]interface{} {
	var mem stdRuntime.MemStats
	stdRuntime.ReadMemStats(&mem)

	return map[string]interface{}{
		"os":          stdRuntime.GOOS,
		"arch":        stdRuntime.GOARCH,
		"go_version":  stdRuntime.Version(),
		"cpus":        stdRuntime.NumCPU(),
		"goroutines":  stdRuntime.NumGoroutine(),
		"alloc_mb":    fmt.Sprintf("%.2f MB", float64(mem.Alloc)/1024/1024),
		"sys_mb":      fmt.Sprintf("%.2f MB", float64(mem.Sys)/1024/1024),
		"server_time": time.Now().Format("15:04:05"),
		"webview":     "WebKitGTK 4.1 (Wails v2)",
		"app_version": "1.0.0",
	}
}
