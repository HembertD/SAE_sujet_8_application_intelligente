package cli_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	"gitelligence-cli/tui/components"
	"gitelligence-cli/tui/core"
	"gitelligence-cli/tui/theme"
	tea "github.com/charmbracelet/bubbletea"
)

func TestMarkdownBridgeEnvAndStreamCoreCoverage(t *testing.T) {
	// 1. RenderMarkdown : tous les blocs et styles inline
	st := theme.NewStyles(theme.Default())
	md := strings.Join([]string{
		"# Titre Principal",
		"## Sous-titre",
		"### Section",
		"Paragraphe avec **gras**, `code inline` et texte normal.",
		"- Élément liste 1",
		"* Élément liste 2",
		"1. Élément numéroté",
		"> Citation importante",
		"---",
		"```go",
		"func main() {}",
		"```",
	}, "\n")
	out := stripANSI(components.RenderMarkdown(md, 72, st))
	if !strings.Contains(out, "Titre Principal") || !strings.Contains(out, "func main()") {
		t.Fatalf("RenderMarkdown incomplet :\n%s", out)
	}

	// 2. Helpers bridge/env.go
	for _, eff := range []string{"", "auto", "none", "low", "medium", "high", "invalid"} {
		norm := bridge.NormalizeReasoningEffort(eff)
		_ = bridge.ReasoningEffortDisplayName(norm)
	}
	for _, prov := range []string{"ollama", "openai", "anthropic", "gemini", "mistral", "openrouter", "openai_compatible"} {
		cfg := &models.ConfigResponse{
			LLMProvider: prov,
			OllamaModel: "qwen3:0.6b",
			LLMModel:    "gpt-4o",
			LLMAPIKey:   "sk-1234567890",
		}
		_ = bridge.ActiveAPIKey(cfg)
		_ = bridge.ActiveModel(cfg)
	}
	_ = bridge.FindAppRoot(t.TempDir())

	// 3. core.StreamSub : Context, Emit, Next, Cancel
	sub := core.NewStreamSub[int](context.Background(), 42, 4)
	if sub.Context() == nil || sub.ID() != 42 {
		t.Fatalf("StreamSub mal initialisé")
	}
	sub.Emit(7)
	sub.Cancel()
}

type errorFlowClient struct {
	bridge.BackendClient
	applyCommitErr error
	pushErr        error
	rnErr          error
	commitsErr     error
	conflictList   *models.ConflictListResponse
}

func (e *errorFlowClient) ApplyCommit(msg string) (*models.ActionResult, error) {
	if e.applyCommitErr != nil {
		return nil, e.applyCommitErr
	}
	return e.BackendClient.ApplyCommit(msg)
}

func (e *errorFlowClient) Push() (*models.ActionResult, error) {
	if e.pushErr != nil {
		return nil, e.pushErr
	}
	return e.BackendClient.Push()
}

func (e *errorFlowClient) GetRecentCommits(limit int) (*models.CommitsResponse, error) {
	if e.commitsErr != nil {
		return nil, e.commitsErr
	}
	return e.BackendClient.GetRecentCommits(limit)
}

func (e *errorFlowClient) GetReleaseNotesWithProgress(from, to string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	if e.rnErr != nil {
		return nil, e.rnErr
	}
	return e.BackendClient.GetReleaseNotesWithProgress(from, to, onProgress)
}

func (e *errorFlowClient) ListConflicts() (*models.ConflictListResponse, error) {
	if e.conflictList != nil {
		return e.conflictList, nil
	}
	return e.BackendClient.ListConflicts()
}

func TestCommitPushAndErrorPaths(t *testing.T) {
	// 1. Parcours complet avec Push réussi (couvre runPush + cmPushConfirm + pushDoneMsg)
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	runCmdDepth(t, app, sendKey(app, "g"), 0)
	runCmdDepth(t, app, sendKey(app, "v"), 0)
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	sendKey(app, "enter")

	// 2. Erreur ApplyCommit
	errClient := &errorFlowClient{
		BackendClient:  bridge.NewBackendClient(".", true, true),
		applyCommitErr: errors.New("hook pre-commit refusé"),
	}
	app2 := tui.NewAppWithAppRoot(errClient, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "1"), 0)
	runCmdDepth(t, app2, sendKey(app2, "g"), 0)
	runCmdDepth(t, app2, sendKey(app2, "v"), 0)
	if out := stripANSI(app2.View()); !strings.Contains(out, "Opération échouée") {
		t.Fatalf("écran erreur ApplyCommit attendu :\n%s", out)
	}
}

func TestConflictProposalApplyAndFinishMergeModal(t *testing.T) {
	// 1. Proposition IA -> [V] Appliquer -> [O] confirmer
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "3"), 0)
	sendKey(app, "enter")
	runCmdDepth(t, app, sendKey(app, "i"), 0)
	sendKey(app, "v")
	runCmdDepth(t, app, sendKey(app, "o"), 0)

	// 2. Finaliser l'opération [F] quand 0 conflit restant mais InProgress=true
	finishClient := &errorFlowClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		conflictList: &models.ConflictListResponse{
			Success:      true,
			InProgress:   true,
			Operation:    "merge",
			MergeMessage: "Merge branch 'feature'",
			Conflicts:    nil,
		},
	}
	app2 := tui.NewAppWithAppRoot(finishClient, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "3"), 0)
	sendKey(app2, "f")
	sendKey(app2, "enter")
	runCmdDepth(t, app2, sendKey(app2, "o"), 0)
}

func TestReleaseNotesSaveAndErrorPaths(t *testing.T) {
	// 1. Sauvegarde Markdown [S] dans rnViewer
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "2"), 0)
	sendKey(app, "enter")
	sendKey(app, "down")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	runCmdDepth(t, app, sendKey(app, "s"), 0)

	// 2. Erreur chargement commits
	errClient := &errorFlowClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		commitsErr:    errors.New("dépôt vide"),
	}
	app2 := tui.NewAppWithAppRoot(errClient, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "2"), 0)
	_ = app2.View()
}

func TestConfigWizardValidationAndPrefsRepoShortcut(t *testing.T) {
	app := newReadyConfigApp(t, true, 120, 36)

	// Assistant IA : mode Cloud avec clé vide -> erreur validation
	sendKey(app, "enter")
	sendKey(app, "down")
	sendKey(app, "enter")
	sendKey(app, "ctrl+u")
	sendKey(app, "enter")
	// Timeout invalide en mode Ollama
	sendKey(app, "esc")
	sendKey(app, "enter")
	sendKey(app, "enter")
	sendKey(app, "tab")
	sendKey(app, "ctrl+u")
	for _, r := range "abc" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter")
	sendKey(app, "esc")

	// Préférences : ouvrir bouton [O] Changer de dépôt -> Esc
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "down")
	sendKey(app, "enter")
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	sendKey(app, "esc")
}
