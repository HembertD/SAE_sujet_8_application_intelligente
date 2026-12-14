package cli_test

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/views"
)

func TestMaskAPIKeyAndProviderHelpers(t *testing.T) {
	if got := bridge.MaskAPIKey(""); got != "(non configurée)" {
		t.Errorf("clé vide : attendu '(non configurée)', obtenu %q", got)
	}
	if got := bridge.MaskAPIKey("short"); got != "••••" {
		t.Errorf("clé courte : attendu '••••', obtenu %q", got)
	}
	secret := "sk-proj-secret-value-9876"
	masked := bridge.MaskAPIKey(secret)
	if masked != "sk-p••••9876" {
		t.Errorf("clé longue : attendu 'sk-p••••9876', obtenu %q", masked)
	}
	if strings.Contains(masked, "secret-value") {
		t.Errorf("la clé masquée ne doit jamais exposer le corps du secret : %q", masked)
	}

	if got := bridge.ProviderDisplayName("openai"); got != "OpenAI (ChatGPT)" {
		t.Errorf("ProviderDisplayName(openai) inattendu : %q", got)
	}
	if got := bridge.ProviderDisplayName("anthropic"); got != "Anthropic (Claude)" {
		t.Errorf("ProviderDisplayName(anthropic) inattendu : %q", got)
	}
	if got := bridge.ProviderDisplayName(""); got != "Ollama" {
		t.Errorf("ProviderDisplayName('') inattendu : %q", got)
	}
}

func TestConfigResponseJSONNeverExposesAPIKeys(t *testing.T) {
	cfg := &models.ConfigResponse{
		Success:            true,
		LLMProvider:        "openai",
		OpenAIAPIKey:       "sk-DO-NOT-SERIALIZE-OPENAI",
		OpenAIAPIKeySet:    true,
		OpenAIModel:        "gpt-4o-mini",
		AnthropicAPIKey:    "sk-ant-DO-NOT-SERIALIZE-CLAUDE",
		AnthropicAPIKeySet: true,
		AnthropicModel:     "claude-sonnet-4-20250514",
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("json.Marshal a échoué : %v", err)
	}
	s := string(raw)
	if strings.Contains(s, "DO-NOT-SERIALIZE") {
		t.Fatalf("les clés API ne doivent JAMAIS apparaître en JSON : %s", s)
	}
	if !strings.Contains(s, `"openai_api_key_set":true`) || !strings.Contains(s, `"anthropic_api_key_set":true`) {
		t.Errorf("les indicateurs booléens *_api_key_set doivent être présents : %s", s)
	}
}

func TestLoadAndWriteLLMProviderSettings(t *testing.T) {
	tmpDir := t.TempDir()
	for _, k := range []string{
		"LLM_PROVIDER", "OPENAI_API_KEY", "OPENAI_MODEL", "OPENAI_BASE_URL",
		"ANTHROPIC_API_KEY", "ANTHROPIC_MODEL", "ANTHROPIC_BASE_URL",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}

	// Par défaut : ollama
	cfgDefault := bridge.LoadConfigFromEnv(tmpDir, false)
	if bridge.ActiveProvider(cfgDefault) != "ollama" {
		t.Fatalf("fournisseur par défaut attendu 'ollama', obtenu %q", cfgDefault.LLMProvider)
	}

	// Écriture d'un .env initial puis passage sur OpenAI
	envPath := filepath.Join(tmpDir, ".env")
	if err := os.WriteFile(envPath, []byte("OLLAMA_MODEL=gemma4:26b\nOLLAMA_NUM_CTX=32768\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := bridge.WriteLLMProviderSettings(tmpDir, "openai", "sk-openai-1234567890", "gpt-4o", "", "", "", ""); err != nil {
		t.Fatalf("WriteLLMProviderSettings a échoué : %v", err)
	}
	cfgOpenAI := bridge.LoadConfigFromEnv(tmpDir, false)
	if cfgOpenAI.LLMProvider != "openai" || cfgOpenAI.OpenAIModel != "gpt-4o" || !cfgOpenAI.OpenAIAPIKeySet {
		t.Fatalf("configuration OpenAI inattendue : %+v", cfgOpenAI)
	}
	if bridge.ActiveModel(cfgOpenAI) != "gpt-4o" {
		t.Errorf("ActiveModel attendu 'gpt-4o', obtenu %q", bridge.ActiveModel(cfgOpenAI))
	}

	// Vérifie que OLLAMA_NUM_CTX a été préservé
	data, _ := os.ReadFile(envPath)
	if !strings.Contains(string(data), "OLLAMA_NUM_CTX=32768") {
		t.Errorf("OLLAMA_NUM_CTX aurait dû être préservé dans .env : %s", string(data))
	}

	// Effacement explicite avec "clear" et passage sur Anthropic
	if err := bridge.WriteLLMProviderSettings(tmpDir, "anthropic", "clear", "", "", "sk-ant-9876543210", "claude-3-5-haiku-20241022", ""); err != nil {
		t.Fatalf("WriteLLMProviderSettings anthropic a échoué : %v", err)
	}
	cfgClaude := bridge.LoadConfigFromEnv(tmpDir, false)
	if cfgClaude.LLMProvider != "anthropic" || cfgClaude.AnthropicModel != "claude-3-5-haiku-20241022" || !cfgClaude.AnthropicAPIKeySet {
		t.Fatalf("configuration Anthropic inattendue : %+v", cfgClaude)
	}
	if cfgClaude.OpenAIAPIKeySet {
		t.Errorf("OPENAI_API_KEY aurait dû être effacée par 'clear'")
	}
}

func TestDetectProviderFromAPIKey(t *testing.T) {
	cases := []struct {
		key  string
		want string
	}{
		{"sk-ant-api03-abcdef123456", "anthropic"},
		{"sk-or-v1-abcdef123456", "openrouter"},
		{"AIzaSyDummyKey1234567890", "gemini"},
		{"AQ.AbCdEfGhIjKlMnOpQrStUv", "gemini"},
		{"gsk_abcdef1234567890", "groq"},
		{"xai-abcdef1234567890", "xai"},
		{"pplx-abcdef1234567890", "perplexity"},
		{"fw_abcdef1234567890", "fireworks"},
		{"hf_abcdef1234567890", "huggingface"},
		{"sk-proj-abcdef1234567890", "openai"},
		{"sk-0123456789abcdef0123456789abcdef", "deepseek"},
		{"sk-legacyOpenAIKeyNotHex32CharsLong12345", "openai"},
		{"mistral-no-prefix-hash", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := bridge.DetectProviderFromAPIKey(tc.key); got != tc.want {
			t.Errorf("DetectProviderFromAPIKey(%q) = %q, attendu %q", tc.key, got, tc.want)
		}
	}
}

func TestConfigViewProviderFlowMasksSecrets(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("GITELLIGENCE_APP_ROOT", tmpDir)
	for _, k := range []string{
		"LLM_PROVIDER", "LLM_API_KEY", "LLM_MODEL", "LLM_BASE_URL",
		"OPENAI_API_KEY", "OPENAI_MODEL", "OPENAI_BASE_URL",
		"ANTHROPIC_API_KEY", "ANTHROPIC_MODEL", "ANTHROPIC_BASE_URL",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}

	secret := "sk-proj-SUPERSECRETVALUE-4321"
	if err := bridge.WriteLLMKeyConfig(tmpDir, "openai", secret, "gpt-4o-mini", ""); err != nil {
		t.Fatal(err)
	}

	mock := bridge.NewMockClientWithAppRoot(tmpDir, tmpDir)
	mock.SimulateDelay = false
	status := &models.RepoStatus{IsGitRepo: true, Branch: "dev"}

	// 1. Afficher l'écran Configuration puis quitter avec R
	out := captureStdout(t, func() {
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader("R\n")), mock, status)
	})

	if strings.Contains(out, secret) {
		t.Fatalf("la clé API complète ne doit JAMAIS apparaître sur stdout !")
	}
	if !strings.Contains(out, "OpenAI (ChatGPT)") || !strings.Contains(out, "sk-p••••4321") {
		t.Errorf("l'écran Configuration devrait afficher OpenAI (ChatGPT) et la clé masquée, obtenu :\n%s", out)
	}

	// 2. Bascule interactive via [F] -> [2] Par clé API -> coller une clé Anthropic (détection auto !) + effort High
	anthropicSecret := "sk-ant-api03-TESTKEY-9988"
	inputs := strings.Join([]string{
		"F",                         // Ouvrir le menu Mode IA
		"2",                         // Mode Par clé API
		anthropicSecret,             // Coller directement la clé
		"claude-3-5-haiku-20241022", // Modèle personnalisé
		"5",                         // Effort : High
		"",                          // Appuyer sur Entrée
		"R",                         // Retour
		"",
	}, "\n")
	outSwitch := captureStdout(t, func() {
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader(inputs)), mock, status)
	})
	if strings.Contains(outSwitch, anthropicSecret) {
		t.Fatalf("la clé API Anthropic ne doit jamais être affichée en clair sur stdout !")
	}
	if !strings.Contains(outSwitch, "Fournisseur détecté automatiquement : Anthropic (Claude)") {
		t.Errorf("la détection automatique d'Anthropic aurait dû s'afficher, obtenu :\n%s", outSwitch)
	}
	if !strings.Contains(outSwitch, "Confidentialité : vos diffs") {
		t.Errorf("l'avertissement de confidentialité cloud aurait dû s'afficher, obtenu :\n%s", outSwitch)
	}
	cfgAfter := bridge.LoadConfigFromEnv(tmpDir, false)
	if cfgAfter.LLMProvider != "anthropic" || cfgAfter.LLMModel != "claude-3-5-haiku-20241022" || !cfgAfter.LLMAPIKeySet || cfgAfter.LLMReasoningEffort != "high" {
		t.Errorf("configuration Anthropic non persistée après [F] : %+v", cfgAfter)
	}

	// 3. Bascule vers une clé sans préfixe standard (Mistral AI) -> choix manuel de secours + effort Off
	mistralSecret := "random-mistral-token-5566"
	inputsMistral := strings.Join([]string{
		"F",
		"2",
		mistralSecret,
		"8",   // Mistral AI dans CloudProviders
		"",    // Garder modèle par défaut (mistral-small-latest)
		"off", // Effort désactivé par nom
		"",
		"R",
		"",
	}, "\n")
	outMistral := captureStdout(t, func() {
		views.ShowConfigFlow(bufio.NewReader(strings.NewReader(inputsMistral)), mock, status)
	})
	if strings.Contains(outMistral, mistralSecret) {
		t.Fatalf("la clé API Mistral ne doit jamais être affichée en clair !")
	}
	cfgMistral := bridge.LoadConfigFromEnv(tmpDir, false)
	if cfgMistral.LLMProvider != "mistral" || cfgMistral.LLMModel != "mistral-small-latest" || cfgMistral.LLMReasoningEffort != "off" {
		t.Errorf("configuration Mistral attendue, obtenu : %+v", cfgMistral)
	}
}

func TestReadSecretLineFallbackNonTTY(t *testing.T) {
	got := views.ReadSecretLine(bufio.NewReader(strings.NewReader("  sk-ant-fallback-test-1234  \n")))
	if got != "sk-ant-fallback-test-1234" {
		t.Fatalf("ReadSecretLine hors terminal attendu %q, obtenu %q", "sk-ant-fallback-test-1234", got)
	}
}
