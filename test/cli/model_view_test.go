package cli_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/ui"
	"gitelligence-cli/views"
)

// Tests du choix du modèle IA (issue #111) : vérification au démarrage,
// sélection par numéro ou par nom, modèle de session (--model) et option [L]
// de l'écran Configuration.

// ansiPattern retire les séquences de couleur et de curseur du terminal pour
// comparer le texte affiché.
var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func plainText(s string) string { return ansiPattern.ReplaceAllString(s, "") }

var serverModels = []string{"gemma4:26b", "llama3.2:latest", "mistral:7b"}

func resetSessionModel(t *testing.T) {
	t.Helper()
	bridge.SetSessionModel("")
	t.Cleanup(func() { bridge.SetSessionModel("") })
}

func modelClient(model string, ping *models.PingResponse, pingErr error) *fakeViewClient {
	return &fakeViewClient{
		cfgResp:    &models.ConfigResponse{Success: true, OllamaBaseURL: "http://ollama:11434", OllamaModel: model, TimeoutS: 300},
		pingResp:   ping,
		pingErr:    pingErr,
		saveCfgRes: &models.ActionResult{Success: true, Message: "saved"},
	}
}

func reachable(installed ...string) *models.PingResponse {
	return &models.PingResponse{Success: true, Reachable: true, LatencyMs: 5, InstalledModels: installed}
}

func runStartupCheck(t *testing.T, client *fakeViewClient, source views.ModelSource, input string) (bool, string) {
	t.Helper()
	var ok bool
	out := captureStdout(t, func() {
		ok = views.CheckModelAtStartup(bufio.NewReader(strings.NewReader(input)), client, source)
	})
	return ok, plainText(out)
}

func TestStartupModelCheckSkippedInMockModes(t *testing.T) {
	resetSessionModel(t)

	mockInterface := modelClient("absent", reachable(serverModels...), nil)
	mockInterface.isMock = true
	if ok, _ := runStartupCheck(t, mockInterface, views.ModelFromEnvFile, ""); !ok || mockInterface.pingCalls != 0 {
		t.Errorf("mock interface : ok=%v, pings=%d ; attendu aucun ping", ok, mockInterface.pingCalls)
	}

	mockAI := modelClient("absent", reachable(serverModels...), nil)
	mockAI.cfgResp.MockAI = true
	if ok, _ := runStartupCheck(t, mockAI, views.ModelFromEnvFile, ""); !ok || mockAI.pingCalls != 0 {
		t.Errorf("mock IA : ok=%v, pings=%d ; attendu aucun ping", ok, mockAI.pingCalls)
	}

	cfgErr := modelClient("absent", reachable(serverModels...), nil)
	cfgErr.cfgResp, cfgErr.cfgErr = nil, errors.New("config illisible")
	if ok, _ := runStartupCheck(t, cfgErr, views.ModelFromEnvFile, ""); !ok || cfgErr.pingCalls != 0 {
		t.Errorf("config illisible : ok=%v, pings=%d", ok, cfgErr.pingCalls)
	}
}

func TestStartupModelCheckConfiguredModelInstalled(t *testing.T) {
	resetSessionModel(t)
	client := modelClient("gemma4:26b", reachable(serverModels...), nil)

	ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "")

	if !ok || client.pingCalls != 1 || client.saveConfigCalls != 0 {
		t.Fatalf("ok=%v pings=%d saves=%d", ok, client.pingCalls, client.saveConfigCalls)
	}
	if !strings.Contains(out, "Modèle IA gemma4:26b disponible") || strings.Contains(out, "Modèles IA disponibles sur") {
		t.Errorf("le modèle installé doit être confirmé sans afficher le sélecteur :\n%s", out)
	}
}

func TestStartupModelCheckUnreachableServerDoesNotBlock(t *testing.T) {
	resetSessionModel(t)
	for name, client := range map[string]*fakeViewClient{
		"erreur":      modelClient("gemma4:26b", nil, errors.New("connexion refusée")),
		"injoignable": modelClient("gemma4:26b", &models.PingResponse{Reachable: false, Error: "timeout"}, nil),
		"nil":         modelClient("gemma4:26b", nil, nil),
	} {
		ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "")
		if !ok || client.saveConfigCalls != 0 {
			t.Errorf("%s : le démarrage ne doit pas être bloqué (ok=%v)", name, ok)
		}
		if !strings.Contains(out, "Serveur Ollama injoignable") || !strings.Contains(out, "gemma4:26b") {
			t.Errorf("%s : avertissement attendu :\n%s", name, out)
		}
	}
}

func TestStartupModelCheckNoModelInstalled(t *testing.T) {
	resetSessionModel(t)
	client := modelClient("gemma4:26b", reachable(), nil)

	ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "")

	if !ok {
		t.Fatal("un serveur sans modèle ne doit pas empêcher d'ouvrir l'application")
	}
	for _, want := range []string{"Aucun Modèle Installé", "ollama pull gemma4:26b", "ollama pull gemma4:12b", "Configuration > [L]"} {
		if !strings.Contains(out, want) {
			t.Errorf("texte %q manquant :\n%s", want, out)
		}
	}
}

func TestStartupModelCheckEnvModelMissingPickByIndexAndSave(t *testing.T) {
	resetSessionModel(t)
	client := modelClient("gemma4:12b", reachable(serverModels...), nil)

	// [2] puis Entrée : enregistrement par défaut dans le .env
	ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "2\n\n")

	if !ok || client.saveConfigCalls != 1 || client.lastSavedModel != "llama3.2:latest" {
		t.Fatalf("ok=%v saves=%d modèle=%q", ok, client.saveConfigCalls, client.lastSavedModel)
	}
	if bridge.SessionModel() != "" {
		t.Errorf("un choix enregistré ne doit pas rester en modèle de session : %q", bridge.SessionModel())
	}
	for _, want := range []string{"'gemma4:12b' (OLLAMA_MODEL du .env)", "[1] gemma4:26b", "[3] mistral:7b", "Modèle llama3.2:latest enregistré dans le .env"} {
		if !strings.Contains(out, want) {
			t.Errorf("texte %q manquant :\n%s", want, out)
		}
	}
}

func TestStartupModelCheckPickByNameKeepsEnvUnchanged(t *testing.T) {
	resetSessionModel(t)
	client := modelClient("gemma4:12b", reachable(serverModels...), nil)

	// Nom sans ":latest", puis refus d'écrire dans le .env
	ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "llama3.2\nn\n")

	if !ok || client.saveConfigCalls != 0 {
		t.Fatalf("ok=%v saves=%d : le .env ne doit pas être écrit", ok, client.saveConfigCalls)
	}
	if got := bridge.SessionModel(); got != "llama3.2:latest" {
		t.Errorf("modèle de session = %q, attendu llama3.2:latest", got)
	}
	if !strings.Contains(out, "utilisé pour cette session (.env inchangé)") {
		t.Errorf("confirmation de session attendue :\n%s", out)
	}
}

func TestStartupModelCheckFlagModelMissingNeverWritesEnv(t *testing.T) {
	resetSessionModel(t)
	bridge.SetSessionModel("inexistant")
	client := modelClient("inexistant", reachable(serverModels...), nil)

	ok, out := runStartupCheck(t, client, views.ModelFromFlag, "3\n")

	if !ok || client.saveConfigCalls != 0 {
		t.Fatalf("ok=%v saves=%d : --model ne doit jamais écrire le .env", ok, client.saveConfigCalls)
	}
	if got := bridge.SessionModel(); got != "mistral:7b" {
		t.Errorf("modèle de session = %q, attendu mistral:7b", got)
	}
	if !strings.Contains(out, "'inexistant' demandé avec --model") || strings.Contains(out, "Enregistrer") {
		t.Errorf("message --model attendu, sans question d'enregistrement :\n%s", out)
	}
}

func TestStartupModelCheckFlagModelInstalled(t *testing.T) {
	resetSessionModel(t)
	bridge.SetSessionModel("mistral:7b")
	client := modelClient("mistral:7b", reachable(serverModels...), nil)

	if ok, out := runStartupCheck(t, client, views.ModelFromFlag, ""); !ok || !strings.Contains(out, "Modèle IA mistral:7b disponible") {
		t.Errorf("ok=%v, sortie :\n%s", ok, out)
	}
	if bridge.SessionModel() != "mistral:7b" {
		t.Errorf("le modèle --model doit rester actif pour la session")
	}
}

func TestStartupModelCheckDefaultSourceAlwaysAsks(t *testing.T) {
	resetSessionModel(t)
	// Même si le défaut gemma4:26b est installé, aucun modèle n'a été choisi :
	// la liste est proposée, avec le défaut marqué « actuel ».
	client := modelClient("gemma4:26b", reachable(serverModels...), nil)

	ok, out := runStartupCheck(t, client, views.ModelFromDefault, "0\n")

	if ok {
		t.Error("0 doit permettre de quitter l'application")
	}
	if !strings.Contains(out, "Aucun modèle n'est configuré") || !strings.Contains(out, "gemma4:26b") || !strings.Contains(out, "(actuel)") {
		t.Errorf("sélecteur attendu :\n%s", out)
	}
	if client.saveConfigCalls != 0 || bridge.SessionModel() != "" {
		t.Error("quitter ne doit rien modifier")
	}
}

func TestStartupModelCheckInvalidInputsThenValidChoice(t *testing.T) {
	resetSessionModel(t)
	client := modelClient("absent", reachable(serverModels...), nil)

	ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "\n9\nphi3\n1\no\n")

	if !ok || client.lastSavedModel != "gemma4:26b" {
		t.Fatalf("ok=%v modèle=%q", ok, client.lastSavedModel)
	}
	if !strings.Contains(out, "Numéro invalide : choisissez entre 1 et 3") || !strings.Contains(out, "'phi3' n'est pas installé") {
		t.Errorf("messages d'erreur de saisie attendus :\n%s", out)
	}
}

func TestStartupModelCheckClosedInputQuitsOrStaysInSession(t *testing.T) {
	resetSessionModel(t)

	// Entrée standard fermée pendant le choix : arrêt propre.
	quit := modelClient("absent", reachable(serverModels...), nil)
	if ok, _ := runStartupCheck(t, quit, views.ModelFromEnvFile, ""); ok {
		t.Error("EOF pendant le choix doit arrêter l'application")
	}

	// Entrée fermée pendant la question d'enregistrement : jamais d'écriture.
	noAnswer := modelClient("absent", reachable(serverModels...), nil)
	if ok, _ := runStartupCheck(t, noAnswer, views.ModelFromEnvFile, "1\n"); !ok || noAnswer.saveConfigCalls != 0 {
		t.Errorf("ok=%v saves=%d : sans réponse, le .env ne doit pas être écrit", ok, noAnswer.saveConfigCalls)
	}
	if bridge.SessionModel() != "gemma4:26b" {
		t.Errorf("modèle de session = %q", bridge.SessionModel())
	}
}

func TestStartupModelCheckSaveFailureFallsBackToSession(t *testing.T) {
	for name, client := range map[string]*fakeViewClient{
		"erreur": {saveCfgErr: errors.New("disque plein")},
		"refus":  {saveCfgRes: &models.ActionResult{Success: false, Error: "lecture seule"}},
		"vide":   {},
	} {
		resetSessionModel(t)
		base := modelClient("absent", reachable(serverModels...), nil)
		client.cfgResp, client.pingResp = base.cfgResp, base.pingResp

		ok, out := runStartupCheck(t, client, views.ModelFromEnvFile, "3\no\n")

		if !ok || bridge.SessionModel() != "mistral:7b" {
			t.Errorf("%s : ok=%v session=%q", name, ok, bridge.SessionModel())
		}
		if !strings.Contains(out, "Sauvegarde Impossible") || !strings.Contains(out, "utilisé pour cette session") {
			t.Errorf("%s : carte d'erreur attendue :\n%s", name, out)
		}
	}
}

func TestPromptModelChoiceFindsLatestTagBothWays(t *testing.T) {
	installed := []string{"phi3", "llama3.2:latest"}
	cases := map[string]string{
		"phi3\n":              "phi3",
		"phi3:latest\n":       "phi3",
		"llama3.2\n":          "llama3.2:latest",
		"  llama3.2:latest\n": "llama3.2:latest",
	}
	for input, want := range cases {
		var got string
		var ok bool
		withNullStdout(t, func() {
			got, ok = views.PromptModelChoice(bufio.NewReader(strings.NewReader(input)), "http://x", installed, "", "annuler")
		})
		if !ok || got != want {
			t.Errorf("saisie %q : obtenu (%q, %v), attendu %q", input, got, ok, want)
		}
	}
}

func runConfigModelAction(t *testing.T, client *fakeViewClient, input string) string {
	t.Helper()
	client.dockerStatusQueue = []*models.DockerStatusResponse{{Success: true}}
	return plainText(captureStdout(t, func() {
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader(input)), client, nil, false)
	}))
}

func TestConfigViewChooseModelFromServerSaves(t *testing.T) {
	resetSessionModel(t)
	client := modelClient("gemma4:26b", reachable(serverModels...), nil)

	out := runConfigModelAction(t, client, "L\n3\n\n\nR\n")

	if client.saveConfigCalls != 1 || client.lastSavedModel != "mistral:7b" {
		t.Fatalf("saves=%d modèle=%q", client.saveConfigCalls, client.lastSavedModel)
	}
	if !strings.Contains(out, "[L]") || !strings.Contains(out, "Modèle mistral:7b enregistré dans le .env") || !strings.Contains(out, "Effort / Réflexion") {
		t.Errorf("sortie inattendue :\n%s", out)
	}
}

func TestConfigViewChooseModelEdgeCases(t *testing.T) {
	resetSessionModel(t)

	same := modelClient("gemma4:26b", reachable(serverModels...), nil)
	if out := runConfigModelAction(t, same, "L\n1\n\n\nR\n"); same.saveConfigCalls != 0 || !strings.Contains(out, "déjà le modèle configuré") {
		t.Errorf("choisir le modèle actuel ne doit rien écrire (saves=%d) :\n%s", same.saveConfigCalls, out)
	}

	cancel := modelClient("gemma4:26b", reachable(serverModels...), nil)
	if runConfigModelAction(t, cancel, "L\n0\nR\n"); cancel.saveConfigCalls != 0 {
		t.Error("0 doit annuler sans sauvegarde")
	}

	down := modelClient("gemma4:26b", nil, errors.New("connexion refusée"))
	if out := runConfigModelAction(t, down, "L\n\nR\n"); !strings.Contains(out, "Liste des Modèles Indisponible") || !strings.Contains(out, "connexion refusée") {
		t.Errorf("carte d'erreur attendue :\n%s", out)
	}

	empty := modelClient("gemma4:26b", reachable(), nil)
	if out := runConfigModelAction(t, empty, "L\n\nR\n"); !strings.Contains(out, "Aucun Modèle Installé") {
		t.Errorf("carte « aucun modèle » attendue :\n%s", out)
	}
}

func TestConfigViewPersistsSessionModelWhenChosenAgain(t *testing.T) {
	resetSessionModel(t)
	// Modèle de session actif (--model) : le re-choisir via [L] l'enregistre
	// dans le .env au lieu de répondre « aucune modification ».
	bridge.SetSessionModel("mistral:7b")
	client := modelClient("mistral:7b", reachable(serverModels...), nil)

	out := runConfigModelAction(t, client, "L\n3\n\n\nR\n")

	if client.lastSavedModel != "mistral:7b" {
		t.Errorf("modèle enregistré = %q", client.lastSavedModel)
	}
	if !strings.Contains(out, "session uniquement, .env inchangé") {
		t.Errorf("l'écran doit signaler un modèle de session :\n%s", out)
	}
}

func TestSessionModelOverridesEnvUntilNextSave(t *testing.T) {
	resetSessionModel(t)
	appRoot := t.TempDir()
	envPath := filepath.Join(appRoot, ".env")
	if err := os.WriteFile(envPath, []byte("OLLAMA_MODEL=gemma4:12b\nMOCK_AI=false\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if got := bridge.ReadModelFromEnvFile(appRoot); got != "gemma4:12b" {
		t.Errorf("ReadModelFromEnvFile = %q", got)
	}
	if got := bridge.LoadConfigFromEnv(appRoot, false).OllamaModel; got != "gemma4:12b" {
		t.Errorf("sans session, le .env fait foi : %q", got)
	}

	bridge.SetSessionModel("  mistral:7b ")
	if got := bridge.LoadConfigFromEnv(appRoot, false).OllamaModel; got != "mistral:7b" {
		t.Errorf("le modèle de session doit primer : %q", got)
	}
	data, _ := os.ReadFile(envPath)
	if !strings.Contains(string(data), "OLLAMA_MODEL=gemma4:12b") {
		t.Error("le modèle de session ne doit jamais écrire le .env")
	}

	if err := bridge.WriteEnvFile(envPath, "http://x:11434", "phi3", 60, false); err != nil {
		t.Fatal(err)
	}
	if bridge.SessionModel() != "" {
		t.Error("une sauvegarde du .env doit effacer le modèle de session")
	}
	if got := bridge.LoadConfigFromEnv(appRoot, false).OllamaModel; got != "phi3" {
		t.Errorf("après sauvegarde, le .env fait foi : %q", got)
	}
}

func TestReadModelFromEnvFileAbsentOrEmpty(t *testing.T) {
	missing := t.TempDir()
	if got := bridge.ReadModelFromEnvFile(missing); got != "" {
		t.Errorf("sans .env : %q", got)
	}
	empty := t.TempDir()
	_ = os.WriteFile(filepath.Join(empty, ".env"), []byte("# commentaire\nOLLAMA_MODEL=\nMOCK_AI=false\n"), 0644)
	if got := bridge.ReadModelFromEnvFile(empty); got != "" {
		t.Errorf("OLLAMA_MODEL vide : %q", got)
	}
	quoted := t.TempDir()
	_ = os.WriteFile(filepath.Join(quoted, ".env"), []byte("OLLAMA_MODEL=\"phi3\"\n"), 0644)
	if got := bridge.ReadModelFromEnvFile(quoted); got != "phi3" {
		t.Errorf("valeur entre guillemets : %q", got)
	}
}

func TestHelpDocumentsModelFlag(t *testing.T) {
	var buf bytes.Buffer
	ui.PrintHelp(&buf)
	out := buf.String()
	if !strings.Contains(out, "--model <valeur>") || !strings.Contains(out, "OLLAMA_MODEL du .env") {
		t.Errorf("l'aide doit documenter --model :\n%s", out)
	}
}

// --- Bout en bout : vrai backend Python contre un faux serveur Ollama HTTP ---

// fakeOllama imite /api/version et /api/tags et compte les appels à /api/tags.
type fakeOllama struct {
	*httptest.Server
	mu        sync.Mutex
	tagsCalls int
}

func (f *fakeOllama) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tagsCalls
}

func newFakeOllama(t *testing.T, installed ...string) *fakeOllama {
	t.Helper()
	f := &fakeOllama{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/version":
			_ = json.NewEncoder(w).Encode(map[string]string{"version": "0.9.0"})
		case "/api/tags":
			f.mu.Lock()
			f.tagsCalls++
			f.mu.Unlock()
			list := []map[string]string{}
			for _, m := range installed {
				list = append(list, map[string]string{"name": m})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"models": list})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

// realModelClient crée un client de production (Python réel, MOCK_AI=false)
// dont le .env applicatif temporaire pointe vers baseURL.
func realModelClient(t *testing.T, baseURL, model string) (bridge.BackendClient, string) {
	t.Helper()
	pythonBin, err := bridge.ResolvePythonBin(bridge.FindAppRoot())
	if err != nil {
		t.Skipf("interpréteur Python du projet introuvable : %v", err)
	}
	t.Setenv("PYTHON_BIN", pythonBin)
	t.Setenv("PYTHONPATH", filepath.Join(bridge.FindAppRoot(), "src"))
	t.Setenv("MOCK_AI", "false")
	t.Setenv("MOCK_INTERFACE", "false")
	t.Setenv("USE_DOCKER_LLM", "false")

	appRoot := t.TempDir()
	envPath := filepath.Join(appRoot, ".env")
	content := strings.Join([]string{
		"OLLAMA_BASE_URL=" + baseURL,
		"OLLAMA_MODEL=" + model,
		"OLLAMA_TIMEOUT_S=30",
		"MOCK_AI=false",
		"MOCK_INTERFACE=false",
		"USE_DOCKER_LLM=false",
	}, "\n") + "\n"
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return bridge.NewBackendClientWithAppRoot(t.TempDir(), appRoot, false, false, false), envPath
}

// startupWithRealClient lance la vérification de démarrage avec un client réel.
func startupWithRealClient(t *testing.T, client bridge.BackendClient, source views.ModelSource, input string) (bool, string) {
	t.Helper()
	var ok bool
	out := captureStdout(t, func() {
		ok = views.CheckModelAtStartup(bufio.NewReader(strings.NewReader(input)), client, source)
	})
	return ok, plainText(out)
}

func TestRealBackendStartupPicksModelFromServerAndSavesEnv(t *testing.T) {
	resetSessionModel(t)
	server := newFakeOllama(t, "gemma4:26b", "phi3:latest")
	client, envPath := realModelClient(t, server.URL, "absent:1b")

	ok, out := startupWithRealClient(t, client, views.ModelFromEnvFile, "phi3\n\n")

	if !ok {
		t.Fatalf("le choix d'un modèle installé doit laisser démarrer l'application :\n%s", out)
	}
	if calls := server.calls(); calls != 1 {
		t.Errorf("/api/tags appelé %d fois, attendu 1", calls)
	}
	for _, want := range []string{"'absent:1b' (OLLAMA_MODEL du .env)", "[1] gemma4:26b", "[2] phi3:latest", "Modèle phi3:latest enregistré dans le .env"} {
		if !strings.Contains(out, want) {
			t.Errorf("texte %q manquant :\n%s", want, out)
		}
	}
	data, _ := os.ReadFile(envPath)
	if !strings.Contains(string(data), "OLLAMA_MODEL=phi3:latest") || !strings.Contains(string(data), "OLLAMA_BASE_URL="+server.URL) {
		t.Errorf(".env inattendu après sauvegarde :\n%s", data)
	}
	if cfg, _ := client.GetConfig(); cfg.OllamaModel != "phi3:latest" {
		t.Errorf("modèle effectif = %q", cfg.OllamaModel)
	}
}

func TestRealBackendFlagModelInstalledLeavesEnvUntouched(t *testing.T) {
	resetSessionModel(t)
	server := newFakeOllama(t, "gemma4:26b", "phi3:latest")
	client, envPath := realModelClient(t, server.URL, "gemma4:26b")
	before, _ := os.ReadFile(envPath)

	bridge.SetSessionModel("phi3:latest")
	ok, out := startupWithRealClient(t, client, views.ModelFromFlag, "")

	if !ok || !strings.Contains(out, "Modèle IA phi3:latest disponible") {
		t.Fatalf("ok=%v :\n%s", ok, out)
	}
	if cfg, _ := client.GetConfig(); cfg.OllamaModel != "phi3:latest" {
		t.Errorf("--model doit primer sur le .env : %q", cfg.OllamaModel)
	}
	after, _ := os.ReadFile(envPath)
	if !bytes.Equal(before, after) {
		t.Errorf("--model ne doit pas modifier le .env")
	}
}

func TestRealBackendServerWithoutModelsAndUnreachableServer(t *testing.T) {
	resetSessionModel(t)
	empty := newFakeOllama(t)
	client, _ := realModelClient(t, empty.URL, "gemma4:26b")
	if ok, out := startupWithRealClient(t, client, views.ModelFromEnvFile, ""); !ok || !strings.Contains(out, "Aucun Modèle Installé") {
		t.Errorf("serveur vide : ok=%v :\n%s", ok, out)
	}

	down := newFakeOllama(t)
	downURL := down.URL
	down.Close()
	client, _ = realModelClient(t, downURL, "gemma4:26b")
	if ok, out := startupWithRealClient(t, client, views.ModelFromEnvFile, ""); !ok || !strings.Contains(out, "Serveur Ollama injoignable") {
		t.Errorf("serveur arrêté : ok=%v :\n%s", ok, out)
	}
}
