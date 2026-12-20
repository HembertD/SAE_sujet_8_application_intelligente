package bridge

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"gitelligence-bridge/models"
)

// envFileMu sérialise toutes les opérations de lecture-modification-écriture
// sur le fichier .env applicatif afin d'éviter toute perte de paramètres lors
// d'appels concurrents (ex. auto-save GUI SaveConfig + SaveNotifications).
var envFileMu sync.Mutex

// writeEnvFileAtomic écrit le contenu du fichier .env via un fichier temporaire
// dans le même répertoire suivi d'un renommage atomique, afin qu'aucun lecteur
// concurrent ne puisse observer un fichier tronqué à 0 octet.
func writeEnvFileAtomic(cleanPath string, data []byte) error {
	dir := filepath.Dir(cleanPath)
	tmpFile, err := os.CreateTemp(dir, ".env.tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.Chmod(tmpName, 0644)
	if err := os.Rename(tmpName, cleanPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// isInternalSubDir indique si le nom du répertoire correspond à un sous-dossier
// interne de l'arborescence src/ (à remonter pour atteindre la racine applicative).
func isInternalSubDir(base string) bool {
	return base == "src" || base == "cli" || base == "bridge" || base == "gui"
}

// isAppRoot vérifie si un répertoire correspond à la racine de l'application Gitelligence.
func isAppRoot(dir string) bool {
	if dir == "" {
		return false
	}
	clean := filepath.Clean(dir)
	if isInternalSubDir(filepath.Base(clean)) {
		return false
	}
	if isTestDir(clean) {
		return true
	}
	checkPath := filepath.Join(clean, "src", "backend_python")
	stat, err := os.Stat(checkPath)
	return err == nil && stat.IsDir()
}

// isTestDir détermine si un chemin correspond à un répertoire temporaire de test (ex: t.TempDir()).
func isTestDir(dir string) bool {
	if dir == "" {
		return false
	}
	tmp := os.TempDir()
	return strings.HasPrefix(dir, tmp) || strings.Contains(dir, "Test")
}

// FindAppRoot localise la racine de l'application Gitelligence (où vit le code et le .env applicatif).
func FindAppRoot(hints ...string) string {
	// En mode release portable, le dossier de l'exécutable est toujours la racine de l'application.
	if isReleaseBuild {
		if dir := portableAppDir(); dir != "" {
			return dir
		}
	}

	for _, h := range hints {
		if h != "" && isAppRoot(h) {
			if abs, err := filepath.Abs(h); err == nil {
				return abs
			}
			return h
		}
	}

	if envRoot := os.Getenv("GITELLIGENCE_APP_ROOT"); envRoot != "" && isAppRoot(envRoot) {
		if abs, err := filepath.Abs(envRoot); err == nil {
			return abs
		}
		return envRoot
	}
	if envRoot := os.Getenv("SMART_COMMIT_APP_ROOT"); envRoot != "" && isAppRoot(envRoot) {
		if abs, err := filepath.Abs(envRoot); err == nil {
			return abs
		}
		return envRoot
	}

	// 1. Recherche en remontant depuis l'emplacement du code source Go (développement, go run, tests)
	if _, sourceFile, _, ok := runtime.Caller(0); ok {
		curr := filepath.Dir(sourceFile)
		for {
			if isAppRoot(curr) {
				return curr
			}
			parent := filepath.Dir(curr)
			if parent == curr || parent == "" {
				break
			}
			curr = parent
		}
	}

	// 1. Recherche en remontant depuis l'exécutable Go
	if exe, err := os.Executable(); err == nil {
		if realExe, errEval := filepath.EvalSymlinks(exe); errEval == nil {
			exe = realExe
		}
		curr := filepath.Dir(exe)
		for {
			if isAppRoot(curr) {
				return curr
			}
			parent := filepath.Dir(curr)
			if parent == curr || parent == "" {
				break
			}
			curr = parent
		}
	}

	// 2. Recherche en remontant depuis le répertoire de travail courant
	if cwd, err := os.Getwd(); err == nil {
		curr := cwd
		for {
			if isAppRoot(curr) {
				return curr
			}
			parent := filepath.Dir(curr)
			if parent == curr || parent == "" {
				break
			}
			curr = parent
		}
	}

	// 3. Repli sur le premier hint non vide, ou "."
	for _, h := range hints {
		if h != "" {
			return h
		}
	}
	return "."
}

// FindAppEnvPath renvoie l'emplacement du fichier .env STRICTEMENT à la racine de l'application.
// Il ne cherche JAMAIS dans le dossier src/ ni dans le dépôt cible.
func FindAppEnvPath(appRoot string) string {
	if appRoot == "" {
		appRoot = FindAppRoot()
	}

	clean := filepath.Clean(appRoot)
	// En mode release portable, le dossier de l'exécutable peut s'appeler
	// "gui" ou "cli" (ex. dist/gui) : il ne faut jamais remonter au parent.
	if !isReleaseBuild {
		for isInternalSubDir(filepath.Base(clean)) {
			clean = filepath.Dir(clean)
		}
	}

	return filepath.Join(clean, ".env")
}

// FindEnvPath est un alias conservé pour la compatibilité avec le code existant et les tests.
func FindEnvPath(appRoot string) string {
	return FindAppEnvPath(appRoot)
}

// shouldIgnoreEnvPath indique si le fichier .env ciblé doit être ignoré.
// Lorsque GITELLIGENCE_IGNORE_REPO_ENV=1 (utilisé par les cibles Makefile de
// test/couverture), seul le .env à la racine du dépôt est ignoré ; les .env
// créés dans un répertoire temporaire de test (t.TempDir) restent lus normalement.
func shouldIgnoreEnvPath(envPath string) bool {
	if !ParseBoolFromString(os.Getenv("GITELLIGENCE_IGNORE_REPO_ENV")) {
		return false
	}
	dir := filepath.Dir(filepath.Clean(envPath))
	return !isTestDir(dir)
}

// readAppEnvFile lit le fichier .env applicatif sauf si l'isolation de test
// demande d'ignorer le .env local du dépôt.
func readAppEnvFile(envPath string) ([]byte, error) {
	if shouldIgnoreEnvPath(envPath) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(envPath)
}

// ParseBoolFromString convertit les représentations usuelles de booléens ("true", "1", "yes", "oui") en bool.
func ParseBoolFromString(v string) bool {
	lower := strings.ToLower(strings.TrimSpace(v))
	return lower == "true" || lower == "1" || lower == "yes" || lower == "oui"
}

// ReadMockSettingFromEnv lit la variable MOCK_INTERFACE dans l'environnement ou le fichier .env applicatif.
func ReadMockSettingFromEnv(appRoot string) bool {
	// 1. Variables d'environnement système directes prioritaires
	if envVal := os.Getenv("MOCK_INTERFACE"); envVal != "" {
		return ParseBoolFromString(envVal)
	}
	if envVal := os.Getenv("MOCKAGE_INTERFACE"); envVal != "" {
		return ParseBoolFromString(envVal)
	}

	// 2. Lecture du fichier .env applicatif
	envPath := FindAppEnvPath(appRoot)
	data, err := readAppEnvFile(envPath)
	if err != nil {
		return false
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			if k == "MOCK_INTERFACE" || k == "MOCKAGE_INTERFACE" {
				return ParseBoolFromString(v)
			}
		}
	}
	return false
}

// ReadDockerLLMSettingFromEnv lit la variable USE_DOCKER_LLM dans l'environnement ou le fichier .env applicatif.
func ReadDockerLLMSettingFromEnv(appRoot string) bool {
	if envVal := os.Getenv("USE_DOCKER_LLM"); envVal != "" {
		return ParseBoolFromString(envVal)
	}

	envPath := FindAppEnvPath(appRoot)
	data, err := readAppEnvFile(envPath)
	if err != nil {
		return false
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			if k == "USE_DOCKER_LLM" {
				return ParseBoolFromString(v)
			}
		}
	}
	return false
}

// ReadMockAISettingFromEnv lit la variable MOCK_AI dans l'environnement ou le fichier .env applicatif.
func ReadMockAISettingFromEnv(appRoot string) bool {
	if envVal := os.Getenv("MOCK_AI"); envVal != "" {
		return ParseBoolFromString(envVal)
	}

	envPath := FindAppEnvPath(appRoot)
	data, err := readAppEnvFile(envPath)
	if err != nil {
		return false
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			if k == "MOCK_AI" {
				return ParseBoolFromString(v)
			}
		}
	}
	return false
}

// ReadPythonBinFromEnv lit la variable PYTHON_BIN dans l'environnement système ou le fichier .env applicatif.
// Retourne une chaîne vide si rien n'est configuré explicitement (détection automatique à faire par l'appelant).
func ReadPythonBinFromEnv(appRoot string) string {
	if envVal := os.Getenv("PYTHON_BIN"); envVal != "" {
		return envVal
	}

	envPath := FindAppEnvPath(appRoot)
	data, err := readAppEnvFile(envPath)
	if err != nil {
		return ""
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			if k == "PYTHON_BIN" && v != "" {
				return v
			}
		}
	}
	return ""
}

// ReadEnableNotificationsFromEnv lit la variable ENABLE_NOTIFICATIONS dans l'environnement ou le fichier .env applicatif.
// Par défaut, renvoie true si le paramètre n'est pas explicité.
func ReadEnableNotificationsFromEnv(appRoot string) bool {
	if envVal := os.Getenv("ENABLE_NOTIFICATIONS"); envVal != "" {
		return ParseBoolFromString(envVal)
	}

	envPath := FindAppEnvPath(appRoot)
	data, err := readAppEnvFile(envPath)
	if err != nil {
		return true
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			if k == "ENABLE_NOTIFICATIONS" {
				return ParseBoolFromString(v)
			}
		}
	}
	return true
}

// WriteNotificationsSetting met à jour la variable ENABLE_NOTIFICATIONS dans le fichier .env applicatif.
func WriteNotificationsSetting(appRoot string, enabled bool) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	cleanPath := FindAppEnvPath(appRoot)
	dir := filepath.Dir(cleanPath)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	found := false
	var newLines []string
	if existing, errRead := os.ReadFile(cleanPath); errRead == nil {
		scanner := bufio.NewScanner(bytes.NewReader(existing))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "ENABLE_NOTIFICATIONS=") {
				newLines = append(newLines, fmt.Sprintf("ENABLE_NOTIFICATIONS=%t", enabled))
				found = true
			} else {
				newLines = append(newLines, line)
			}
		}
	}

	if !found {
		newLines = append(newLines, fmt.Sprintf("\n# Notifications de fin d'inférence (true / false)\nENABLE_NOTIFICATIONS=%t", enabled))
	}

	content := strings.Join(newLines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	return writeEnvFileAtomic(cleanPath, []byte(content))
}

// WritePythonBinSetting met à jour la variable PYTHON_BIN dans le fichier .env applicatif.
// Si pythonBin est vide, réinitialise la ligne (PYTHON_BIN=) pour rétablir la détection automatique (.venv).
func WritePythonBinSetting(appRoot string, pythonBin string) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	cleanPath := FindAppEnvPath(appRoot)
	dir := filepath.Dir(cleanPath)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	found := false
	var newLines []string
	if existing, errRead := os.ReadFile(cleanPath); errRead == nil {
		scanner := bufio.NewScanner(bytes.NewReader(existing))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "PYTHON_BIN=") {
				newLines = append(newLines, fmt.Sprintf("PYTHON_BIN=%s", pythonBin))
				found = true
			} else {
				newLines = append(newLines, line)
			}
		}
	}

	if !found {
		newLines = append(newLines, fmt.Sprintf("\n# Interpréteur Python personnalisé (vide = détection automatique .venv)\nPYTHON_BIN=%s", pythonBin))
	}

	content := strings.Join(newLines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	if pythonBin != "" {
		_ = os.Setenv("PYTHON_BIN", pythonBin)
	} else {
		_ = os.Unsetenv("PYTHON_BIN")
	}

	return writeEnvFileAtomic(cleanPath, []byte(content))
}

// sessionModel est le modèle choisi pour la session en cours (flag --model ou
// choix au démarrage non enregistré). Il prime sur OLLAMA_MODEL du .env sans
// jamais l'écrire, et s'efface dès qu'une configuration est sauvegardée.
var sessionModel string

// SetSessionModel définit le modèle utilisé pour la session en cours, sans modifier le .env.
func SetSessionModel(model string) {
	sessionModel = strings.TrimSpace(model)
}

// SessionModel renvoie le modèle de session ("" si le .env fait foi).
func SessionModel() string {
	return sessionModel
}

// ReadModelFromEnvFile renvoie la valeur de OLLAMA_MODEL écrite dans le .env
// applicatif, ou "" si la variable est absente ou vide (le défaut gemma4:26b
// s'applique alors).
func ReadModelFromEnvFile(appRoot string) string {
	data, err := readAppEnvFile(FindAppEnvPath(appRoot))
	if err != nil {
		return ""
	}
	model := ""
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		parts := strings.SplitN(strings.TrimSpace(scanner.Text()), "=", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) == "OLLAMA_MODEL" {
			model = strings.Trim(strings.TrimSpace(parts[1]), "\"'")
		}
	}
	return model
}

// LLMProviderInfo décrit un fournisseur LLM cloud pris en charge en mode "Par clé API".
type LLMProviderInfo struct {
	ID             string
	DisplayName    string
	DefaultBaseURL string
	DefaultModel   string
}

// CloudProviders liste les fournisseurs cloud pris en charge (dans l'ordre d'affichage).
var CloudProviders = []LLMProviderInfo{
	{ID: "openai", DisplayName: "OpenAI (ChatGPT)", DefaultBaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4o-mini"},
	{ID: "anthropic", DisplayName: "Anthropic (Claude)", DefaultBaseURL: "https://api.anthropic.com", DefaultModel: "claude-sonnet-4-20250514"},
	{ID: "gemini", DisplayName: "Google Gemini", DefaultBaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", DefaultModel: "gemini-2.5-flash"},
	{ID: "groq", DisplayName: "Groq", DefaultBaseURL: "https://api.groq.com/openai/v1", DefaultModel: "llama-3.3-70b-versatile"},
	{ID: "openrouter", DisplayName: "OpenRouter", DefaultBaseURL: "https://openrouter.ai/api/v1", DefaultModel: "openai/gpt-4o-mini"},
	{ID: "xai", DisplayName: "xAI (Grok)", DefaultBaseURL: "https://api.x.ai/v1", DefaultModel: "grok-2-latest"},
	{ID: "deepseek", DisplayName: "DeepSeek", DefaultBaseURL: "https://api.deepseek.com/v1", DefaultModel: "deepseek-chat"},
	{ID: "mistral", DisplayName: "Mistral AI", DefaultBaseURL: "https://api.mistral.ai/v1", DefaultModel: "mistral-small-latest"},
	{ID: "perplexity", DisplayName: "Perplexity", DefaultBaseURL: "https://api.perplexity.ai", DefaultModel: "sonar"},
	{ID: "fireworks", DisplayName: "Fireworks AI", DefaultBaseURL: "https://api.fireworks.ai/inference/v1", DefaultModel: "accounts/fireworks/models/llama-v3p3-70b-instruct"},
	{ID: "huggingface", DisplayName: "Hugging Face", DefaultBaseURL: "https://router.huggingface.co/v1", DefaultModel: "meta-llama/Llama-3.3-70B-Instruct"},
}

func isHex32(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// DetectProviderFromAPIKey détecte automatiquement le fournisseur LLM à partir
// du préfixe de la clé API collée par l'utilisateur. Renvoie "" si le préfixe
// n'est pas standard (ex: Mistral AI ou proxy personnalisé).
func DetectProviderFromAPIKey(apiKey string) string {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(key, "sk-ant-"):
		return "anthropic"
	case strings.HasPrefix(key, "sk-or-"):
		return "openrouter"
	case strings.HasPrefix(key, "AIza") || strings.HasPrefix(key, "AQ."):
		return "gemini"
	case strings.HasPrefix(key, "gsk_"):
		return "groq"
	case strings.HasPrefix(key, "xai-"):
		return "xai"
	case strings.HasPrefix(key, "pplx-"):
		return "perplexity"
	case strings.HasPrefix(key, "fw_"):
		return "fireworks"
	case strings.HasPrefix(key, "hf_"):
		return "huggingface"
	case strings.HasPrefix(key, "sk-proj-") || strings.HasPrefix(key, "sk-svcacct-") || strings.HasPrefix(key, "sk-admin-"):
		return "openai"
	case strings.HasPrefix(key, "sk-") && isHex32(key[3:]):
		return "deepseek"
	case strings.HasPrefix(key, "sk-"):
		return "openai"
	default:
		return ""
	}
}

// LookupCloudProvider renvoie les métadonnées d'un fournisseur cloud connu.
func LookupCloudProvider(provider string) (LLMProviderInfo, bool) {
	target := strings.ToLower(strings.TrimSpace(provider))
	for _, info := range CloudProviders {
		if info.ID == target {
			return info, true
		}
	}
	return LLMProviderInfo{}, false
}

// NormalizeReasoningEffort normalise le niveau d'effort / thinking vers
// auto, off, low, medium, high ou max (accepte aussi min, ultra, none, true/false).
func NormalizeReasoningEffort(val string) string {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "auto", "default":
		return "auto"
	case "off", "none", "false", "0", "non":
		return "off"
	case "low", "min", "minimal", "faible":
		return "low"
	case "medium", "med", "moyen", "on", "true", "1":
		return "medium"
	case "high", "eleve", "élevé":
		return "high"
	case "max", "ultra", "xhigh", "maximal":
		return "max"
	default:
		return "auto"
	}
}

// ReasoningEffortDisplayName renvoie un libellé lisible pour l'effort / thinking.
func ReasoningEffortDisplayName(effort string) string {
	switch NormalizeReasoningEffort(effort) {
	case "off":
		return "Désactivé (off)"
	case "low":
		return "Faible / Min (low)"
	case "medium":
		return "Moyen (medium)"
	case "high":
		return "Élevé (high)"
	case "max":
		return "Maximal / Ultra (max)"
	default:
		return "Auto (défaut du modèle)"
	}
}

// WriteReasoningEffortSetting enregistre LLM_REASONING_EFFORT dans le fichier .env applicatif.
func WriteReasoningEffortSetting(appRoot, effort string) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	cleanPath := FindAppEnvPath(appRoot)
	dir := filepath.Dir(cleanPath)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	normalized := NormalizeReasoningEffort(effort)
	found := false
	var newLines []string
	if existing, errRead := os.ReadFile(cleanPath); errRead == nil {
		scanner := bufio.NewScanner(bytes.NewReader(existing))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "LLM_REASONING_EFFORT=") {
				newLines = append(newLines, fmt.Sprintf("LLM_REASONING_EFFORT=%s", normalized))
				found = true
			} else {
				newLines = append(newLines, line)
			}
		}
	}

	if !found {
		newLines = append(newLines, fmt.Sprintf("\n# Effort de raisonnement / thinking (auto, off, low, medium, high, max)\nLLM_REASONING_EFFORT=%s", normalized))
	}

	content := strings.Join(newLines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	_ = os.Setenv("LLM_REASONING_EFFORT", normalized)
	return writeEnvFileAtomic(cleanPath, []byte(content))
}

// MaskAPIKey masque une clé API pour l'affichage utilisateur (jamais en clair).
func MaskAPIKey(key string) string {
	cleaned := strings.TrimSpace(key)
	if cleaned == "" {
		return "(non configurée)"
	}
	if len(cleaned) <= 8 {
		return "••••"
	}
	return cleaned[:4] + "••••" + cleaned[len(cleaned)-4:]
}

// ActiveProvider renvoie le nom normalisé du fournisseur LLM actif ("ollama" par défaut,
// ou déduit automatiquement de LLM_API_KEY si LLM_PROVIDER est vide ou "auto").
func ActiveProvider(cfg *models.ConfigResponse) string {
	if cfg == nil {
		return "ollama"
	}
	p := strings.ToLower(strings.TrimSpace(cfg.LLMProvider))
	if p == "" || p == "auto" {
		if detected := DetectProviderFromAPIKey(cfg.LLMAPIKey); detected != "" {
			return detected
		}
		return "ollama"
	}
	return p
}

// ProviderDisplayName renvoie un libellé lisible pour le fournisseur LLM.
func ProviderDisplayName(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" || p == "ollama" {
		return "Ollama"
	}
	if info, ok := LookupCloudProvider(p); ok {
		return info.DisplayName
	}
	return provider
}

// ActiveAPIKey renvoie la clé API active pour le fournisseur courant.
func ActiveAPIKey(cfg *models.ConfigResponse) string {
	if cfg == nil {
		return ""
	}
	provider := ActiveProvider(cfg)
	if provider == "openai" && strings.TrimSpace(cfg.OpenAIAPIKey) != "" {
		return strings.TrimSpace(cfg.OpenAIAPIKey)
	}
	if provider == "anthropic" && strings.TrimSpace(cfg.AnthropicAPIKey) != "" {
		return strings.TrimSpace(cfg.AnthropicAPIKey)
	}
	return strings.TrimSpace(cfg.LLMAPIKey)
}

// ActiveBaseURL renvoie l'URL effective du fournisseur LLM actif.
func ActiveBaseURL(cfg *models.ConfigResponse) string {
	if cfg == nil {
		return ""
	}
	provider := ActiveProvider(cfg)
	if provider == "ollama" {
		return EffectiveOllamaBaseURL(cfg)
	}
	if strings.TrimSpace(cfg.LLMBaseURL) != "" {
		return strings.TrimSpace(cfg.LLMBaseURL)
	}
	if provider == "openai" && strings.TrimSpace(cfg.OpenAIBaseURL) != "" {
		return strings.TrimSpace(cfg.OpenAIBaseURL)
	}
	if provider == "anthropic" && strings.TrimSpace(cfg.AnthropicBaseURL) != "" {
		return strings.TrimSpace(cfg.AnthropicBaseURL)
	}
	if info, ok := LookupCloudProvider(provider); ok {
		return info.DefaultBaseURL
	}
	return ""
}

// ActiveModel renvoie le modèle configuré pour le fournisseur LLM actif.
func ActiveModel(cfg *models.ConfigResponse) string {
	if cfg == nil {
		return ""
	}
	if sessionModel != "" {
		return sessionModel
	}
	provider := ActiveProvider(cfg)
	if provider == "ollama" {
		return cfg.OllamaModel
	}
	if strings.TrimSpace(cfg.LLMModel) != "" {
		return strings.TrimSpace(cfg.LLMModel)
	}
	if provider == "openai" && strings.TrimSpace(cfg.OpenAIModel) != "" {
		return cfg.OpenAIModel
	}
	if provider == "anthropic" && strings.TrimSpace(cfg.AnthropicModel) != "" {
		return cfg.AnthropicModel
	}
	if info, ok := LookupCloudProvider(provider); ok {
		return info.DefaultModel
	}
	return cfg.OllamaModel
}

// WriteLLMKeyConfig enregistre la configuration en mode "Par clé API" (ou repasse en
// mode "Par URL" / Ollama) dans le fichier .env applicatif.
func WriteLLMKeyConfig(appRoot, provider, apiKey, model, baseURL string) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	cleanPath := FindAppEnvPath(appRoot)
	dir := filepath.Dir(cleanPath)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	updates := map[string]string{}
	if p := strings.ToLower(strings.TrimSpace(provider)); p != "" {
		updates["LLM_PROVIDER"] = p
	}
	if apiKey == "clear" {
		updates["LLM_API_KEY"] = ""
	} else if strings.TrimSpace(apiKey) != "" {
		updates["LLM_API_KEY"] = strings.TrimSpace(apiKey)
	}
	if model == "clear" {
		updates["LLM_MODEL"] = ""
	} else if strings.TrimSpace(model) != "" {
		updates["LLM_MODEL"] = strings.TrimSpace(model)
	}
	if baseURL == "clear" {
		updates["LLM_BASE_URL"] = ""
	} else if strings.TrimSpace(baseURL) != "" {
		updates["LLM_BASE_URL"] = strings.TrimSpace(baseURL)
	}

	written := map[string]bool{}
	var newLines []string
	if existing, errRead := os.ReadFile(cleanPath); errRead == nil {
		scanner := bufio.NewScanner(bytes.NewReader(existing))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") || !strings.Contains(trimmed, "=") {
				newLines = append(newLines, line)
				continue
			}
			parts := strings.SplitN(trimmed, "=", 2)
			key := strings.TrimSpace(parts[0])
			if newVal, ok := updates[key]; ok {
				newLines = append(newLines, fmt.Sprintf("%s=%s", key, newVal))
				written[key] = true
			} else {
				newLines = append(newLines, line)
			}
		}
	}

	orderedKeys := []string{"LLM_PROVIDER", "LLM_API_KEY", "LLM_MODEL", "LLM_BASE_URL"}
	var added []string
	for _, k := range orderedKeys {
		if val, ok := updates[k]; ok && !written[k] {
			added = append(added, fmt.Sprintf("%s=%s", k, val))
		}
	}
	if len(added) > 0 {
		newLines = append(newLines, "\n# Configuration fournisseur LLM (mode par clé API)")
		newLines = append(newLines, added...)
	}

	content := strings.Join(newLines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	for k, v := range updates {
		if v == "" {
			_ = os.Unsetenv(k)
		} else {
			_ = os.Setenv(k, v)
		}
	}
	sessionModel = ""

	return writeEnvFileAtomic(cleanPath, []byte(content))
}

// WriteLLMProviderSettings met à jour les paramètres de fournisseur LLM dans le .env applicatif
// sans écraser les autres réglages. Un champ clé API vide conserve la valeur existante ;
// passer "clear" pour la vider explicitement.
func WriteLLMProviderSettings(appRoot, provider, openaiKey, openaiModel, openaiBaseURL, anthropicKey, anthropicModel, anthropicBaseURL string) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	cleanPath := FindAppEnvPath(appRoot)
	dir := filepath.Dir(cleanPath)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	updates := map[string]string{}
	if p := strings.ToLower(strings.TrimSpace(provider)); p != "" {
		updates["LLM_PROVIDER"] = p
	}
	if openaiKey == "clear" {
		updates["OPENAI_API_KEY"] = ""
	} else if strings.TrimSpace(openaiKey) != "" {
		updates["OPENAI_API_KEY"] = strings.TrimSpace(openaiKey)
	}
	if strings.TrimSpace(openaiModel) != "" {
		updates["OPENAI_MODEL"] = strings.TrimSpace(openaiModel)
	}
	if strings.TrimSpace(openaiBaseURL) != "" {
		updates["OPENAI_BASE_URL"] = strings.TrimSpace(openaiBaseURL)
	}
	if anthropicKey == "clear" {
		updates["ANTHROPIC_API_KEY"] = ""
	} else if strings.TrimSpace(anthropicKey) != "" {
		updates["ANTHROPIC_API_KEY"] = strings.TrimSpace(anthropicKey)
	}
	if strings.TrimSpace(anthropicModel) != "" {
		updates["ANTHROPIC_MODEL"] = strings.TrimSpace(anthropicModel)
	}
	if strings.TrimSpace(anthropicBaseURL) != "" {
		updates["ANTHROPIC_BASE_URL"] = strings.TrimSpace(anthropicBaseURL)
	}

	written := map[string]bool{}
	var newLines []string
	if existing, errRead := os.ReadFile(cleanPath); errRead == nil {
		scanner := bufio.NewScanner(bytes.NewReader(existing))
		for scanner.Scan() {
			line := scanner.Text()
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") || !strings.Contains(trimmed, "=") {
				newLines = append(newLines, line)
				continue
			}
			parts := strings.SplitN(trimmed, "=", 2)
			key := strings.TrimSpace(parts[0])
			if newVal, ok := updates[key]; ok {
				newLines = append(newLines, fmt.Sprintf("%s=%s", key, newVal))
				written[key] = true
			} else {
				newLines = append(newLines, line)
			}
		}
	}

	orderedKeys := []string{
		"LLM_PROVIDER",
		"OPENAI_API_KEY",
		"OPENAI_MODEL",
		"OPENAI_BASE_URL",
		"ANTHROPIC_API_KEY",
		"ANTHROPIC_MODEL",
		"ANTHROPIC_BASE_URL",
	}
	var added []string
	for _, k := range orderedKeys {
		if val, ok := updates[k]; ok && !written[k] {
			added = append(added, fmt.Sprintf("%s=%s", k, val))
		}
	}
	if len(added) > 0 {
		newLines = append(newLines, "\n# Configuration fournisseur LLM")
		newLines = append(newLines, added...)
	}

	content := strings.Join(newLines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	// Synchroniser les variables d'environnement du processus courant
	for k, v := range updates {
		if v == "" {
			_ = os.Unsetenv(k)
		} else {
			_ = os.Setenv(k, v)
		}
	}
	sessionModel = ""

	return writeEnvFileAtomic(cleanPath, []byte(content))
}

// LoadConfigFromEnv lit la configuration depuis le fichier .env applicatif et renvoie une structure ConfigResponse.
func LoadConfigFromEnv(appRoot string, isMockActive bool) *models.ConfigResponse {
	cfg := &models.ConfigResponse{
		Success:             true,
		LLMProvider:         "ollama",
		LLMReasoningEffort:  "auto",
		OllamaBaseURL:       "http://10.22.28.190:11434",
		OllamaModel:         "gemma4:26b",
		OpenAIModel:         "gpt-4o-mini",
		OpenAIBaseURL:       "https://api.openai.com/v1",
		AnthropicModel:      "claude-sonnet-4-20250514",
		AnthropicBaseURL:    "https://api.anthropic.com",
		TimeoutS:            300.0,
		MockInterface:       isMockActive,
		MockAI:              ReadMockAISettingFromEnv(appRoot),
		DockerLLM:           ReadDockerLLMSettingFromEnv(appRoot),
		EnableNotifications: ReadEnableNotificationsFromEnv(appRoot),
		PythonBin:           ReadPythonBinFromEnv(appRoot),
	}
	if resolved, err := ResolvePythonBin(appRoot); err == nil {
		cfg.ResolvedPythonBin = resolved
	}

	envPath := FindAppEnvPath(appRoot)
	// Sécurité : purge tout fichier .env résiduel dans src/
	_ = os.Remove(filepath.Join(filepath.Dir(envPath), "src", ".env"))
	_ = os.Remove(filepath.Join(filepath.Dir(envPath), "src", ".env.exemple"))

	hasExplicitProvider := false
	data, err := readAppEnvFile(envPath)
	if err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "#") || line == "" {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				k := strings.TrimSpace(parts[0])
				v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
				switch k {
				case "LLM_PROVIDER":
					if v != "" {
						cfg.LLMProvider = strings.ToLower(v)
						hasExplicitProvider = true
					}
				case "LLM_API_KEY":
					if v != "" {
						cfg.LLMAPIKey = v
					}
				case "LLM_MODEL":
					if v != "" {
						cfg.LLMModel = v
					}
				case "LLM_BASE_URL":
					if v != "" {
						cfg.LLMBaseURL = v
					}
				case "LLM_REASONING_EFFORT":
					if v != "" {
						cfg.LLMReasoningEffort = NormalizeReasoningEffort(v)
					}
				case "OLLAMA_BASE_URL":
					if v != "" {
						cfg.OllamaBaseURL = v
					}
				case "OLLAMA_MODEL":
					if v != "" {
						cfg.OllamaModel = v
					}
				case "OPENAI_API_KEY":
					if v != "" {
						cfg.OpenAIAPIKey = v
					}
				case "OPENAI_MODEL":
					if v != "" {
						cfg.OpenAIModel = v
					}
				case "OPENAI_BASE_URL":
					if v != "" {
						cfg.OpenAIBaseURL = v
					}
				case "ANTHROPIC_API_KEY":
					if v != "" {
						cfg.AnthropicAPIKey = v
					}
				case "ANTHROPIC_MODEL":
					if v != "" {
						cfg.AnthropicModel = v
					}
				case "ANTHROPIC_BASE_URL":
					if v != "" {
						cfg.AnthropicBaseURL = v
					}
				case "OLLAMA_TIMEOUT_S":
					var t float64
					if _, errParse := fmt.Sscanf(v, "%f", &t); errParse == nil {
						cfg.TimeoutS = t
					}
				case "MOCK_INTERFACE", "MOCKAGE_INTERFACE":
					if os.Getenv("MOCK_INTERFACE") == "" && os.Getenv("MOCKAGE_INTERFACE") == "" {
						cfg.MockInterface = ParseBoolFromString(v)
					}
				case "MOCK_AI":
					if os.Getenv("MOCK_AI") == "" {
						cfg.MockAI = ParseBoolFromString(v)
					}
				case "USE_DOCKER_LLM":
					if os.Getenv("USE_DOCKER_LLM") == "" {
						cfg.DockerLLM = ParseBoolFromString(v)
					}
				case "ENABLE_NOTIFICATIONS":
					if os.Getenv("ENABLE_NOTIFICATIONS") == "" {
						cfg.EnableNotifications = ParseBoolFromString(v)
					}
				case "PYTHON_BIN":
					if os.Getenv("PYTHON_BIN") == "" {
						cfg.PythonBin = v
					}
				}
			}
		}
	}

	// Surcharge optionnelle par l'environnement système (prioritaire sur .env)
	if v := strings.TrimSpace(os.Getenv("LLM_PROVIDER")); v != "" {
		cfg.LLMProvider = strings.ToLower(v)
		hasExplicitProvider = true
	}
	if v := strings.TrimSpace(os.Getenv("LLM_API_KEY")); v != "" {
		cfg.LLMAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("LLM_MODEL")); v != "" {
		cfg.LLMModel = v
	}
	if v := strings.TrimSpace(os.Getenv("LLM_BASE_URL")); v != "" {
		cfg.LLMBaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("LLM_REASONING_EFFORT")); v != "" {
		cfg.LLMReasoningEffort = NormalizeReasoningEffort(v)
	}
	if v := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); v != "" {
		cfg.OpenAIAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("OPENAI_MODEL")); v != "" {
		cfg.OpenAIModel = v
	}
	if v := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL")); v != "" {
		cfg.OpenAIBaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); v != "" {
		cfg.AnthropicAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("ANTHROPIC_MODEL")); v != "" {
		cfg.AnthropicModel = v
	}
	if v := strings.TrimSpace(os.Getenv("ANTHROPIC_BASE_URL")); v != "" {
		cfg.AnthropicBaseURL = v
	}

	// Si LLM_PROVIDER n'est pas explicite (ou vaut "auto") mais qu'une clé unique LLM_API_KEY
	// est fournie, détecter automatiquement le fournisseur correspondant.
	if (!hasExplicitProvider || cfg.LLMProvider == "auto") && strings.TrimSpace(cfg.LLMAPIKey) != "" {
		if detected := DetectProviderFromAPIKey(cfg.LLMAPIKey); detected != "" {
			cfg.LLMProvider = detected
		} else if cfg.LLMProvider == "auto" {
			cfg.LLMProvider = "ollama"
		}
	}

	cfg.LLMAPIKeySet = strings.TrimSpace(cfg.LLMAPIKey) != ""
	cfg.OpenAIAPIKeySet = strings.TrimSpace(cfg.OpenAIAPIKey) != ""
	cfg.AnthropicAPIKeySet = strings.TrimSpace(cfg.AnthropicAPIKey) != ""

	if sessionModel != "" {
		cfg.OllamaModel = sessionModel
	}

	return cfg
}

// readDockerLLMFromEnvFile lit USE_DOCKER_LLM dans le .env applicatif sans
// consulter les variables d'environnement système. Utilisé par WriteEnvFile
// (ancienne signature) pour ne pas écraser un réglage qu'elle ne reçoit pas.
func readDockerLLMFromEnvFile(envPath string) bool {
	cleanPath := filepath.Clean(envPath)
	dir := filepath.Dir(cleanPath)
	if !isReleaseBuild {
		for isInternalSubDir(filepath.Base(dir)) {
			dir = filepath.Dir(dir)
		}
	}

	data, err := readAppEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		return false
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) == "USE_DOCKER_LLM" {
			return ParseBoolFromString(strings.Trim(strings.TrimSpace(parts[1]), "\"'"))
		}
	}
	return false
}

// WriteEnvFile réécrit le fichier .env STRICTEMENT à la racine du projet en
// conservant la valeur existante de USE_DOCKER_LLM.
func WriteEnvFile(envPath string, baseURL, model string, timeout float64, mockInterface bool, mockAIArgs ...bool) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()
	return writeEnvFileWithDockerLLMLocked(envPath, baseURL, model, timeout, mockInterface, readDockerLLMFromEnvFile(envPath), mockAIArgs...)
}

// WriteEnvFileWithDockerLLM réécrit le fichier .env STRICTEMENT à la racine du projet, avec prise en compte de USE_DOCKER_LLM.
func WriteEnvFileWithDockerLLM(envPath string, baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAIArgs ...bool) error {
	envFileMu.Lock()
	defer envFileMu.Unlock()
	return writeEnvFileWithDockerLLMLocked(envPath, baseURL, model, timeout, mockInterface, dockerLLM, mockAIArgs...)
}

func writeEnvFileWithDockerLLMLocked(envPath string, baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAIArgs ...bool) error {
	cleanPath := filepath.Clean(envPath)
	dir := filepath.Dir(cleanPath)
	if !isReleaseBuild {
		for isInternalSubDir(filepath.Base(dir)) {
			dir = filepath.Dir(dir)
			cleanPath = filepath.Join(dir, ".env")
		}
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	mockAI := ReadMockAISettingFromEnv(dir)
	if len(mockAIArgs) > 0 {
		mockAI = mockAIArgs[0]
	}

	// Préserve les paramètres non gérés par cet écran de configuration (ex:
	// OLLAMA_NUM_CTX, PYTHON_BIN) : sans ça, ils disparaissaient
	// silencieusement du .env à chaque sauvegarde depuis l'interface.
	managedKeys := map[string]bool{
		"OLLAMA_BASE_URL": true, "OLLAMA_MODEL": true, "OLLAMA_TIMEOUT_S": true,
		"MOCK_INTERFACE": true, "MOCKAGE_INTERFACE": true, "MOCK_AI": true,
		"USE_DOCKER_LLM": true,
	}
	var preserved []string
	if existing, errRead := os.ReadFile(cleanPath); errRead == nil {
		scanner := bufio.NewScanner(bytes.NewReader(existing))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 && !managedKeys[strings.TrimSpace(parts[0])] {
				preserved = append(preserved, line)
			}
		}
	}

	content := fmt.Sprintf(`# ==============================================================================
# Configuration Générale
# ==============================================================================

# Configuration du serveur Ollama IUT
OLLAMA_BASE_URL=%s
OLLAMA_MODEL=%s
OLLAMA_TIMEOUT_S=%.0f

# Mode hors-ligne / démo interface (true / false)
MOCK_INTERFACE=%t

# Simulation de l'IA hors-ligne (true / false)
MOCK_AI=%t

# Utilise le serveur Ollama local via Docker (true / false)
USE_DOCKER_LLM=%t
`, baseURL, model, timeout, mockInterface, mockAI, dockerLLM)

	if len(preserved) > 0 {
		content += "\n# Autres paramètres (préservés automatiquement)\n" + strings.Join(preserved, "\n") + "\n"
	}

	if err := writeEnvFileAtomic(cleanPath, []byte(content)); err != nil {
		return err
	}
	// Le .env vient d'être écrit avec le modèle affiché à l'utilisateur : il
	// redevient la seule source de vérité pour la suite de la session.
	sessionModel = ""

	// Suppression préventive de tout ancien src/.env pour ne garder STRICTEMENT que la racine du projet
	_ = os.Remove(filepath.Join(dir, "src", ".env"))
	_ = os.Remove(filepath.Join(dir, "src", ".env.exemple"))

	return nil
}
