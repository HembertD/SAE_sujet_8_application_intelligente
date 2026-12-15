package cli_test

import (
	"errors"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	tea "github.com/charmbracelet/bubbletea"
)

// stubCoverClient surcharge MockClient pour couvrir les branches d'erreur et cas limites (0 staged, conflits, ping KO).
type stubCoverClient struct {
	bridge.BackendClient
	statusOverride *models.RepoStatus
	diffOverride   *models.DiffResponse
	pingErr        error
	conflictList   *models.ConflictListResponse
}

func (s *stubCoverClient) GetRepoStatus() (*models.RepoStatus, error) {
	if s.statusOverride != nil {
		return s.statusOverride, nil
	}
	return s.BackendClient.GetRepoStatus()
}

func (s *stubCoverClient) GetDiff() (*models.DiffResponse, error) {
	if s.diffOverride != nil {
		return s.diffOverride, nil
	}
	return s.BackendClient.GetDiff()
}

func (s *stubCoverClient) PingOllama() (*models.PingResponse, error) {
	if s.pingErr != nil {
		return nil, s.pingErr
	}
	return s.BackendClient.PingOllama()
}

func (s *stubCoverClient) ListConflicts() (*models.ConflictListResponse, error) {
	if s.conflictList != nil {
		return s.conflictList, nil
	}
	return s.BackendClient.ListConflicts()
}

func TestCommitEmptyStagedPushAndConflictBlocked(t *testing.T) {
	// 1. Cas 0 fichier staged -> modale cmEmptyStaged -> [O] indexer -> générer -> [V] valider -> [O] push
	emptyClient := &stubCoverClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		diffOverride:  &models.DiffResponse{Success: true, Files: nil},
	}
	app := tui.NewAppWithAppRoot(emptyClient, false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 22}) // mode compact
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "Aucun fichier indexé") {
		t.Fatalf("modale cmEmptyStaged attendue :\n%s", out)
	}
	// Accepter d'indexer (runStageAll)
	emptyClient.diffOverride = nil
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	// Générer, valider et pousser (runPush)
	runCmdDepth(t, app, sendKey(app, "g"), 0)
	runCmdDepth(t, app, sendKey(app, "v"), 0)
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	_ = app.View()

	// 2. Cas conflit bloquant dans [1] Commit IA
	conflictClient := &stubCoverClient{
		BackendClient:  bridge.NewBackendClient(".", true, true),
		statusOverride: &models.RepoStatus{IsGitRepo: true, Branch: "main", ConflictCount: 2},
	}
	app2 := tui.NewAppWithAppRoot(conflictClient, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "1"), 0)
	if out := stripANSI(app2.View()); !strings.Contains(out, "Conflits Git Non Résolus") {
		t.Fatalf("écran cmConflictBlocked attendu :\n%s", out)
	}
	sendKey(app2, "enter")
}

func TestConflictActionsSidesAbortAndClean(t *testing.T) {
	// 1. Conflits actifs : [O] Ma version -> [N], [T] Entrante -> [O], [X] Annuler op. -> [O]
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 22}) // mode compact
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "3"), 0)

	// Ouvrir fichier -> [O] Ma version -> [N] annuler confirmation
	sendKey(app, "enter")
	sendKey(app, "o")
	sendKey(app, "n")
	// [T] Entrante -> [O] confirmer
	sendKey(app, "t")
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	// [X] Annuler l'opération -> [O] confirmer
	sendKey(app, "x")
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	_ = app.View()

	// 2. Cas 0 conflit (cfClean)
	cleanClient := &stubCoverClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		conflictList:  &models.ConflictListResponse{Success: true, InProgress: false, Conflicts: nil},
	}
	app2 := tui.NewAppWithAppRoot(cleanClient, false, t.TempDir())
	app2.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app2, app2.Init(), 0)
	runCmdDepth(t, app2, sendKey(app2, "3"), 0)
	if out := stripANSI(app2.View()); !strings.Contains(out, "Aucun conflit Git") {
		t.Fatalf("écran cfClean attendu :\n%s", out)
	}
	sendKey(app2, "enter")
}

func TestConfigValidationErrorsPingUnreachableAndRepoSwitch(t *testing.T) {
	unreachableClient := &stubCoverClient{
		BackendClient: bridge.NewBackendClient(".", true, true),
		pingErr:       errors.New("connection refused"),
	}
	app := tui.NewAppWithAppRoot(unreachableClient, true, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "5"), 0)

	// Ping rapide [T] avec serveur injoignable -> [M] Modifier l'IA
	runCmdDepth(t, app, sendKey(app, "t"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "injoignable") {
		t.Fatalf("message injoignable attendu :\n%s", out)
	}
	sendKey(app, "esc")

	// Assistant IA : tester URL invalide + timeout invalide + fallback manuel quand serveur injoignable
	runCmdDepth(t, app, sendKey(app, "m"), 0)
	sendKey(app, "enter") // étape 2
	// Effacer et saisir une URL invalide
	for i := 0; i < 40; i++ {
		sendKey(app, "backspace")
	}
	for _, r := range "ftp://bad" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter")
	// Corriger l'URL en http://localhost:11435 et passer à l'étape 3 (fallback manuel car pingErr != nil)
	for i := 0; i < 20; i++ {
		sendKey(app, "backspace")
	}
	for _, r := range "http://localhost:11435" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	sendKey(app, "esc")

	// Changer de dépôt via Ctrl+O : chemin invalide puis chemin valide
	sendKey(app, "ctrl+o")
	for i := 0; i < 60; i++ {
		sendKey(app, "backspace")
	}
	for _, r := range "/chemin/inexistant/xyz" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter")
	for i := 0; i < 40; i++ {
		sendKey(app, "backspace")
	}
	validDir := t.TempDir()
	for _, r := range validDir {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
}

func TestReleaseNotesSaveAndRegenerate(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 22}) // mode compact
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "2"), 0)

	// Sélectionner 2 commits et générer
	sendKey(app, "enter")
	sendKey(app, "down")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	// Naviguer dans le viewer, régénérer [R], puis sauvegarder [S]
	sendKey(app, "down")
	sendKey(app, "up")
	sendKey(app, "right")
	sendKey(app, "left")
	runCmdDepth(t, app, sendKey(app, "r"), 0)
	_ = app.View()
}

func TestCommitManualEditAllFieldsAndFeedbackSubmit(t *testing.T) {
	app := tui.NewAppWithAppRoot(bridge.NewBackendClient(".", true, true), false, t.TempDir())
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	runCmdDepth(t, app, sendKey(app, "1"), 0)
	runCmdDepth(t, app, sendKey(app, "g"), 0)

	// Édition manuelle [M] : remplir type, scope, sujet, corps et valider via bouton (focus 4 + enter)
	sendKey(app, "m")
	sendKey(app, "a")
	sendKey(app, "tab")
	sendKey(app, "b")
	sendKey(app, "tab")
	sendKey(app, "c")
	sendKey(app, "tab")
	sendKey(app, "d")
	sendKey(app, "tab")
	sendKey(app, "enter")

	// Feedback [R] : saisir consigne + Entrée pour régénérer
	sendKey(app, "r")
	for _, r := range "sois concis" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// Type forcé [T] : choisir fix + Entrée + consigne + Entrée
	sendKey(app, "t")
	sendKey(app, "down")
	sendKey(app, "enter")
	for _, r := range "bug mineur" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
}

