package cli_test

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	"gitelligence-cli/views"
	tea "github.com/charmbracelet/bubbletea"
)

type prReviewTestClient struct {
	bridge.BackendClient
	targetsErr  error
	review      *models.PRReviewResult
	reviewErr   error
	publishErr  error
	saveErr     error
	cancelCalls int
	reviewCalls int
}

func (c *prReviewTestClient) ListReviewTargets() (*models.ReviewTargetsResponse, error) {
	if c.targetsErr != nil {
		return nil, c.targetsErr
	}
	return &models.ReviewTargetsResponse{
		Success: true, RecommendedBase: "dev", CurrentBranch: "feat/review",
		PRs: []models.ReviewTargetPR{{Number: 121, Title: "Test", BaseRef: "dev", HeadRef: "feat/review"}},
	}, nil
}

func (c *prReviewTestClient) GeneratePRReview(opts models.PRReviewOptions) (*models.PRReviewResult, error) {
	return c.GeneratePRReviewWithProgress(opts, nil)
}

func (c *prReviewTestClient) GeneratePRReviewWithProgress(
	_ models.PRReviewOptions,
	onProgress func(models.GenerationProgress),
) (*models.PRReviewResult, error) {
	c.reviewCalls++
	if onProgress != nil {
		onProgress(models.GenerationProgress{Event: "progress", Phase: "review"})
	}
	return c.review, c.reviewErr
}

func (c *prReviewTestClient) PublishPRReview(int, string, string) (*models.ActionResult, error) {
	if c.publishErr != nil {
		return nil, c.publishErr
	}
	return &models.ActionResult{Success: true, Message: "review publiée"}, nil
}

func (c *prReviewTestClient) SaveMarkdownFile(path, content string) error {
	if c.saveErr != nil {
		return c.saveErr
	}
	return c.BackendClient.SaveMarkdownFile(path, content)
}

func (c *prReviewTestClient) CancelGeneration() bool {
	c.cancelCalls++
	return true
}

func newPRReviewTestApp(t *testing.T, client *prReviewTestClient) *tui.AppModel {
	t.Helper()
	dir := t.TempDir()
	client.BackendClient = bridge.NewMockClientWithAppRoot(dir, dir)
	app := tui.NewAppWithAppRoot(client, true, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	return app
}

func TestMockPRReviewBridgeContract(t *testing.T) {
	dir := t.TempDir()
	client := bridge.NewMockClientWithAppRoot(dir, dir)

	targets, err := client.ListReviewTargets()
	if err != nil || targets == nil || !targets.Success || len(targets.PRs) == 0 {
		t.Fatalf("ListReviewTargets = (%+v, %v), cibles simulées attendues", targets, err)
	}

	var progressCalled bool
	review, err := client.GeneratePRReviewWithProgress(models.PRReviewOptions{
		BaseRef: "dev", HeadRef: "feat/pr-review-121", PRNumber: 121,
		RunChecks: true, CheckCmd: "make test-unit", UseWorktree: true,
	}, func(models.GenerationProgress) {
		progressCalled = true
	})
	if err != nil || review == nil || !review.Success {
		t.Fatalf("GeneratePRReviewWithProgress = (%+v, %v)", review, err)
	}
	if !progressCalled {
		t.Fatal("le callback de progression n'a pas été appelé")
	}
	if review.CheckSummary == nil || !review.CheckSummary.Passed {
		t.Fatalf("résumé des vérifications simulées attendu : %+v", review.CheckSummary)
	}

	published, err := client.PublishPRReview(121, review.Verdict, review.Markdown)
	if err != nil || published == nil || !published.Success {
		t.Fatalf("PublishPRReview = (%+v, %v)", published, err)
	}
	review, err = client.GeneratePRReviewWithProgress(models.PRReviewOptions{
		BaseRef: "dev", HeadRef: "feat/pr-review-121", PRNumber: 121,
		RunChecks: true, UseWorktree: true,
	}, nil)
	if err != nil || review == nil || review.CheckSummary != nil {
		t.Fatalf("une commande de vérification vide ne doit lancer aucun test : review=(%+v), err=%v", review, err)
	}
	if _, err := client.PublishPRReview(0, review.Verdict, review.Markdown); err == nil {
		t.Fatal("un numéro de PR invalide doit être refusé")
	}
}

func TestMockPRReviewValidationErrors(t *testing.T) {
	client := bridge.NewMockClient(t.TempDir())
	review, err := client.GeneratePRReview(models.PRReviewOptions{})
	if err != nil || review == nil || !review.Success {
		t.Fatalf("GeneratePRReview sans progression = (%+v, %v)", review, err)
	}

	for _, tc := range []struct {
		name    string
		number  int
		verdict string
		body    string
	}{
		{name: "numéro invalide", number: 0, verdict: "approve", body: "review"},
		{name: "verdict invalide", number: 121, verdict: "invalid", body: "review"},
		{name: "contenu vide", number: 121, verdict: "approve", body: " \n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := client.PublishPRReview(tc.number, tc.verdict, tc.body); err == nil {
				t.Fatal("la publication invalide aurait dû être refusée")
			}
		})
	}

	expectedErr := errors.New("backend mock indisponible")
	client.CustomError = expectedErr
	if _, err := client.ListReviewTargets(); !errors.Is(err, expectedErr) {
		t.Fatalf("ListReviewTargets devrait transmettre l'erreur mock : %v", err)
	}
	if _, err := client.GeneratePRReview(models.PRReviewOptions{}); !errors.Is(err, expectedErr) {
		t.Fatalf("GeneratePRReview devrait transmettre l'erreur mock : %v", err)
	}
	if _, err := client.PublishPRReview(121, "approve", "review"); !errors.Is(err, expectedErr) {
		t.Fatalf("PublishPRReview devrait transmettre l'erreur mock : %v", err)
	}
}

func TestPythonPRReviewClientContract(t *testing.T) {
	dir := t.TempDir()
	tracePath := filepath.Join(dir, "calls.txt")
	pythonStub := filepath.Join(dir, "python-stub")
	script := `#!/bin/sh
printf '%s\n' "$@" >> "$PR_REVIEW_TRACE"
printf '%s\n' '__END_CALL__' >> "$PR_REVIEW_TRACE"
action=""
stream=0
body_arg=0
body_path=""
for arg in "$@"; do
	case "$arg" in
		list-review-targets|review-pr|publish-pr-review) action="$arg" ;;
		--stream) stream=1 ;;
		--body-file) body_arg=1; continue ;;
	esac
	if [ "$body_arg" = 1 ]; then
		body_path="$arg"
		body_arg=0
	fi
done
if [ "$action" = "publish-pr-review" ]; then
	[ -f "$body_path" ] || exit 3
	[ "$(cat "$body_path")" = "$PR_REVIEW_EXPECTED_BODY" ] || exit 4
fi
if [ "$PR_REVIEW_FAILURE" = "refusal" ]; then
	if [ "$action" = "review-pr" ] && [ "$stream" = 1 ]; then
		printf '%s\n' '{"event":"result","data":{"success":false,"error":"refus backend"}}'
	else
		printf '%s\n' '{"success":false,"error":"refus backend"}'
	fi
	exit 0
fi
if [ "$PR_REVIEW_FAILURE" = "malformed" ]; then
	printf '%s\n' '{invalid json'
	exit 0
fi
case "$action" in
	list-review-targets)
		printf '%s\n' '{"success":true,"prs":[],"local_branches":["dev"],"remote_branches":[]}'
		;;
	review-pr)
		if [ "$stream" = 1 ]; then
			printf '%s\n' 'invalid progress line' '{"event":"progress","phase":"review","detail":"Analyse"}' '{"event":"result","data":{"success":true,"base_ref":"base","head_ref":"head","summary":"ok","verdict":"approve","markdown":"# review"}}'
		else
			printf '%s\n' '{"success":true,"base_ref":"dev","head_ref":"feature","summary":"ok","verdict":"approve","markdown":"# review"}'
		fi
		;;
	publish-pr-review)
		printf '%s\n' '{"success":true,"message":"review publiée"}'
		;;
esac
`
	if err := os.WriteFile(pythonStub, []byte(script), 0o700); err != nil {
		t.Fatalf("création du faux interpréteur Python : %v", err)
	}
	t.Setenv("PYTHON_BIN", pythonStub)
	t.Setenv("PR_REVIEW_TRACE", tracePath)
	t.Setenv("PR_REVIEW_EXPECTED_BODY", "rapport markdown")
	t.Setenv("PR_REVIEW_FAILURE", "")

	client := bridge.NewPythonClientWithAppRoot(dir, dir)
	targets, err := client.ListReviewTargets()
	if err != nil || targets == nil || !targets.Success || len(targets.LocalBranches) != 1 {
		t.Fatalf("ListReviewTargets = (%+v, %v)", targets, err)
	}
	plainReview, err := client.GeneratePRReview(models.PRReviewOptions{})
	if err != nil || plainReview == nil || !plainReview.Success {
		t.Fatalf("GeneratePRReview = (%+v, %v)", plainReview, err)
	}

	// Vérifie aussi la délégation de BridgeClient vers MockClient sur les 3 méthodes restantes.
	bc := bridge.NewBackendClient(dir, true, true)
	if res, err := bc.GeneratePRReview(models.PRReviewOptions{BaseRef: "dev", HeadRef: "feat/x"}); err != nil || !res.Success {
		t.Fatalf("BridgeClient.GeneratePRReview = (%+v, %v)", res, err)
	}
	if res, err := bc.GeneratePRReviewWithProgress(models.PRReviewOptions{BaseRef: "dev", HeadRef: "feat/x"}, nil); err != nil || !res.Success {
		t.Fatalf("BridgeClient.GeneratePRReviewWithProgress = (%+v, %v)", res, err)
	}
	if res, err := bc.PublishPRReview(121, "approve", "ok"); err != nil || !res.Success {
		t.Fatalf("BridgeClient.PublishPRReview = (%+v, %v)", res, err)
	}

	progressCalled := false
	streamReview, err := client.GeneratePRReviewWithProgress(models.PRReviewOptions{
		BaseRef: "base", HeadRef: "head", PRNumber: 121,
		RunChecks: true, CheckCmd: "  go test ./...  ", UseWorktree: true,
	}, func(progress models.GenerationProgress) {
		progressCalled = progress.Event == "progress" && progress.Phase == "review"
	})
	if err != nil || streamReview == nil || !streamReview.Success || !progressCalled {
		t.Fatalf("GeneratePRReviewWithProgress = (%+v, %v), progression appelée=%t", streamReview, err, progressCalled)
	}
	published, err := client.PublishPRReview(121, "approve", "rapport markdown")
	if err != nil || published == nil || !published.Success {
		t.Fatalf("PublishPRReview = (%+v, %v)", published, err)
	}

	trace, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatalf("lecture des arguments transmis au faux backend : %v", err)
	}
	calls := strings.Split(string(trace), "__END_CALL__")
	if len(calls) != 5 {
		t.Fatalf("4 appels Python attendus, reçu %d blocs : %q", len(calls)-1, trace)
	}
	if !strings.Contains(calls[0], "--action\nlist-review-targets") {
		t.Errorf("action list-review-targets absente : %q", calls[0])
	}
	if strings.Contains(calls[1], "--base") || strings.Contains(calls[1], "--run-checks") ||
		strings.Contains(calls[1], "--check-cmd") || !strings.Contains(calls[1], "--no-use-worktree") ||
		strings.Contains(calls[1], "--stream") {
		t.Errorf("les options vides ne doivent pas être transmises : %q", calls[1])
	}
	for _, expected := range []string{
		"--base\nbase", "--head\nhead", "--pr-number\n121", "--run-checks",
		"--check-cmd\ngo test ./...", "--use-worktree", "--stream",
	} {
		if !strings.Contains(calls[2], expected) {
			t.Errorf("argument %q absent de l'appel de review avec progression : %q", expected, calls[2])
		}
	}
	if !strings.Contains(calls[3], "--action\npublish-pr-review") ||
		!strings.Contains(calls[3], "--verdict\napprove") ||
		!strings.Contains(calls[3], "--body-file\n") {
		t.Errorf("arguments de publication incomplets : %q", calls[3])
	}
	bodyArg := strings.SplitN(calls[3], "--body-file\n", 2)
	if len(bodyArg) != 2 {
		t.Fatalf("chemin de corps de review temporaire absent : %q", calls[3])
	}
	bodyPath := strings.Fields(bodyArg[1])[0]
	if _, err := os.Stat(bodyPath); !os.IsNotExist(err) {
		t.Errorf("le fichier temporaire de review devrait être supprimé, stat=%v", err)
	}

	t.Setenv("PR_REVIEW_FAILURE", "refusal")
	if _, err := client.ListReviewTargets(); err == nil || !strings.Contains(err.Error(), "refus backend") {
		t.Errorf("le refus du backend doit remonter pour ListReviewTargets, erreur=%v", err)
	}
	if _, err := client.GeneratePRReviewWithProgress(models.PRReviewOptions{}, func(models.GenerationProgress) {}); err == nil ||
		!strings.Contains(err.Error(), "refus backend") {
		t.Errorf("le refus du backend doit remonter pour GeneratePRReviewWithProgress, erreur=%v", err)
	}
	if _, err := client.PublishPRReview(121, "approve", "rapport markdown"); err == nil ||
		!strings.Contains(err.Error(), "refus backend") {
		t.Errorf("le refus du backend doit remonter pour PublishPRReview, erreur=%v", err)
	}

	t.Setenv("PR_REVIEW_FAILURE", "malformed")
	if _, err := client.ListReviewTargets(); err == nil {
		t.Error("une réponse JSON invalide de ListReviewTargets doit être refusée")
	}
	if _, err := client.GeneratePRReview(models.PRReviewOptions{}); err == nil {
		t.Error("une réponse JSON invalide de GeneratePRReview doit être refusée")
	}
	if _, err := client.PublishPRReview(121, "approve", "rapport markdown"); err == nil {
		t.Error("une réponse JSON invalide de PublishPRReview doit être refusée")
	}
}

func TestPRReviewTargetLoadFailureAndGenerationCancellation(t *testing.T) {
	loadFailure := &prReviewTestClient{targetsErr: errors.New("gh indisponible")}
	app := newPRReviewTestApp(t, loadFailure)
	runCmdDepth(t, app, sendKey(app, "7"), 0)
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "gh indisponible") {
		t.Fatalf("l'erreur de chargement des cibles devrait être visible :\n%s", rendered)
	}

	cancelClient := &prReviewTestClient{}
	app = newPRReviewTestApp(t, cancelClient)
	runCmdDepth(t, app, sendKey(app, "7"), 0)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	_ = sendKey(app, "enter")
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Génération") {
		t.Fatalf("l'état de génération devrait être affiché avant l'annulation :\n%s", rendered)
	}
	runCmdDepth(t, app, sendKey(app, "esc"), 0)
	if cancelClient.cancelCalls != 1 {
		t.Fatalf("CancelGeneration appelé %d fois, attendu 1", cancelClient.cancelCalls)
	}
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Commande") {
		t.Fatalf("l'annulation devrait revenir à la saisie facultative de commande :\n%s", rendered)
	}
}

func TestPRReviewTargetCancellationDoesNotGenerate(t *testing.T) {
	client := &prReviewTestClient{}
	app := newPRReviewTestApp(t, client)
	runCmdDepth(t, app, sendKey(app, "7"), 0)
	runCmdDepth(t, app, sendKey(app, "down"), 0)
	runCmdDepth(t, app, sendKey(app, "down"), 0)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if client.reviewCalls != 0 {
		t.Fatalf("une cible annulée ne doit pas démarrer de review, appels=%d", client.reviewCalls)
	}
	if rendered := stripANSI(app.View()); strings.Contains(rendered, "Commande de vérification") {
		t.Fatalf("le retour de la sélection ne doit pas ouvrir la saisie de vérification :\n%s", rendered)
	}
}

func TestPRReviewViewerShowsGenerationExportAndPublicationErrors(t *testing.T) {
	t.Run("erreur de génération", func(t *testing.T) {
		client := &prReviewTestClient{reviewErr: errors.New("review backend refusée")}
		app := newPRReviewTestApp(t, client)
		runCmdDepth(t, app, sendKey(app, "7"), 0)
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		if rendered := stripANSI(app.View()); !strings.Contains(rendered, "review backend refusée") {
			t.Fatalf("l'erreur de génération devrait être visible :\n%s", rendered)
		}
		sendKey(app, "r")
		if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Choisir une PR") {
			t.Fatalf("R devrait revenir à la liste des cibles :\n%s", rendered)
		}
	})

	t.Run("erreurs d'export et de publication", func(t *testing.T) {
		client := &prReviewTestClient{
			review: &models.PRReviewResult{
				Success: true, PRNumber: 121, BaseRef: "dev", HeadRef: "feat/review",
				Verdict: "approve", Markdown: "# Review",
			},
			publishErr: errors.New("publication refusée"),
		}
		app := newPRReviewTestApp(t, client)
		runCmdDepth(t, app, sendKey(app, "7"), 0)
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		runCmdDepth(t, app, sendKey(app, "s"), 0)
		if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Review exportée dans review_pr/") {
			t.Fatalf("l'export réussi devrait être confirmé :\n%s", rendered)
		}
		client.saveErr = errors.New("disque plein")
		runCmdDepth(t, app, sendKey(app, "s"), 0)
		if rendered := stripANSI(app.View()); !strings.Contains(rendered, "disque plein") {
			t.Fatalf("l'erreur d'export devrait être visible :\n%s", rendered)
		}
		sendKey(app, "p")
		runCmdDepth(t, app, sendKey(app, "enter"), 0)
		if rendered := stripANSI(app.View()); !strings.Contains(rendered, "publication refusée") {
			t.Fatalf("l'erreur de publication devrait être visible :\n%s", rendered)
		}
	})
}

func TestPRReviewViewerRejectsUnusableGenerationResults(t *testing.T) {
	tests := []struct {
		name        string
		review      *models.PRReviewResult
		wantMessage string
	}{
		{
			name:        "rapport absent",
			wantMessage: "Le backend n'a pas renvoyé de rapport de review exploitable.",
		},
		{
			name:        "refus backend",
			review:      &models.PRReviewResult{Error: "aucune donnée exploitable"},
			wantMessage: "aucune donnée exploitable",
		},
		{
			name:        "markdown vide",
			review:      &models.PRReviewResult{Success: true},
			wantMessage: "Le backend n'a pas renvoyé de rapport de review exploitable.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &prReviewTestClient{review: tt.review}
			app := newPRReviewTestApp(t, client)
			runCmdDepth(t, app, sendKey(app, "7"), 0)
			runCmdDepth(t, app, sendKey(app, "enter"), 0)
			runCmdDepth(t, app, sendKey(app, "enter"), 0)
			if rendered := stripANSI(app.View()); !strings.Contains(rendered, tt.wantMessage) {
				t.Fatalf("le résultat inutilisable devrait être signalé :\n%s", rendered)
			}
		})
	}
}

func TestPRReviewHomeAndTargetSelection(t *testing.T) {
	client := bridge.NewBackendClient(".", true, true)
	app := tui.NewApp(client, true)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)

	runCmdDepth(t, app, sendKey(app, "7"), 0)
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "PR #121") {
		t.Fatalf("la liste des cibles PR devrait apparaître dans le studio :\n%s", rendered)
	}
	sendKey(app, "enter")
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Vérification isolée") ||
		strings.Contains(rendered, "Analyse rapide") {
		t.Fatalf("la sélection d'une PR devrait mener directement à la vérification isolée :\n%s", rendered)
	}
	sendKey(app, "esc")
	sendKey(app, "down")
	sendKey(app, "enter")
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Branche de base") {
		t.Fatalf("la sélection manuelle devrait demander la branche de base :\n%s", rendered)
	}
	sendKey(app, "enter")
	sendKey(app, "enter")
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Vérification isolée") {
		t.Fatalf("la sélection manuelle devrait mener à la saisie de vérification isolée :\n%s", rendered)
	}
}

func TestShowPRReviewFlowUsesManualBranches(t *testing.T) {
	client := &fakeViewClient{}
	input := strings.Join([]string{"B", "release", "feat/manual", "", "R"}, "\n") + "\n"
	views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
		IsGitRepo: true, Branch: "feat/test",
	})
	if client.prReviewOptions.BaseRef != "RELEASE" || client.prReviewOptions.HeadRef != "FEAT/MANUAL" {
		t.Fatalf("les branches saisies devraient être conservées : %+v", client.prReviewOptions)
	}
	if !client.prReviewOptions.UseWorktree || client.prReviewOptions.RunChecks || client.prReviewOptions.CheckCmd != "" {
		t.Fatalf("la vérification vide doit rester désactivée en worktree : %+v", client.prReviewOptions)
	}
}

func TestShowPRReviewFlowUsesDefaultBranches(t *testing.T) {
	client := &fakeViewClient{
		prReviewTargets: &models.ReviewTargetsResponse{Success: true},
	}
	input := strings.Join([]string{"B", "", "", "", "R"}, "\n") + "\n"
	views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
		IsGitRepo: true, Branch: "feat/test",
	})
	if client.prReviewOptions.BaseRef != "dev" || client.prReviewOptions.HeadRef != "HEAD" {
		t.Fatalf("les valeurs par défaut dev/HEAD devraient être utilisées : %+v", client.prReviewOptions)
	}
}

func TestShowPRReviewFlowReportsExportFailure(t *testing.T) {
	client := &fakeViewClient{saveMdErr: errors.New("disque plein")}
	input := strings.Join([]string{"P1", "", "S", "R"}, "\n") + "\n"
	output := captureStdout(t, func() {
		views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
			IsGitRepo: true, Branch: "feat/test",
		})
	})
	if !strings.Contains(output, "disque plein") {
		t.Fatalf("l'erreur d'export devrait être affichée :\n%s", output)
	}
}

func TestShowPRReviewFlowReportsTargetLoadingFailure(t *testing.T) {
	client := &fakeViewClient{prReviewTargetsErr: errors.New("gh indisponible")}
	output := captureStdout(t, func() {
		views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader("\n")), client, &models.RepoStatus{
			IsGitRepo: true, Branch: "feat/test",
		})
	})
	if !strings.Contains(output, "gh indisponible") {
		t.Fatalf("l'erreur de chargement des cibles devrait être affichée :\n%s", output)
	}
}

func TestShowPRReviewFlowDisplaysGitHubWarningAndAllowsCancel(t *testing.T) {
	client := &fakeViewClient{
		prReviewTargets: &models.ReviewTargetsResponse{
			Success: true, GHWarning: "gh auth login requis",
		},
	}
	output := captureStdout(t, func() {
		views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader("R\n")), client, &models.RepoStatus{
			IsGitRepo: true, Branch: "feat/test",
		})
	})
	if !strings.Contains(output, "gh auth login requis") {
		t.Fatalf("l'avertissement GitHub devrait être visible :\n%s", output)
	}
	if client.prReviewGenerateCalls != 0 {
		t.Fatalf("l'annulation de sélection ne doit pas générer de review, appels=%d", client.prReviewGenerateCalls)
	}
}

func TestShowPRReviewFlowReportsGenerationFailure(t *testing.T) {
	client := &fakeViewClient{prReviewErr: errors.New("service de review indisponible")}
	input := strings.Join([]string{"P1", "", ""}, "\n") + "\n"
	output := captureStdout(t, func() {
		views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
			IsGitRepo: true, Branch: "feat/test",
		})
	})
	if !strings.Contains(output, "service de review indisponible") {
		t.Fatalf("l'erreur de génération devrait être affichée :\n%s", output)
	}
}

func TestShowPRReviewFlowPublishesAfterConfirmation(t *testing.T) {
	client := &fakeViewClient{}
	input := strings.Join([]string{"P1", "", "P", "o", ""}, "\n") + "\n"
	output := captureStdout(t, func() {
		views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
			IsGitRepo: true, Branch: "feat/test",
		})
	})
	if client.publishReviewCalls != 1 || !strings.Contains(output, "review publiée") {
		t.Fatalf("la publication confirmée devrait réussir, appels=%d :\n%s", client.publishReviewCalls, output)
	}
}

func TestPRReviewPublishConfirmationAcceptsEnter(t *testing.T) {
	dir := t.TempDir()
	client := bridge.NewMockClientWithAppRoot(dir, dir)
	app := tui.NewAppWithAppRoot(client, true, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)

	runCmdDepth(t, app, sendKey(app, "7"), 0)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "PR #121") || !strings.Contains(rendered, "verdict : approve") {
		t.Fatalf("la review simulée devrait être générée avant publication :\n%s", rendered)
	}

	sendKey(app, "p")
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Entrée / Y") {
		t.Fatalf("la confirmation devrait indiquer qu'Entrée valide la publication :\n%s", rendered)
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if rendered := stripANSI(app.View()); !strings.Contains(rendered, "Mode mock : review publiée") {
		t.Fatalf("Entrée devrait confirmer la publication simulée :\n%s", rendered)
	}
}

func TestPRReviewExportFilePath(t *testing.T) {
	review := &models.PRReviewResult{
		PRNumber: 121, HeadRef: "feat/pr-review", Markdown: "# Review de PR",
	}
	got := views.PRReviewExportFilePath(review)
	expected := filepath.Join("review_pr", "review_pr_121_feat-pr-review.md")
	if got != expected {
		t.Fatalf("nom de fichier = %q, valeur attendue %q", got, expected)
	}

	dir := t.TempDir()
	client := bridge.NewMockClientWithAppRoot(dir, dir)
	if err := client.SaveMarkdownFile(got, review.Markdown); err != nil {
		t.Fatalf("enregistrement de la review dans le sous-dossier : %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, got)); err != nil {
		t.Fatalf("le rapport devrait être présent dans review_pr : %v", err)
	}
}

func TestPRReviewExportFilePathUsesSafeDefaults(t *testing.T) {
	for _, tt := range []struct {
		name   string
		review *models.PRReviewResult
		want   string
	}{
		{name: "rapport absent", want: filepath.Join("review_pr", "review_branche.md")},
		{
			name:   "branche sans caractères sûrs",
			review: &models.PRReviewResult{HeadRef: "///"},
			want:   filepath.Join("review_pr", "review_branche.md"),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := views.PRReviewExportFilePath(tt.review); got != tt.want {
				t.Fatalf("chemin d'export = %q, valeur attendue %q", got, tt.want)
			}
		})
	}
}

func TestShowPRReviewFlowDoesNotPublishWithoutConfirmation(t *testing.T) {
	client := &fakeViewClient{}
	input := strings.Join([]string{"P1", "", "P", "n", "R"}, "\n") + "\n"
	views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
		IsGitRepo: true, Branch: "feat/test",
	})
	if client.publishReviewCalls != 0 {
		t.Fatalf("la publication aurait dû être annulée, appels observés : %d", client.publishReviewCalls)
	}
	if client.prReviewOptions.RunChecks || client.prReviewOptions.CheckCmd != "" {
		t.Fatalf("une commande vide ne devrait pas lancer de vérification : %+v", client.prReviewOptions)
	}
}

func TestShowPRReviewFlowKeepsPublicationErrorVisible(t *testing.T) {
	client := &fakeViewClient{publishReviewErr: errors.New("authentification GitHub refusée")}
	input := strings.Join([]string{"P1", "", "P", "o", "", "R"}, "\n") + "\n"

	output := captureStdout(t, func() {
		views.ShowPRReviewFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
			IsGitRepo: true, Branch: "feat/test",
		})
	})

	if client.publishReviewCalls != 1 {
		t.Fatalf("une publication confirmée était attendue, appels observés : %d", client.publishReviewCalls)
	}
	if !strings.Contains(output, "authentification GitHub refusée") {
		t.Fatalf("le motif de l'échec devrait être affiché :\n%s", output)
	}
	if !strings.Contains(output, "Appuyez sur Entrée pour continuer") {
		t.Fatalf("le message d'échec devrait attendre une validation avant de disparaître :\n%s", output)
	}
}
