package cli_test

import (
	"bufio"
	"errors"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/tui"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
	tea "github.com/charmbracelet/bubbletea"
)

type prFrontendTestClient struct {
	bridge.BackendClient
	branches    *models.PRBranchesResponse
	branchesErr error
	proposal    *models.PRProposal
	genErr      error
	pushRes     *models.ActionResult
	pushErr     error
	createRes   *models.CreatePRResponse
	createErr   error

	pushCalls   int
	genCalls    int
	createCalls int
	cancelCalls int
	lastBase    string
	lastFb      string
	lastReq     models.CreatePRRequest
}

func (c *prFrontendTestClient) ListPRBranches() (*models.PRBranchesResponse, error) {
	if c.branchesErr != nil {
		return nil, c.branchesErr
	}
	if c.branches != nil {
		return c.branches, nil
	}
	return &models.PRBranchesResponse{
		Success:         true,
		CurrentBranch:   "feat/pr-cli-136",
		IsPushed:        true,
		DefaultBase:     "dev",
		BaseBranches:    []string{"dev", "main"},
		GHAvailable:     true,
		GHAuthenticated: true,
	}, nil
}

func (c *prFrontendTestClient) GeneratePR(baseBranch, feedback string) (*models.PRProposal, error) {
	return c.GeneratePRWithProgress(baseBranch, feedback, nil)
}

func (c *prFrontendTestClient) GeneratePRWithProgress(
	baseBranch, feedback string,
	onProgress func(models.GenerationProgress),
) (*models.PRProposal, error) {
	c.genCalls++
	c.lastBase = baseBranch
	c.lastFb = feedback
	if onProgress != nil {
		onProgress(models.GenerationProgress{Event: "progress", Phase: "generating", OutputTokens: 12})
	}
	if c.genErr != nil {
		return nil, c.genErr
	}
	if c.proposal != nil {
		return c.proposal, nil
	}
	title := "feat(cli): studio de création de Pull Request"
	if strings.TrimSpace(feedback) != "" {
		title = "feat(cli): " + strings.TrimSpace(feedback)
	}
	return &models.PRProposal{
		Success:     true,
		Title:       title,
		Body:        "## Contexte\nAjout du frontend CLI de création de PR.",
		BaseBranch:  baseBranch,
		HeadBranch:  "feat/pr-cli-136",
		CommitCount: 2,
	}, nil
}

func (c *prFrontendTestClient) Push() (*models.ActionResult, error) {
	c.pushCalls++
	if c.pushErr != nil {
		return nil, c.pushErr
	}
	if c.pushRes != nil {
		return c.pushRes, nil
	}
	return &models.ActionResult{Success: true, Message: "Branche poussée sur origin."}, nil
}

func (c *prFrontendTestClient) CreatePR(req models.CreatePRRequest) (*models.CreatePRResponse, error) {
	c.createCalls++
	c.lastReq = req
	if c.createErr != nil {
		return nil, c.createErr
	}
	if c.createRes != nil {
		return c.createRes, nil
	}
	return &models.CreatePRResponse{
		Success: true,
		URL:     "https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/152",
		Draft:   req.Draft,
		Message: "Pull Request créée avec succès.",
	}, nil
}

func (c *prFrontendTestClient) CancelGeneration() bool {
	c.cancelCalls++
	return true
}

func newPRTestApp(t *testing.T, client *prFrontendTestClient) *tui.AppModel {
	t.Helper()
	dir := t.TempDir()
	client.BackendClient = bridge.NewMockClientWithAppRoot(dir, dir)
	app := tui.NewAppWithAppRoot(client, true, dir)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	runCmdDepth(t, app, app.Init(), 0)
	return app
}

func TestPRStudioHomeMenuKeepsConfigLast(t *testing.T) {
	client := &prFrontendTestClient{}
	app := newPRTestApp(t, client)
	home := stripANSI(app.View())

	idxPR := strings.Index(home, "[6]")
	idxReview := strings.Index(home, "[7]")
	idxConfig := strings.Index(home, "[8]")
	if idxPR < 0 || idxReview < 0 || idxConfig < 0 {
		t.Fatalf("les entrées [6] Créer une PR, [7] Review PR et [8] Configuration sont attendues :\n%s", home)
	}
	if !(idxPR < idxReview && idxReview < idxConfig) {
		t.Fatalf("Configuration doit rester le dernier menu (indices: [6]=%d, [7]=%d, [8]=%d)", idxPR, idxReview, idxConfig)
	}
}

func TestPRStudioHappyPathDraftEditAndFeedback(t *testing.T) {
	client := &prFrontendTestClient{}
	app := newPRTestApp(t, client)

	runCmdDepth(t, app, sendKey(app, "6"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "Choisir la branche cible") || !strings.Contains(out, "dev") {
		t.Fatalf("sélection de la branche cible attendue :\n%s", out)
	}

	// Sélectionner dev (défaut) et générer
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "feat(cli): studio de création de Pull Request") {
		t.Fatalf("prévisualisation du titre généré attendue :\n%s", out)
	}

	// Éditer le titre ([T])
	sendKey(app, "t")
	sendKey(app, "ctrl+u")
	for _, r := range "feat(pr): titre édite" {
		sendKey(app, string(r))
	}
	sendKey(app, "enter")
	if out := stripANSI(app.View()); !strings.Contains(out, "feat(pr): titre édite") {
		t.Fatalf("le titre modifié devrait s'afficher :\n%s", out)
	}

	// Régénérer avec feedback ([R])
	sendKey(app, "r")
	for _, r := range "ajoute details tests" {
		sendKey(app, string(r))
	}
	runCmdDepth(t, app, sendKey(app, "enter"), 0)
	if client.lastFb != "ajoute details tests" || client.genCalls != 2 {
		t.Fatalf("régénération attendue avec feedback, appels=%d fb=%q", client.genCalls, client.lastFb)
	}

	// Créer en brouillon ([D]) -> annuler d'abord ([N]), puis confirmer ([Y])
	sendKey(app, "d")
	if client.createCalls != 0 {
		t.Fatalf("aucune PR ne doit être créée sans confirmation")
	}
	sendKey(app, "n")
	if client.createCalls != 0 {
		t.Fatalf("l'annulation ne doit pas créer de PR")
	}
	sendKey(app, "d")
	runCmdDepth(t, app, sendKey(app, "y"), 0)
	if client.createCalls != 1 || !client.lastReq.Draft {
		t.Fatalf("création draft attendue, appels=%d req=%+v", client.createCalls, client.lastReq)
	}
	if out := stripANSI(app.View()); !strings.Contains(out, "https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/152") {
		t.Fatalf("URL de la PR créée attendue :\n%s", out)
	}
}

func TestPRStudioUnpushedBranchPushAndCancelGeneration(t *testing.T) {
	client := &prFrontendTestClient{
		branches: &models.PRBranchesResponse{
			Success:         true,
			CurrentBranch:   "feat/unpushed",
			IsPushed:        false,
			DefaultBase:     "dev",
			BaseBranches:    []string{"dev", "main"},
			GHAvailable:     true,
			GHAuthenticated: true,
		},
	}
	app := newPRTestApp(t, client)
	runCmdDepth(t, app, sendKey(app, "6"), 0)
	sendKey(app, "enter") // ouvre la modale de push
	if out := stripANSI(app.View()); !strings.Contains(out, "non poussée sur origin") {
		t.Fatalf("invite de push attendue :\n%s", out)
	}
	runCmdDepth(t, app, sendKey(app, "o"), 0)
	if client.pushCalls != 1 {
		t.Fatalf("Push attendu 1 fois, obtenu %d", client.pushCalls)
	}

	// Test d'annulation pendant la génération
	cancelClient := &prFrontendTestClient{}
	appCancel := newPRTestApp(t, cancelClient)
	runCmdDepth(t, appCancel, sendKey(appCancel, "6"), 0)
	sendKey(appCancel, "enter") // lance la génération sans consommer le résultat
	_ = sendKey(appCancel, "esc")
	if cancelClient.cancelCalls != 1 {
		t.Fatalf("CancelGeneration attendu 1 fois, obtenu %d", cancelClient.cancelCalls)
	}
}

func TestPRStudioErrorsAndEmptyBranches(t *testing.T) {
	errClient := &prFrontendTestClient{branchesErr: errors.New("gh absent")}
	app := newPRTestApp(t, errClient)
	runCmdDepth(t, app, sendKey(app, "6"), 0)
	if out := stripANSI(app.View()); !strings.Contains(out, "gh absent") {
		t.Fatalf("erreur ListPRBranches attendue :\n%s", out)
	}

	emptyClient := &prFrontendTestClient{
		branches: &models.PRBranchesResponse{
			Success: true, CurrentBranch: "dev", BaseBranches: nil,
		},
	}
	app2 := newPRTestApp(t, emptyClient)
	runCmdDepth(t, app2, sendKey(app2, "6"), 0)
	if out := stripANSI(app2.View()); !strings.Contains(out, "Aucune branche cible") {
		t.Fatalf("erreur aucune branche cible attendue :\n%s", out)
	}
}

func TestShowCreatePRFlowClassic(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	t.Run("création confirmée après push et édition titre", func(t *testing.T) {
		client := &prFrontendTestClient{
			branches: &models.PRBranchesResponse{
				Success:         true,
				CurrentBranch:   "feat/classic",
				IsPushed:        false,
				DefaultBase:     "dev",
				BaseBranches:    []string{"dev", "main"},
				GHAvailable:     true,
				GHAuthenticated: true,
			},
		}
		// Choix branche 1 (dev), push oui, éditer titre, créer (V), confirmer oui, Entrée
		input := strings.Join([]string{"1", "o", "T", "feat(cli): titre manuel", "V", "o", ""}, "\n") + "\n"
		output := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
				IsGitRepo: true, Branch: "feat/classic",
			})
		})
		if client.pushCalls != 1 || client.createCalls != 1 {
			t.Fatalf("push=1 et create=1 attendus, obtenu push=%d create=%d", client.pushCalls, client.createCalls)
		}
		if client.lastReq.Title != "feat(cli): titre manuel" {
			t.Fatalf("titre transmis = %q, attendu 'feat(cli): titre manuel'", client.lastReq.Title)
		}
		if !strings.Contains(output, "pull/152") {
			t.Fatalf("URL de PR attendue dans la sortie :\n%s", output)
		}
	})

	t.Run("aucune création sans confirmation explicite", func(t *testing.T) {
		client := &prFrontendTestClient{}
		// Choix 1 (dev), créer (V), refuser (n), annuler (A), Entrée
		input := strings.Join([]string{"1", "V", "n", "A", ""}, "\n") + "\n"
		captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(input)), client, &models.RepoStatus{
				IsGitRepo: true, Branch: "feat/pr-cli-136",
			})
		})
		if client.createCalls != 0 {
			t.Fatalf("CreatePR ne doit pas être appelé sans confirmation, appels=%d", client.createCalls)
		}
	})
}

func TestPRStudioBranchNavigationAndModalsCoverage(t *testing.T) {
	// 1. Navigation dans la liste des branches + annulation via "Annuler"
	client := &prFrontendTestClient{}
	app := newPRTestApp(t, client)
	runCmdDepth(t, app, sendKey(app, "6"), 0)
	sendKey(app, "down") // main
	sendKey(app, "up")   // dev
	sendKey(app, "down") // main
	sendKey(app, "down") // Annuler
	sendKey(app, "enter")
	if client.genCalls != 0 {
		t.Fatalf("l'annulation de la sélection ne doit pas générer de PR")
	}

	// 2. Invite push : basculer vers "Continuer sans pousser" + refuser création car non poussée
	unpushed := &prFrontendTestClient{
		branches: &models.PRBranchesResponse{
			Success:         true,
			CurrentBranch:   "feat/unpushed",
			IsPushed:        false,
			DefaultBase:     "dev",
			BaseBranches:    []string{"dev", "main"},
			GHAvailable:     false,
			GHAuthenticated: false,
			GHError:         "gh absent",
		},
	}
	appUn := newPRTestApp(t, unpushed)
	runCmdDepth(t, appUn, sendKey(appUn, "6"), 0)
	if out := stripANSI(appUn.View()); !strings.Contains(out, "gh absent") {
		t.Fatalf("avertissement gh absent attendu :\n%s", out)
	}
	sendKey(appUn, "enter") // prPushPrompt
	sendKey(appUn, "right") // pushYes = false
	runCmdDepth(t, appUn, sendKey(appUn, "enter"), 0)
	if unpushed.pushCalls != 0 || unpushed.genCalls != 1 {
		t.Fatalf("attendu push=0 gen=1, obtenu push=%d gen=%d", unpushed.pushCalls, unpushed.genCalls)
	}
	// Modale feedback : Esc puis Enter vide
	sendKey(appUn, "r")
	sendKey(appUn, "esc")
	sendKey(appUn, "r")
	runCmdDepth(t, appUn, sendKey(appUn, "enter"), 0)
	// Modale titre : Esc
	sendKey(appUn, "t")
	sendKey(appUn, "esc")
	// Scroll viewport & souris
	sendKey(appUn, "down")
	sendKey(appUn, "up")
	sendKey(appUn, "pgdown")
	sendKey(appUn, "pgup")
	appUn.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	// Tenter de créer alors que non poussée
	sendKey(appUn, "v")
	sendKey(appUn, "right") // confirmYes = true
	sendKey(appUn, "enter")
	if unpushed.createCalls != 0 {
		t.Fatalf("CreatePR ne doit pas être appelé si la branche n'est pas poussée")
	}
	if out := stripANSI(appUn.View()); !strings.Contains(out, "poussée sur origin") {
		t.Fatalf("message de branche non poussée attendu :\n%s", out)
	}
	// Sortie par Esc
	sendKey(appUn, "esc")
}

func TestPRStudioErrorPathsCoverage(t *testing.T) {
	// 1. Échec du push
	pushFail := &prFrontendTestClient{
		branches: &models.PRBranchesResponse{
			Success: true, CurrentBranch: "feat/x", IsPushed: false,
			DefaultBase: "dev", BaseBranches: []string{"dev"},
			GHAvailable: true, GHAuthenticated: true,
		},
		pushErr: errors.New("push refusé"),
	}
	appPush := newPRTestApp(t, pushFail)
	runCmdDepth(t, appPush, sendKey(appPush, "6"), 0)
	sendKey(appPush, "enter")
	runCmdDepth(t, appPush, sendKey(appPush, "o"), 0)
	if out := stripANSI(appPush.View()); !strings.Contains(out, "push refusé") {
		t.Fatalf("erreur de push attendue :\n%s", out)
	}

	// 2. Échec de génération
	genFail := &prFrontendTestClient{genErr: errors.New("ollama timeout")}
	appGen := newPRTestApp(t, genFail)
	runCmdDepth(t, appGen, sendKey(appGen, "6"), 0)
	runCmdDepth(t, appGen, sendKey(appGen, "enter"), 0)
	if out := stripANSI(appGen.View()); !strings.Contains(out, "ollama timeout") {
		t.Fatalf("erreur de génération attendue :\n%s", out)
	}

	// 3. Échec de création PR
	createFail := &prFrontendTestClient{createErr: errors.New("pr déjà existante")}
	appCreate := newPRTestApp(t, createFail)
	runCmdDepth(t, appCreate, sendKey(appCreate, "6"), 0)
	runCmdDepth(t, appCreate, sendKey(appCreate, "enter"), 0)
	sendKey(appCreate, "v")
	runCmdDepth(t, appCreate, sendKey(appCreate, "y"), 0)
	if out := stripANSI(appCreate.View()); !strings.Contains(out, "pr déjà existante") {
		t.Fatalf("erreur de création PR attendue :\n%s", out)
	}
	sendKey(appCreate, "enter") // ferme prDone
}

func TestShowCreatePRFlowClassicEdgeCases(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	t.Run("erreur chargement branches et aucune branche", func(t *testing.T) {
		cErr := &prFrontendTestClient{branchesErr: errors.New("erreur branches")}
		out := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader("\n")), cErr, nil)
		})
		if !strings.Contains(out, "erreur branches") {
			t.Fatalf("erreur branches attendue :\n%s", out)
		}

		cEmpty := &prFrontendTestClient{
			branches: &models.PRBranchesResponse{Success: true, CurrentBranch: "dev", BaseBranches: nil},
		}
		out2 := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader("\n")), cEmpty, nil)
		})
		if !strings.Contains(out2, "Aucune branche cible") {
			t.Fatalf("message aucune branche cible attendu :\n%s", out2)
		}
	})

	t.Run("avertissement gh, annulation branche", func(t *testing.T) {
		c := &prFrontendTestClient{
			branches: &models.PRBranchesResponse{
				Success: true, CurrentBranch: "feat/a", IsPushed: true,
				DefaultBase: "dev", BaseBranches: []string{"dev"},
				GHAvailable: false, GHError: "gh manquant",
			},
		}
		out := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader("A\n")), c, nil)
		})
		if !strings.Contains(out, "gh manquant") {
			t.Fatalf("avertissement gh manquant attendu :\n%s", out)
		}
	})

	t.Run("erreur génération puis régénération et création draft en échec puis succès", func(t *testing.T) {
		c := &prFrontendTestClient{
			genErr:    errors.New("llm indisponible"),
			createErr: errors.New("creation refusée"),
		}
		// Choix 1 (dev) -> erreur gen -> R (feedback) -> A (annule)
		input := strings.Join([]string{"1", "R", "test", "A", ""}, "\n") + "\n"
		out := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(input)), c, nil)
		})
		if !strings.Contains(out, "llm indisponible") {
			t.Fatalf("erreur génération attendue :\n%s", out)
		}

		c.genErr = nil
		inputDraft := strings.Join([]string{"1", "D", "o", "", "A", ""}, "\n") + "\n"
		outDraft := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(inputDraft)), c, nil)
		})
		if !strings.Contains(outDraft, "creation refusée") {
			t.Fatalf("erreur création draft attendue :\n%s", outDraft)
		}
	})
}

func TestPRStudioExtraStatesCoverage(t *testing.T) {
	// Test du rendu des modales (feedback, titre, confirmation draft) et états d'attente
	c := &prFrontendTestClient{
		branches: &models.PRBranchesResponse{
			Success: true, CurrentBranch: "feat/cov", IsPushed: true,
			DefaultBase: "dev", BaseBranches: []string{"dev"},
			GHAvailable: false, GHError: "",
		},
	}
	app := newPRTestApp(t, c)
	runCmdDepth(t, app, sendKey(app, "6"), 0)

	// Rendu prSelectBase avec avertissement gh par défaut (GHError vide)
	if out := stripANSI(app.View()); !strings.Contains(out, "indisponible") {
		t.Fatalf("avertissement gh par défaut attendu :\n%s", out)
	}
	// Curseur sur "Annuler"
	sendKey(app, "down")
	if out := stripANSI(app.View()); !strings.Contains(out, "Annuler") {
		t.Fatalf("option Annuler attendue :\n%s", out)
	}
	// Retour sur "dev" puis génération
	sendKey(app, "up")
	runCmdDepth(t, app, sendKey(app, "enter"), 0)

	// Ouverture et rendu de prFeedbackModal
	sendKey(app, "r")
	if out := stripANSI(app.View()); !strings.Contains(out, "consigne") {
		t.Fatalf("modale feedback attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Ouverture et rendu de prTitleModal
	sendKey(app, "t")
	if out := stripANSI(app.View()); !strings.Contains(out, "Éditer le titre") {
		t.Fatalf("modale titre attendue :\n%s", out)
	}
	sendKey(app, "esc")

	// Ouverture et rendu de prConfirmCreate en mode draft
	sendKey(app, "d")
	if out := stripANSI(app.View()); !strings.Contains(out, "draft") {
		t.Fatalf("modale de confirmation draft attendue :\n%s", out)
	}
	// Bascule confirmYes via left/right
	sendKey(app, "left")
	_ = app.View()
	sendKey(app, "right")
	_ = app.View()
	sendKey(app, "esc")

	// Erreurs sans err Go (res.Error) sur createPR
	cNoMsg := &prFrontendTestClient{
		createRes: &models.CreatePRResponse{Success: true, URL: "", Message: ""},
	}
	app2 := newPRTestApp(t, cNoMsg)
	runCmdDepth(t, app2, sendKey(app2, "6"), 0)
	runCmdDepth(t, app2, sendKey(app2, "enter"), 0)
	sendKey(app2, "v")
	runCmdDepth(t, app2, sendKey(app2, "y"), 0)
	if out := stripANSI(app2.View()); !strings.Contains(out, "créée avec succès") {
		t.Fatalf("message de succès par défaut attendu :\n%s", out)
	}

	cErrMsg := &prFrontendTestClient{
		createRes: &models.CreatePRResponse{Success: false, Error: "refus github"},
	}
	app3 := newPRTestApp(t, cErrMsg)
	runCmdDepth(t, app3, sendKey(app3, "6"), 0)
	runCmdDepth(t, app3, sendKey(app3, "enter"), 0)
	sendKey(app3, "v")
	runCmdDepth(t, app3, sendKey(app3, "y"), 0)
	if out := stripANSI(app3.View()); !strings.Contains(out, "refus github") {
		t.Fatalf("erreur res.Error attendue :\n%s", out)
	}

	// Erreur de génération via proposal.Error (sans err Go)
	cGenResErr := &prFrontendTestClient{
		proposal: &models.PRProposal{Success: false, Error: "prop invalide"},
	}
	app4 := newPRTestApp(t, cGenResErr)
	runCmdDepth(t, app4, sendKey(app4, "6"), 0)
	runCmdDepth(t, app4, sendKey(app4, "enter"), 0)
	if out := stripANSI(app4.View()); !strings.Contains(out, "prop invalide") {
		t.Fatalf("erreur proposal.Error attendue :\n%s", out)
	}
}

func TestShowCreatePRFlowClassicPushAndBranches(t *testing.T) {
	ui.SetNotificationsEnabled(false)
	defer ui.SetNotificationsEnabled(true)

	t.Run("branche non poussée : refus push puis succès push", func(t *testing.T) {
		c := &prFrontendTestClient{
			branches: &models.PRBranchesResponse{
				Success: true, CurrentBranch: "feat/unpushed", IsPushed: false,
				DefaultBase: "dev", BaseBranches: []string{"dev"},
				GHAvailable: true, GHAuthenticated: true,
			},
			pushRes:   &models.ActionResult{Success: true, Message: "Push OK"},
			createRes: &models.CreatePRResponse{Success: true, Message: "PR créée sans URL"},
		}
		// Choix 1 (dev) -> n (refus push initial) -> V -> n (refus push) -> V -> o (push) -> o (confirm) -> enter
		input := strings.Join([]string{"1", "n", "V", "n", "V", "o", "o", ""}, "\n") + "\n"
		out := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(input)), c, nil)
		})
		if !strings.Contains(out, "doit être poussée") || !strings.Contains(out, "Push OK") || !strings.Contains(out, "PR créée sans URL") {
			t.Fatalf("scénario push classique incomplet :\n%s", out)
		}
	})

	t.Run("branche non poussée : échec du push", func(t *testing.T) {
		c := &prFrontendTestClient{
			branches: &models.PRBranchesResponse{
				Success: true, CurrentBranch: "feat/unpushed", IsPushed: false,
				DefaultBase: "dev", BaseBranches: []string{"dev"},
				GHAvailable: true, GHAuthenticated: true,
			},
			pushRes: &models.ActionResult{Success: false, Error: "remote rejeté"},
		}
		// Choix 1 (dev) -> n (refus push initial) -> V -> o (tente push et échoue) -> enter
		input := strings.Join([]string{"1", "n", "V", "o", ""}, "\n") + "\n"
		out := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(input)), c, nil)
		})
		if !strings.Contains(out, "remote rejeté") {
			t.Fatalf("erreur échec du push attendue :\n%s", out)
		}
	})

	t.Run("régénération avec feedback vide", func(t *testing.T) {
		c := &prFrontendTestClient{
			genErr:    errors.New("panne llm"),
			createRes: &models.CreatePRResponse{Success: false, Error: "gh refuse"},
		}
		// Choix 1 -> R (feedback vide) -> A
		input := strings.Join([]string{"1", "R", "", "A", ""}, "\n") + "\n"
		out := captureStdout(t, func() {
			views.ShowCreatePRFlow(bufio.NewReader(strings.NewReader(input)), c, nil)
		})
		if !strings.Contains(out, "Régénération de la Pull Request") {
			t.Fatalf("régénération attendue :\n%s", out)
		}
	})
}
