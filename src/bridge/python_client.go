package bridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gitelligence-bridge/models"
)

// PythonClient implémente BackendClient en communiquant avec le sous-processus Python.
// Il ne contient AUCUNE logique métier et délègue l'intégralité du traitement à Python.
type PythonClient struct {
	pythonBin    string
	pythonBinErr error
	moduleName   string
	repoRoot     string
	appRoot      string

	// gen garde la fonction d'annulation de la génération LLM en cours
	// (commit, release notes, résolution de conflit) : voir CancelGeneration.
	gen generationCanceller
}

// NewPythonClient instancie un client communiquant avec le backend Python réel.
func NewPythonClient(repoRoot string) *PythonClient {
	appRoot := FindAppRoot(repoRoot)
	if isTestDir(repoRoot) {
		appRoot = repoRoot
	}
	return NewPythonClientWithAppRoot(repoRoot, appRoot)
}

// NewPythonClientWithAppRoot instancie un client en précisant la racine applicative.
//
// Si aucun interpréteur Python valide n'est résolu (cf. resolvePythonBin), la
// construction n'échoue pas immédiatement : l'erreur est conservée et renvoyée
// au premier appel réel (runPythonCommand). C'est CheckPythonEnvironment,
// appelé explicitement au démarrage du CLI (main.go), qui doit stopper le
// programme avant d'en arriver là quand le mode mock-interface n'est pas actif.
func NewPythonClientWithAppRoot(repoRoot, appRoot string) *PythonClient {
	if appRoot == "" {
		if isTestDir(repoRoot) {
			appRoot = repoRoot
		} else {
			appRoot = FindAppRoot(repoRoot)
		}
	}
	pyBin, err := resolvePythonBin(appRoot)

	return &PythonClient{
		pythonBin:    pyBin,
		pythonBinErr: err,
		moduleName:   "backend_python.service.core",
		repoRoot:     repoRoot,
		appRoot:      appRoot,
	}
}

// PythonEnvReport détaille le diagnostic approfondi de l'environnement Python.
type PythonEnvReport struct {
	Executable   string   `json:"executable"`
	Version      string   `json:"version"`
	Mode         string   `json:"mode"`
	MissingDeps  []string `json:"missing_deps"`
	AppLoadError string   `json:"app_load_error"`
	Success      bool     `json:"success"`
}

// runPythonProbe exécute le script de sonde avec l'interpréteur ciblé et valide les dépendances requises.
func runPythonProbe(pyBin, appRoot, mode string) (*PythonEnvReport, error) {
	base := filepath.Base(pyBin)
	if isReleaseBuild && (base == "gitelligence-backend" || base == "gitelligence-backend.exe") {
		if fi, err := os.Stat(pyBin); err != nil || fi.IsDir() {
			return nil, fmt.Errorf("le backend Python embarqué est introuvable : %s", pyBin)
		}
		return &PythonEnvReport{
			Executable: pyBin,
			Version:    "embarqué (PyInstaller)",
			Mode:       "Embarqué (release portable)",
			Success:    true,
		}, nil
	}

	probeScript := `import sys, json
required = ["git", "yaml"]
missing = []
for dep in required:
    try:
        __import__(dep)
    except ImportError:
        missing.append(dep)

app_err = ""
try:
    import backend_python.service.core
except Exception as e:
    app_err = str(e)

print(json.dumps({
    "executable": sys.executable,
    "version": sys.version.split()[0],
    "missing_deps": missing,
    "app_load_error": app_err,
    "success": len(missing) == 0 and not app_err
}))
`

	cmd := exec.Command(pyBin, "-c", probeScript)
	cmd.Dir = appRoot

	pathSep := string(os.PathListSeparator)
	appSrc := filepath.Join(appRoot, "src")
	env := os.Environ()
	if stat, errStat := os.Stat(appSrc); errStat == nil && stat.IsDir() {
		existing := os.Getenv("PYTHONPATH")
		if existing != "" {
			env = append(env, fmt.Sprintf("PYTHONPATH=%s%s%s", appSrc, pathSep, existing))
		} else {
			env = append(env, fmt.Sprintf("PYTHONPATH=%s", appSrc))
		}
	}
	cmd.Env = env

	out, errCmd := cmd.CombinedOutput()
	if errCmd != nil {
		return nil, fmt.Errorf("impossible d'exécuter l'interpréteur Python (%s) : %w (détail : %s)", pyBin, errCmd, strings.TrimSpace(string(out)))
	}

	var report PythonEnvReport
	if errJson := json.Unmarshal(out, &report); errJson != nil {
		return nil, fmt.Errorf("réponse inattendue de la vérification Python : %w (sortie : %s)", errJson, strings.TrimSpace(string(out)))
	}

	report.Mode = mode
	if len(report.MissingDeps) > 0 || report.AppLoadError != "" {
		report.Success = false
	}

	return &report, nil
}

// VerifyPythonEnvironment teste en profondeur l'environnement Python résolu pour appRoot :
//  1. Localisation de l'exécutable Python via ResolvePythonBin
//  2. Exécution d'un script de sonde vérifiant l'installation des dépendances requises (GitPython, PyYAML)
//  3. Vérification de l'import et du chargement du module backend de l'application
func VerifyPythonEnvironment(appRoot string) (*PythonEnvReport, error) {
	if appRoot == "" {
		appRoot = FindAppRoot()
	}

	pyBin, err := ResolvePythonBin(appRoot)
	if err != nil {
		return nil, err
	}

	mode := "Automatique (.venv)"
	if custom := ReadPythonBinFromEnv(appRoot); custom != "" {
		mode = "Personnalisé (variable PYTHON_BIN)"
	}

	return runPythonProbe(pyBin, appRoot, mode)
}

// SystemPythonCommandFor renvoie la commande à taper dans un terminal pour lancer
// l'interpréteur Python du système : "python" sous Windows, "python3" ailleurs
// (beaucoup de distributions Linux, dont Ubuntu/Debian, n'ont pas de "python").
// Sert uniquement aux messages d'aide : l'application elle-même n'utilise
// jamais l'interpréteur système (cf. ResolvePythonBin).
func SystemPythonCommandFor(goos string) string {
	if goos == "windows" {
		return "python"
	}
	return "python3"
}

// SystemPythonCommand applique SystemPythonCommandFor à l'OS courant.
func SystemPythonCommand() string {
	return SystemPythonCommandFor(runtime.GOOS)
}

// SetupEnvCommand renvoie la commande d'initialisation du .venv adaptée à l'OS courant.
func SetupEnvCommand() string {
	return SystemPythonCommand() + " scripts/setup_python_env.py"
}

// PythonBinExampleFor renvoie un exemple de valeur PYTHON_BIN dans le format de chemin de l'OS.
func PythonBinExampleFor(goos string) string {
	if goos == "windows" {
		return `C:\chemin\vers\python.exe`
	}
	return "/chemin/vers/python3"
}

// PythonBinExample applique PythonBinExampleFor à l'OS courant.
func PythonBinExample() string {
	return PythonBinExampleFor(runtime.GOOS)
}

// VerifyPythonCandidate teste un interpréteur candidat avant d'autoriser sa sauvegarde dans la configuration :
// - Si isAuto est true : teste l'environnement virtuel local (<appRoot>/.venv).
// - Sinon : teste le binaire personnalisé spécifié (avec tolérance 'activate' -> 'python').
func VerifyPythonCandidate(appRoot string, candidatePyBin string, isAuto bool) (*PythonEnvReport, error) {
	if appRoot == "" {
		appRoot = FindAppRoot()
	}

	targetPy := candidatePyBin
	mode := "Personnalisé (variable PYTHON_BIN)"

	if isAuto {
		venvPy := filepath.Join(appRoot, ".venv", "Scripts", "python.exe")
		if runtime.GOOS != "windows" {
			venvPy = filepath.Join(appRoot, ".venv", "bin", "python")
		}
		if fi, err := os.Stat(venvPy); err != nil || fi.IsDir() {
			return nil, fmt.Errorf("aucun environnement virtuel .venv valide trouvé dans %s (exécutez : %s)", appRoot, SetupEnvCommand())
		}
		targetPy = venvPy
		mode = "Automatique (.venv)"
	} else {
		if filepath.Base(targetPy) == "activate" {
			candidate := filepath.Join(filepath.Dir(targetPy), "python")
			if runtime.GOOS == "windows" {
				candidate = filepath.Join(filepath.Dir(targetPy), "python.exe")
			}
			if fi, errStat := os.Stat(candidate); errStat == nil && !fi.IsDir() {
				targetPy = candidate
			}
		}
		if fi, errStat := os.Stat(targetPy); errStat != nil || fi.IsDir() {
			return nil, fmt.Errorf("l'exécutable Python spécifié est introuvable ou inaccessible : %s", targetPy)
		}
	}

	return runPythonProbe(targetPy, appRoot, mode)
}

// CheckPythonEnvironment vérifie qu'un interpréteur Python valide est résolu
// et que toutes les dépendances requises sont présentes et prêtes à l'emploi.
func CheckPythonEnvironment(appRoot string) error {
	report, err := VerifyPythonEnvironment(appRoot)
	if err != nil {
		return fmt.Errorf("environnement Python invalide : %w", err)
	}
	if !report.Success {
		var details []string
		if len(report.MissingDeps) > 0 {
			details = append(details, fmt.Sprintf("dépendance(s) manquante(s) : %s", strings.Join(report.MissingDeps, ", ")))
		} else if report.AppLoadError != "" {
			details = append(details, fmt.Sprintf("erreur chargement backend : %s", report.AppLoadError))
		}
		details = append(details, "Pour installer les dépendances nécessaires, exécutez :\n    "+SetupEnvCommand())
		return fmt.Errorf("environnement Python invalide : %s", strings.Join(details, "\n"))
	}
	return nil
}

// ResolvePythonBin détermine quel interpréteur Python utiliser, par ordre de priorité :
//  1. PYTHON_BIN (variable d'environnement système, ou définie dans le .env applicatif) ;
//  2. l'environnement virtuel autonome créé dans les fichiers de l'application
//     (<appRoot>/.venv, via scripts/setup_python_env.py).
//
// Aucun repli sur l'interpréteur système : un repli silencieux ("python3" sous
// Unix, "python" sous Windows) ferait démarrer l'application même sans
// dépendances installées, pour planter plus tard avec un ModuleNotFoundError
// incompréhensible. On préfère échouer tout de suite, explicitement.
func ResolvePythonBin(appRoot string) (string, error) {
	if appRoot == "" {
		appRoot = FindAppRoot()
	}
	if embeddedPath, ok, err := ResolveEmbeddedBackend(appRoot); err != nil {
		return "", err
	} else if ok {
		return embeddedPath, nil
	}
	if customPy := ReadPythonBinFromEnv(appRoot); customPy != "" {
		// Tolérance utilisateur : si le script d'activation 'activate' a été renseigné à la place du binaire python
		if filepath.Base(customPy) == "activate" {
			candidate := filepath.Join(filepath.Dir(customPy), "python")
			if runtime.GOOS == "windows" {
				candidate = filepath.Join(filepath.Dir(customPy), "python.exe")
			}
			if fi, errStat := os.Stat(candidate); errStat == nil && !fi.IsDir() {
				return candidate, nil
			}
		}
		return customPy, nil
	}

	venvPy := filepath.Join(appRoot, ".venv", "Scripts", "python.exe")
	if runtime.GOOS != "windows" {
		venvPy = filepath.Join(appRoot, ".venv", "bin", "python")
	}
	if _, err := os.Stat(venvPy); err == nil {
		return venvPy, nil
	}

	return "", fmt.Errorf(
		"Aucun environnement Python valide n'a été trouvé.\n"+
			"Pour initialiser l'environnement de l'application, exécutez :\n"+
			"    %s\n\n"+
			"Pour utiliser un interpréteur existant, renseignez PYTHON_BIN dans votre .env :\n"+
			"    PYTHON_BIN=%s",
		SetupEnvCommand(), PythonBinExample(),
	)
}

func resolvePythonBin(appRoot string) (string, error) {
	return ResolvePythonBin(appRoot)
}

// generationWaitDelay borne l'attente après l'arrêt forcé du processus Python :
// si un sous-processus garde stdout ouvert, Wait rend la main malgré tout.
const generationWaitDelay = 2 * time.Second

// buildPythonCommand prépare la commande Python avec PYTHONPATH et variables d'environnement applicatives.
func (p *PythonClient) buildPythonCommand(args ...string) (*exec.Cmd, error) {
	return p.buildPythonCommandContext(context.Background(), args...)
}

// buildPythonCommandContext prépare la commande Python liée à ctx : annuler ctx
// tue le processus, ce qui ferme sa connexion HTTP vers Ollama et arrête
// l'inférence côté serveur.
func (p *PythonClient) buildPythonCommandContext(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if p.pythonBinErr != nil {
		return nil, p.pythonBinErr
	}

	var fullArgs []string
	if isReleaseBuild && filepath.Base(p.pythonBin) == "gitelligence-backend" || filepath.Base(p.pythonBin) == "gitelligence-backend.exe" {
		fullArgs = make([]string, 0, len(args)+2)
	} else {
		fullArgs = []string{"-m", p.moduleName}
	}
	hasRepoArg := false
	for _, a := range args {
		if a == "--repo" {
			hasRepoArg = true
			break
		}
	}
	fullArgs = append(fullArgs, args...)
	if !hasRepoArg && p.repoRoot != "" {
		fullArgs = append(fullArgs, "--repo", p.repoRoot)
	}

	cmd := exec.CommandContext(ctx, p.pythonBin, fullArgs...)
	cmd.Dir = p.repoRoot
	if ctx.Done() != nil {
		// Commande annulable (génération) : borne l'attente après l'arrêt forcé.
		cmd.WaitDelay = generationWaitDelay
	}

	env := os.Environ()

	// 1. PYTHONPATH pointe sur le dossier src de l'application.
	// os.PathListSeparator vaut ';' sous Windows et ':' ailleurs : un ':' en
	// dur cassait PYTHONPATH sous Windows dès qu'une valeur préexistait.
	pathSep := string(os.PathListSeparator)
	appSrc := filepath.Join(p.appRoot, "src")
	if stat, err := os.Stat(appSrc); err == nil && stat.IsDir() {
		existing := os.Getenv("PYTHONPATH")
		if existing != "" {
			env = append(env, fmt.Sprintf("PYTHONPATH=%s%s%s", appSrc, pathSep, existing))
		} else {
			env = append(env, fmt.Sprintf("PYTHONPATH=%s", appSrc))
		}
	} else {
		// Candidats de secours si appSrc non résolu
		candidates := []string{
			filepath.Join(p.repoRoot, "src"),
			filepath.Join(p.repoRoot, "SAE_sujet_8_application_intelligente", "src"),
			filepath.Join(".", "src"),
			filepath.Join("..", "src"),
		}
		for _, cand := range candidates {
			if abs, err := filepath.Abs(cand); err == nil {
				if stat, err := os.Stat(abs); err == nil && stat.IsDir() {
					existing := os.Getenv("PYTHONPATH")
					if existing != "" {
						env = append(env, fmt.Sprintf("PYTHONPATH=%s%s%s", abs, pathSep, existing))
					} else {
						env = append(env, fmt.Sprintf("PYTHONPATH=%s", abs))
					}
					break
				}
			}
		}
	}

	// 2. Configuration chargée exclusivement depuis l'application (p.appRoot, JAMAIS p.repoRoot)
	cfg := LoadConfigFromEnv(p.appRoot, false)
	mockAIStr := "false"
	if cfg.MockAI {
		mockAIStr = "true"
	}

	// En mode Docker, le serveur Ollama est exposé localement par le conteneur.
	// L'URL distante reste stockée dans le .env pour pouvoir y revenir lorsque
	// l'option est désactivée.
	env = append(env,
		fmt.Sprintf("LLM_PROVIDER=%s", ActiveProvider(cfg)),
		fmt.Sprintf("LLM_REASONING_EFFORT=%s", NormalizeReasoningEffort(cfg.LLMReasoningEffort)),
		fmt.Sprintf("OLLAMA_BASE_URL=%s", EffectiveOllamaBaseURL(cfg)),
		fmt.Sprintf("OLLAMA_MODEL=%s", cfg.OllamaModel),
		fmt.Sprintf("OLLAMA_TIMEOUT_S=%.0f", cfg.TimeoutS),
		fmt.Sprintf("OPENAI_MODEL=%s", cfg.OpenAIModel),
		fmt.Sprintf("OPENAI_BASE_URL=%s", cfg.OpenAIBaseURL),
		fmt.Sprintf("ANTHROPIC_MODEL=%s", cfg.AnthropicModel),
		fmt.Sprintf("ANTHROPIC_BASE_URL=%s", cfg.AnthropicBaseURL),
		fmt.Sprintf("MOCK_AI=%s", mockAIStr),
		fmt.Sprintf("USE_DOCKER_LLM=%t", cfg.DockerLLM),
		fmt.Sprintf("GITELLIGENCE_APP_ROOT=%s", p.appRoot),
		fmt.Sprintf("SMART_COMMIT_APP_ROOT=%s", p.appRoot),
	)
	// Les clés API sont transmises uniquement par variable d'environnement du
	// sous-processus (jamais en arguments CLI ni logguées).
	if cfg.LLMAPIKey != "" {
		env = append(env, fmt.Sprintf("LLM_API_KEY=%s", cfg.LLMAPIKey))
	}
	if cfg.LLMModel != "" {
		env = append(env, fmt.Sprintf("LLM_MODEL=%s", cfg.LLMModel))
	}
	if cfg.LLMBaseURL != "" {
		env = append(env, fmt.Sprintf("LLM_BASE_URL=%s", cfg.LLMBaseURL))
	}
	if cfg.OpenAIAPIKey != "" {
		env = append(env, fmt.Sprintf("OPENAI_API_KEY=%s", cfg.OpenAIAPIKey))
	}
	if cfg.AnthropicAPIKey != "" {
		env = append(env, fmt.Sprintf("ANTHROPIC_API_KEY=%s", cfg.AnthropicAPIKey))
	}
	cmd.Env = env
	return cmd, nil
}

// runPythonCommand exécute la commande Python et récupère stdout
func (p *PythonClient) runPythonCommand(args ...string) ([]byte, error) {
	return p.runPythonCommandContext(context.Background(), args...)
}

// runPythonCommandContext exécute la commande Python, interrompue si ctx est annulé.
func (p *PythonClient) runPythonCommandContext(ctx context.Context, args ...string) ([]byte, error) {
	cmd, err := p.buildPythonCommandContext(ctx, args...)
	if err != nil {
		return nil, err
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.Canceled {
			return nil, ErrGenerationCanceled
		}
		return nil, fmt.Errorf("%v (détail stderr : %s)", err, strings.TrimSpace(stderr.String()))
	}

	return stdout.Bytes(), nil
}

type pythonStreamEnvelope struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// runPythonStreamingCommand exécute le backend Python avec --stream et remonte les événements de progression en temps réel.
func (p *PythonClient) runPythonStreamingCommand(ctx context.Context, onProgress func(models.GenerationProgress), args ...string) ([]byte, error) {
	streamArgs := append(append([]string(nil), args...), "--stream")
	cmd, err := p.buildPythonCommandContext(ctx, streamArgs...)
	if err != nil {
		return nil, err
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("impossible d'ouvrir le flux stdout Python : %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("impossible de démarrer Python : %w", err)
	}

	scanner := bufio.NewScanner(stdoutPipe)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var finalPayload []byte
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var env pythonStreamEnvelope
		if errUnmarshal := json.Unmarshal(line, &env); errUnmarshal != nil {
			continue
		}

		switch env.Event {
		case "progress":
			if onProgress != nil {
				var prog models.GenerationProgress
				if json.Unmarshal(line, &prog) == nil {
					onProgress(prog)
				}
			}
		case "result":
			if len(env.Data) > 0 {
				finalPayload = append([]byte(nil), env.Data...)
			}
		default:
			if env.Event == "" {
				finalPayload = append([]byte(nil), line...)
			}
		}
	}

	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	if ctx.Err() == context.Canceled {
		return nil, ErrGenerationCanceled
	}
	if waitErr != nil {
		return nil, fmt.Errorf("%v (détail stderr : %s)", waitErr, strings.TrimSpace(stderr.String()))
	}
	if scanErr != nil {
		return nil, fmt.Errorf("erreur de lecture du flux Python : %w", scanErr)
	}
	if len(finalPayload) == 0 {
		return nil, fmt.Errorf("réponse finale absente du backend Python (stderr : %s)", strings.TrimSpace(stderr.String()))
	}

	return finalPayload, nil
}

// CancelGeneration interrompt la génération LLM en cours en tuant le
// sous-processus Python. La méthode de génération concernée renvoie alors
// ErrGenerationCanceled. Renvoie false si aucune génération n'était en cours.
// Aucun risque pour le dépôt : les générations ne modifient jamais Git.
func (p *PythonClient) CancelGeneration() bool {
	return p.gen.cancelCurrent()
}

// IsMock indique si le client est en mode test.
func (p *PythonClient) IsMock() bool {
	return false
}

// GetRepoStatus interroge le backend pour connaître l'état du dépôt Git
func (p *PythonClient) GetRepoStatus() (*models.RepoStatus, error) {
	out, err := p.runPythonCommand("--action", "status")
	if err != nil {
		return nil, err
	}

	var status models.RepoStatus
	if err := json.Unmarshal(out, &status); err != nil {
		return nil, fmt.Errorf("impossible de décoder le statut renvoyé par Python : %w", err)
	}
	return &status, nil
}

// GetDiff demande à Python l'analyse et la sanitisation des fichiers staged
func (p *PythonClient) GetDiff() (*models.DiffResponse, error) {
	out, err := p.runPythonCommand("--action", "diff")
	if err != nil {
		return nil, err
	}

	var diffResp models.DiffResponse
	if err := json.Unmarshal(out, &diffResp); err != nil {
		return nil, fmt.Errorf("erreur de parsing du diff JSON : %w", err)
	}
	if !diffResp.Success && diffResp.Error != "" {
		return nil, fmt.Errorf("%s", diffResp.Error)
	}
	return &diffResp, nil
}

// StageAll demande à Python d'exécuter l'indexation de tous les fichiers
func (p *PythonClient) StageAll() (*models.ActionResult, error) {
	out, err := p.runPythonCommand("--action", "stage-all")
	if err != nil {
		return nil, err
	}

	var res models.ActionResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// GenerateCommit demande au backend Python d'interroger le LLM avec le diff
func (p *PythonClient) GenerateCommit(feedback string) (*models.CommitProposal, error) {
	return p.GenerateCommitWithProgress(feedback, nil)
}

// GenerateCommitWithProgress interroge le backend Python en mode streaming lorsque onProgress est fourni.
func (p *PythonClient) GenerateCommitWithProgress(feedback string, onProgress func(models.GenerationProgress)) (*models.CommitProposal, error) {
	ctx, done := p.gen.begin()
	defer done()

	args := []string{"--action", "generate-commit"}
	if strings.TrimSpace(feedback) != "" {
		args = append(args, "--feedback", feedback)
	}

	var out []byte
	var err error
	if onProgress != nil {
		out, err = p.runPythonStreamingCommand(ctx, onProgress, args...)
	} else {
		out, err = p.runPythonCommandContext(ctx, args...)
	}
	if err != nil {
		return nil, err
	}

	var proposal models.CommitProposal
	if err := json.Unmarshal(out, &proposal); err != nil {
		return nil, fmt.Errorf("erreur lors du décodage de la proposition LLM : %w", err)
	}
	if !proposal.Success {
		errMsg := proposal.Error
		if errMsg == "" {
			errMsg = "erreur : aucune réponse du serveur LLM (timeout)"
		}
		return &proposal, fmt.Errorf("%s", errMsg)
	}
	return &proposal, nil
}

// ApplyCommit demande à Python d'effectuer le commit Git
func (p *PythonClient) ApplyCommit(message string) (*models.ActionResult, error) {
	out, err := p.runPythonCommand("--action", "apply-commit", "--message", message)
	if err != nil {
		return nil, err
	}

	var res models.ActionResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Push demande à Python d'exécuter le git push
func (p *PythonClient) Push() (*models.ActionResult, error) {
	out, err := p.runPythonCommand("--action", "push")
	if err != nil {
		return nil, err
	}

	var res models.ActionResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// GetReleaseNotes demande à Python de générer les notes de version entre deux tags
func (p *PythonClient) GetReleaseNotes(fromTag, toTag string) (*models.ReleaseNotesResponse, error) {
	return p.GetReleaseNotesWithProgress(fromTag, toTag, nil)
}

// GetReleaseNotesWithProgress génère les notes de version en remontant la progression en temps réel.
func (p *PythonClient) GetReleaseNotesWithProgress(fromTag, toTag string, onProgress func(models.GenerationProgress)) (*models.ReleaseNotesResponse, error) {
	ctx, done := p.gen.begin()
	defer done()

	args := []string{"--action", "release-notes", "--from", fromTag, "--to", toTag}
	var out []byte
	var err error
	if onProgress != nil {
		out, err = p.runPythonStreamingCommand(ctx, onProgress, args...)
	} else {
		out, err = p.runPythonCommandContext(ctx, args...)
	}
	if err != nil {
		return nil, err
	}

	var res models.ReleaseNotesResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	if !res.Success && res.Error != "" {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// GetRecentCommits demande à Python de récupérer l'historique complet ou récent des commits
func (p *PythonClient) GetRecentCommits(limit int) (*models.CommitsResponse, error) {
	args := []string{"--action", "commits"}
	if limit > 0 {
		args = append(args, "--limit", strconv.Itoa(limit))
	}
	out, err := p.runPythonCommand(args...)
	if err != nil {
		return nil, err
	}

	var res models.CommitsResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("erreur de décodage des commits : %w", err)
	}
	if !res.Success && res.Error != "" {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// GetSprintReport demande au backend Python de générer un compte-rendu de sprint.
func (p *PythonClient) GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error) {
	ctx, done := p.gen.begin()
	defer done()

	args := []string{"--action", "sprint-report", "--sprint-number", strconv.Itoa(sprintNumber)}
	if since != "" {
		args = append(args, "--since", since)
	}
	if until != "" {
		args = append(args, "--until", until)
	}

	var out []byte
	var err error
	if onProgress != nil {
		out, err = p.runPythonStreamingCommand(ctx, onProgress, args...)
	} else {
		out, err = p.runPythonCommandContext(ctx, args...)
	}
	if err != nil {
		return nil, err
	}

	var res models.SprintReportResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("erreur de décodage du sprint report : %w", err)
	}
	if !res.Success && res.Error != "" {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// GetSprintReportSync version synchrone (sans callback de progression).
func (p *PythonClient) GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error) {
	return p.GetSprintReport(sprintNumber, since, until, nil)
}

// GetConfig lit la configuration depuis le fichier .env de l'application
func (p *PythonClient) GetConfig() (*models.ConfigResponse, error) {
	return LoadConfigFromEnv(p.appRoot, false), nil
}

// SaveConfig enregistre la configuration dans le fichier .env applicatif et notifie Python
func (p *PythonClient) SaveConfig(baseURL, model string, timeout float64, mockInterface bool, mockAI ...bool) (*models.ActionResult, error) {
	envPath := FindAppEnvPath(p.appRoot)
	if err := WriteEnvFile(envPath, baseURL, model, timeout, mockInterface, mockAI...); err != nil {
		return nil, fmt.Errorf("impossible d'écrire dans le fichier .env applicatif : %w", err)
	}

	_, _ = p.runPythonCommand(
		"--action", "save-config",
		"--base-url", baseURL,
		"--model", model,
		"--timeout", fmt.Sprintf("%f", timeout),
	)

	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Configuration sauvegardée dans %s.", filepath.Base(envPath)),
	}, nil
}

// PingOllama teste la connexion avec le serveur Ollama de l'IUT
func (p *PythonClient) PingOllama() (*models.PingResponse, error) {
	out, err := p.runPythonCommand("--action", "ping-ollama")
	if err != nil {
		return nil, err
	}

	var ping models.PingResponse
	if err := json.Unmarshal(out, &ping); err != nil {
		return nil, err
	}
	return &ping, nil
}

// SaveMarkdownFile écrit le changelog exporté dans le dépôt analysé, à un
// chemin relatif à sa racine, en créant les dossiers intermédiaires.
func (p *PythonClient) SaveMarkdownFile(relPath, content string) error {
	return writeFileInRepo(p.repoRoot, relPath, content)
}

// writeFileInRepo écrit content dans <racine Git>/relPath et crée les dossiers
// manquants (ex: release-notes/). La racine est recherchée depuis repoRoot :
// --repo peut désigner un sous-dossier du dépôt, que le backend Python accepte.
// Refuse tout chemin absolu ou sortant de la racine du dépôt (anti path-traversal).
func writeFileInRepo(repoRoot, relPath, content string) error {
	cleanRel := strings.TrimSpace(relPath)
	if cleanRel == "" {
		return fmt.Errorf("chemin de fichier vide")
	}
	if filepath.IsAbs(cleanRel) {
		return fmt.Errorf("chemin absolu refusé : %s", cleanRel)
	}
	absRoot, err := filepath.Abs(FindGitRoot(repoRoot))
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(filepath.Join(absRoot, filepath.FromSlash(cleanRel)))
	if err != nil {
		return err
	}
	relCheck, err := filepath.Rel(absRoot, absTarget)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return fmt.Errorf("chemin hors du dépôt refusé : %s", cleanRel)
	}
	if err := os.MkdirAll(filepath.Dir(absTarget), 0755); err != nil {
		return err
	}
	return os.WriteFile(absTarget, []byte(content), 0644)
}

// FindGitRoot remonte depuis dir jusqu'au dossier contenant ".git" (dossier,
// ou fichier pour un worktree ou un sous-module). Renvoie dir tel quel s'il
// n'est dans aucun dépôt.
func FindGitRoot(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	for current := abs; ; {
		if _, err := os.Stat(filepath.Join(current, ".git")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return dir
		}
		current = parent
	}
}

// IsDockerLLM indique si le mode Docker LLM est activé.
func (p *PythonClient) IsDockerLLM() bool {
	return ReadDockerLLMSettingFromEnv(p.appRoot)
}

// dockerComposeCommand prépare une commande docker compose depuis la racine de
// l'application. Le contexte permet de borner les commandes de diagnostic qui
// ne doivent jamais bloquer l'interface.
func (p *PythonClient) dockerComposeCommand(ctx context.Context, args ...string) (*exec.Cmd, error) {
	dockerDir := p.appRoot
	if embeddedDir, ok, err := ResolveEmbeddedDockerDir(p.appRoot); err != nil {
		return nil, err
	} else if ok {
		dockerDir = embeddedDir
	}

	composeFile := filepath.Join(dockerDir, "docker-compose.yml")
	if _, err := os.Stat(composeFile); err != nil {
		return nil, fmt.Errorf("fichier docker-compose.yml introuvable à la racine de l'application : %s", composeFile)
	}

	cmdArgs := []string{"compose", "-f", composeFile}
	envFile := filepath.Join(p.appRoot, ".env")
	if _, err := os.Stat(envFile); err == nil {
		cmdArgs = append(cmdArgs, "--env-file", envFile)
	}
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.CommandContext(ctx, "docker", cmdArgs...)
	cmd.Dir = dockerDir
	return cmd, nil
}

// dockerComposeOutput exécute une commande docker compose et renvoie stdout et
// stderr combinés. Utilisé pour les actions où les logs de build sont utiles.
func (p *PythonClient) dockerComposeOutput(args ...string) ([]byte, error) {
	cmd, err := p.dockerComposeCommand(context.Background(), args...)
	if err != nil {
		return nil, err
	}
	return cmd.CombinedOutput()
}

// DockerOllamaStatus vérifie si le conteneur Ollama du projet Compose est en
// cours d'exécution. Une indisponibilité de Docker n'est pas une erreur fatale :
// elle est exposée dans le champ Error pour que l'interface puisse l'afficher.
func (p *PythonClient) DockerOllamaStatus() (*models.DockerStatusResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd, err := p.dockerComposeCommand(ctx, "ps", "-q", "ollama")
	if err != nil {
		return &models.DockerStatusResponse{
			Success: false,
			Running: false,
			Error:   fmt.Sprintf("impossible de vérifier le conteneur Ollama : %s", err),
		}, nil
	}

	// Output ne renvoie que stdout en cas de succès : un warning Docker Compose
	// sur stderr ne peut donc pas être confondu avec un identifiant de conteneur.
	output, err := cmd.Output()
	if err != nil {
		detail := ""
		if exitErr, ok := err.(*exec.ExitError); ok {
			detail = strings.TrimSpace(string(exitErr.Stderr))
		}
		if ctx.Err() == context.DeadlineExceeded {
			detail = "délai d'attente dépassé (10s)"
		}
		if detail == "" {
			detail = err.Error()
		}
		return &models.DockerStatusResponse{
			Success: false,
			Running: false,
			Error:   fmt.Sprintf("impossible de vérifier le conteneur Ollama : %s", detail),
		}, nil
	}

	containerID := strings.TrimSpace(string(output))
	return &models.DockerStatusResponse{
		Success:     true,
		Running:     containerID != "",
		ContainerID: containerID,
	}, nil
}

// runDockerCompose exécute une commande docker compose depuis la racine de
// l'application et normalise les erreurs (binaire absent, sortie vide, etc.).
func (p *PythonClient) runDockerCompose(args ...string) (*models.ActionResult, error) {
	output, err := p.dockerComposeOutput(args...)
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			detail = err.Error()
		}
		action := "du lancement"
		if len(args) > 0 && args[0] == "down" {
			action = "de l'arrêt"
		}
		return &models.ActionResult{
			Success: false,
			Error:   fmt.Sprintf("échec %s du conteneur Ollama : %s", action, detail),
		}, err
	}

	if len(args) > 0 && args[0] == "down" {
		return &models.ActionResult{
			Success: true,
			Message: "Conteneur Ollama arrêté.",
		}, nil
	}

	return &models.ActionResult{
		Success: true,
		Message: "Commande de démarrage envoyée. Vérifiez la ligne « Conteneur Docker » et les logs en cas d'arrêt.",
	}, nil
}

// StartDockerOllama lance le conteneur Ollama via docker compose.
// --build garantit que les modifications du Dockerfile ou de entrypoint.sh
// sont prises en compte, tout en réutilisant le cache Docker.
func (p *PythonClient) StartDockerOllama() (*models.ActionResult, error) {
	return p.runDockerCompose("up", "-d", "--build")
}

// StopDockerOllama arrête le conteneur Ollama via docker compose en conservant les volumes.
func (p *PythonClient) StopDockerOllama() (*models.ActionResult, error) {
	return p.StopDockerOllamaWithVolumes(false)
}

// StopDockerOllamaWithVolumes arrête le conteneur Ollama via docker compose,
// en ajoutant -v si removeVolumes vaut true pour supprimer les volumes de données.
func (p *PythonClient) StopDockerOllamaWithVolumes(removeVolumes bool) (*models.ActionResult, error) {
	if removeVolumes {
		return p.runDockerCompose("down", "-v")
	}
	return p.runDockerCompose("down")
}

// runActionResult exécute une action Python qui renvoie un ActionResult. Un refus
// métier (success=false) devient une erreur portant le message du backend : pour
// les conflits, l'interface ne doit jamais confondre un refus avec un succès.
func (p *PythonClient) runActionResult(args ...string) (*models.ActionResult, error) {
	out, err := p.runPythonCommand(args...)
	if err != nil {
		return nil, err
	}
	var res models.ActionResult
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("réponse inattendue du backend Python : %w", err)
	}
	if !res.Success {
		msg := res.Error
		if msg == "" {
			msg = "le backend a refusé l'opération sans préciser la raison"
		}
		return &res, fmt.Errorf("%s", msg)
	}
	return &res, nil
}

// ListConflicts demande au backend l'opération en cours et ses fichiers en conflit.
func (p *PythonClient) ListConflicts() (*models.ConflictListResponse, error) {
	out, err := p.runPythonCommand("--action", "list-conflicts")
	if err != nil {
		return nil, err
	}
	var res models.ConflictListResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("impossible de décoder la liste des conflits : %w", err)
	}
	if !res.Success {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// ResolveConflict demande une proposition de résolution IA. Le backend
// n'écrit rien sur disque : c'est ApplyConflict qui le fera après validation.
func (p *PythonClient) ResolveConflict(filePath string) (*models.ConflictResolution, error) {
	return p.ResolveConflictWithProgress(filePath, nil)
}

// ResolveConflictWithProgress interroge l'IA en mode streaming lorsque onProgress
// est fourni, pour afficher la progression comme la génération de commit.
func (p *PythonClient) ResolveConflictWithProgress(filePath string, onProgress func(models.GenerationProgress)) (*models.ConflictResolution, error) {
	ctx, done := p.gen.begin()
	defer done()

	args := []string{"--action", "resolve-conflict", "--file", filePath}
	var out []byte
	var err error
	if onProgress != nil {
		out, err = p.runPythonStreamingCommand(ctx, onProgress, args...)
	} else {
		out, err = p.runPythonCommandContext(ctx, args...)
	}
	if err != nil {
		return nil, err
	}
	var res models.ConflictResolution
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("impossible de décoder la proposition de résolution : %w", err)
	}
	if !res.Success {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// ApplyConflict écrit le contenu validé par l'utilisateur et marque le fichier
// résolu. Le contenu transite par un fichier temporaire : un fichier source
// entier dépasserait la limite d'une ligne de commande Windows (~32 000 caractères).
func (p *PythonClient) ApplyConflict(filePath, resolvedContent string) (*models.ActionResult, error) {
	tmp, err := os.CreateTemp("", "gitelligence-resolution-*.txt")
	if err != nil {
		return nil, fmt.Errorf("impossible de créer le fichier temporaire de résolution : %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.WriteString(resolvedContent); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("impossible d'écrire la résolution temporaire : %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("impossible de finaliser la résolution temporaire : %w", err)
	}
	return p.runActionResult("--action", "apply-conflict", "--file", filePath, "--resolved-content-file", tmpPath)
}

// TakeSide résout un conflit en gardant entièrement une version ("ours" ou "theirs").
func (p *PythonClient) TakeSide(filePath, side string) (*models.ActionResult, error) {
	return p.runActionResult("--action", "take-side", "--file", filePath, "--side", side)
}

// AbortOperation annule le merge, rebase, cherry-pick ou revert en cours.
func (p *PythonClient) AbortOperation() (*models.ActionResult, error) {
	return p.runActionResult("--action", "abort-operation")
}

// ListBranches demande au backend la branche courante et les branches intégrables.
func (p *PythonClient) ListBranches() (*models.BranchListResponse, error) {
	var res models.BranchListResponse
	if err := p.runDecoded(&res, "--action", "branches"); err != nil {
		return nil, err
	}
	if !res.Success {
		return &res, backendRefusal(res.Error)
	}
	return &res, nil
}

// AnalyzeIntegration analyse l'intégration de target, sans rien modifier.
func (p *PythonClient) AnalyzeIntegration(target string) (*models.IntegrationAnalysis, error) {
	var res models.IntegrationAnalysis
	if err := p.runDecoded(&res, "--action", "analyze-integration", "--target", target); err != nil {
		return nil, err
	}
	if !res.Success {
		return &res, backendRefusal(res.Error)
	}
	return &res, nil
}

// Integrate lance le merge ou le rebase de target dans la branche courante.
// Un conflit n'est pas une erreur : Status vaut alors "conflicts".
func (p *PythonClient) Integrate(target, strategy string) (*models.IntegrationResult, error) {
	return p.runIntegration("--action", "integrate", "--target", target, "--strategy", strategy)
}

// ContinueRebase poursuit le rebase en cours après la résolution des conflits.
func (p *PythonClient) ContinueRebase() (*models.IntegrationResult, error) {
	return p.runIntegration("--action", "continue-rebase")
}

func (p *PythonClient) runIntegration(args ...string) (*models.IntegrationResult, error) {
	var res models.IntegrationResult
	if err := p.runDecoded(&res, args...); err != nil {
		return nil, err
	}
	if !res.Success {
		return &res, backendRefusal(res.Error)
	}
	return &res, nil
}

// runDecoded exécute une action Python et décode son objet JSON dans out.
func (p *PythonClient) runDecoded(out interface{}, args ...string) error {
	raw, err := p.runPythonCommand(args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("réponse inattendue du backend Python : %w", err)
	}
	return nil
}

// backendRefusal convertit un refus métier (success=false) en erreur lisible.
func backendRefusal(msg string) error {
	if msg == "" {
		msg = "le backend a refusé l'opération sans préciser la raison"
	}
	return fmt.Errorf("%s", msg)
}

// SaveConfigWithDockerLLM persiste la configuration avec l'option USE_DOCKER_LLM explicite.
func (p *PythonClient) SaveConfigWithDockerLLM(baseURL, model string, timeout float64, mockInterface bool, dockerLLM bool, mockAI ...bool) (*models.ActionResult, error) {
	envPath := FindAppEnvPath(p.appRoot)
	if err := WriteEnvFileWithDockerLLM(envPath, baseURL, model, timeout, mockInterface, dockerLLM, mockAI...); err != nil {
		return nil, fmt.Errorf("impossible d'écrire dans le fichier .env applicatif : %w", err)
	}

	_, _ = p.runPythonCommand(
		"--action", "save-config",
		"--base-url", baseURL,
		"--model", model,
		"--timeout", fmt.Sprintf("%f", timeout),
	)

	return &models.ActionResult{
		Success: true,
		Message: fmt.Sprintf("Configuration sauvegardée dans %s (USE_DOCKER_LLM=%t).", filepath.Base(envPath), dockerLLM),
	}, nil
}

// RestartDockerOllama redémarre le conteneur Ollama via docker compose.
func (p *PythonClient) RestartDockerOllama() (*models.ActionResult, error) {
	return p.runDockerCompose("restart", "ollama")
}

// GetDockerLogs extrait les dernières lignes de journaux d'exécution du conteneur Ollama.
func (p *PythonClient) GetDockerLogs(tailLines int) (*models.DockerLogsResponse, error) {
	if tailLines <= 0 {
		tailLines = 100
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd, err := p.dockerComposeCommand(ctx, "logs", fmt.Sprintf("--tail=%d", tailLines), "--timestamps", "--no-log-prefix", "ollama")
	if err != nil {
		return &models.DockerLogsResponse{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return &models.DockerLogsResponse{
			Success: false,
			Logs:    detail,
			Error:   detail,
		}, nil
	}

	return &models.DockerLogsResponse{
		Success:   true,
		Logs:      string(out),
		TailLines: tailLines,
	}, nil
}

// ListPRBranches interroge le backend Python pour lister les branches cibles candidates
// et vérifier l'état de poussée ainsi que la disponibilité de `gh`.
func (p *PythonClient) ListPRBranches() (*models.PRBranchesResponse, error) {
	out, err := p.runPythonCommand("--action", "list-pr-branches")
	if err != nil {
		return nil, err
	}
	var res models.PRBranchesResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("impossible de décoder la liste des branches PR : %w", err)
	}
	if !res.Success {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// GeneratePR génère le titre et la description d'une Pull Request sans suivi de progression.
func (p *PythonClient) GeneratePR(baseBranch, feedback string) (*models.PRProposal, error) {
	return p.GeneratePRWithProgress(baseBranch, feedback, nil)
}

// GeneratePRWithProgress génère le titre et la description d'une Pull Request avec
// remontée temps réel de la progression (tokens/durée) et support d'annulation.
func (p *PythonClient) GeneratePRWithProgress(baseBranch, feedback string, onProgress func(models.GenerationProgress)) (*models.PRProposal, error) {
	ctx, done := p.gen.begin()
	defer done()

	args := []string{"--action", "generate-pr"}
	if strings.TrimSpace(baseBranch) != "" {
		args = append(args, "--base", baseBranch)
	}
	if strings.TrimSpace(feedback) != "" {
		args = append(args, "--feedback", feedback)
	}

	var out []byte
	var err error
	if onProgress != nil {
		out, err = p.runPythonStreamingCommand(ctx, onProgress, args...)
	} else {
		out, err = p.runPythonCommandContext(ctx, args...)
	}
	if err != nil {
		return nil, err
	}

	var res models.PRProposal
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("impossible de décoder la proposition de Pull Request : %w", err)
	}
	if !res.Success {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}

// CreatePR crée une Pull Request sur GitHub via `gh pr create` en passant le corps
// par un fichier temporaire pour éviter toute limite de longueur de ligne de commande.
func (p *PythonClient) CreatePR(req models.CreatePRRequest) (*models.CreatePRResponse, error) {
	tmp, err := os.CreateTemp("", "gitelligence-pr-body-*.md")
	if err != nil {
		return nil, fmt.Errorf("impossible de créer le fichier temporaire de description PR : %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.WriteString(req.Body); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("impossible d'écrire la description PR temporaire : %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("impossible de finaliser la description PR temporaire : %w", err)
	}

	args := []string{
		"--action", "create-pr",
		"--base", req.BaseBranch,
		"--title", req.Title,
		"--body-file", tmpPath,
	}
	if req.Draft {
		args = append(args, "--draft")
	}
	if len(req.Reviewers) > 0 {
		args = append(args, "--reviewers", strings.Join(req.Reviewers, ","))
	}
	if len(req.Labels) > 0 {
		args = append(args, "--labels", strings.Join(req.Labels, ","))
	}

	out, err := p.runPythonCommand(args...)
	if err != nil {
		return nil, err
	}
	var res models.CreatePRResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("impossible de décoder le résultat de création PR : %w", err)
	}
	if !res.Success {
		return &res, fmt.Errorf("%s", res.Error)
	}
	return &res, nil
}
