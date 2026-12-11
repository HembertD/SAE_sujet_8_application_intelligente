package cli_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	bridge "sae-git-bridge"
	"sae-git-bridge/models"
)

func TestBridgeAndMockClientRemainingMethods(t *testing.T) {
	tempDir := t.TempDir()
	client := bridge.NewBackendClientWithAppRoot(tempDir, tempDir, true, true, true)
	if !client.IsDockerLLM() {
		t.Errorf("attendu IsDockerLLM() == true")
	}

	if _, err := client.Push(); err != nil {
		t.Errorf("Bridge Push mock échoué : %v", err)
	}
	if _, err := client.SaveConfigWithDockerLLM("http://localhost:11434", "gemma4:26b", 30, true, false, true); err != nil {
		t.Errorf("SaveConfigWithDockerLLM échoué : %v", err)
	}

	// Couvre MockClient.GetConfig / SaveConfig / IsDockerLLM / SaveConfigWithDockerLLM / erreurs
	mock := bridge.NewMockClientWithAppRoot(tempDir, tempDir)
	mock.SimulateDelay = true
	if _, err := mock.PingOllama(); err != nil {
		t.Errorf("PingOllama delay err : %v", err)
	}
	mock.SimulateDelay = false
	if _, err := mock.GetConfig(); err != nil {
		t.Errorf("MockClient.GetConfig err : %v", err)
	}
	if _, err := mock.SaveConfig("http://x", "m", 10, true, false); err != nil {
		t.Errorf("MockClient.SaveConfig err : %v", err)
	}
	if _, err := mock.SaveConfigWithDockerLLM("http://x", "m", 10, false, true, true); err != nil {
		t.Errorf("MockClient.SaveConfigWithDockerLLM err : %v", err)
	}
	if mock.IsDockerLLM() {
		t.Errorf("MockClient.IsDockerLLM attendu false")
	}
	if _, err := mock.ApplyCommit("feat: ok"); err != nil {
		t.Errorf("MockClient.ApplyCommit err : %v", err)
	}
	mock.CustomError = errors.New("erreur simulée")
	if _, err := mock.GetRepoStatus(); err == nil {
		t.Errorf("GetRepoStatus avec CustomError devrait échouer")
	}
	if _, err := mock.StageAll(); err == nil {
		t.Errorf("StageAll avec CustomError devrait échouer")
	}
	if _, err := mock.ApplyCommit("x"); err == nil {
		t.Errorf("ApplyCommit avec CustomError devrait échouer")
	}
	if _, err := mock.Push(); err == nil {
		t.Errorf("Push avec CustomError devrait échouer")
	}
	if _, err := mock.GetReleaseNotes("a", "b"); err == nil {
		t.Errorf("GetReleaseNotes avec CustomError devrait échouer")
	}
	if _, err := mock.GetRecentCommits(1); err == nil {
		t.Errorf("GetRecentCommits avec CustomError devrait échouer")
	}
	if _, err := mock.PingOllama(); err == nil {
		t.Errorf("PingOllama avec CustomError devrait échouer")
	}
	mock.CustomError = nil
	if resp, err := mock.GetRecentCommits(2); err != nil || len(resp.Commits) != 2 {
		t.Errorf("GetRecentCommits(2) inattendu : %+v, %v", resp, err)
	}
	if resp, err := mock.GetReleaseNotes("v0.1.0", "v0.2.0"); err != nil || !strings.Contains(resp.Markdown, "v0.1.0") {
		t.Errorf("GetReleaseNotes inattendu : %+v, %v", resp, err)
	}
}

func TestEnvHelpersFindEnvPathAndReadMockAI(t *testing.T) {
	tempDir := t.TempDir()
	envPath := filepath.Join(tempDir, ".env")
	if err := os.WriteFile(envPath, []byte("MOCK_AI=true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOCK_AI", "")
	if !bridge.ReadMockAISettingFromEnv(tempDir) {
		t.Errorf("attendu MOCK_AI=true depuis .env")
	}
	t.Setenv("MOCK_AI", "false")
	if bridge.ReadMockAISettingFromEnv(tempDir) {
		t.Errorf("attendu surcharge MOCK_AI=false depuis env")
	}
	_ = bridge.FindEnvPath(tempDir)
}

func TestPythonClientDockerComposeWithFakeDocker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("script shell POSIX pour faux binaire docker")
	}

	appRoot := t.TempDir()
	pyClient := bridge.NewPythonClientWithAppRoot(appRoot, appRoot)

	// 1. Sans docker-compose.yml -> Docker Compose est simplement non configuré
	stMissing, err := pyClient.DockerOllamaStatus()
	if err != nil || stMissing == nil || !stMissing.Success || stMissing.State != "not_configured" {
		t.Errorf("attendu état not_configured sans docker-compose.yml, obtenu %+v (%v)", stMissing, err)
	}
	if _, errStart := pyClient.StartDockerOllama(); errStart == nil {
		t.Errorf("StartDockerOllama sans compose devrait échouer")
	}

	// 2. Avec docker-compose.yml et faux binaire `docker` dans PATH
	if err := os.WriteFile(filepath.Join(appRoot, "docker-compose.yml"), []byte("services:\n  ollama:\n"), 0644); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	dockerScript := filepath.Join(binDir, "docker")
	script := `#!/bin/sh
if [ "$1" = "compose" ] && [ "$4" = "ps" ]; then
  if [ "$FAKE_DOCKER_PS_FAIL" = "1" ]; then
    echo "daemon down" >&2
    exit 1
  fi
  echo "$FAKE_DOCKER_CID"
  exit 0
fi
if [ "$FAKE_DOCKER_CMD_FAIL" = "1" ]; then
  echo "compose error" >&2
  exit 1
fi
echo "ok"
exit 0
`
	if err := os.WriteFile(dockerScript, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Conteneur en cours
	t.Setenv("FAKE_DOCKER_CID", "abc123container")
	stRun, _ := pyClient.DockerOllamaStatus()
	if !stRun.Success || !stRun.Running || stRun.ContainerID != "abc123container" {
		t.Errorf("status running inattendu : %+v", stRun)
	}

	// Conteneur arrêté
	t.Setenv("FAKE_DOCKER_CID", "")
	stStop, _ := pyClient.DockerOllamaStatus()
	if !stStop.Success || stStop.Running {
		t.Errorf("status stopped inattendu : %+v", stStop)
	}

	// Erreur ps
	t.Setenv("FAKE_DOCKER_PS_FAIL", "1")
	stErr, _ := pyClient.DockerOllamaStatus()
	if stErr.Success {
		t.Errorf("attendu Success=false sur ps fail")
	}

	// Start / Stop succès et échec
	resUp, errUp := pyClient.StartDockerOllama()
	if errUp != nil || !resUp.Success {
		t.Errorf("StartDockerOllama err : %v (%+v)", errUp, resUp)
	}
	resDown, errDown := pyClient.StopDockerOllama()
	if errDown != nil || !resDown.Success {
		t.Errorf("StopDockerOllama err : %v (%+v)", errDown, resDown)
	}
	t.Setenv("FAKE_DOCKER_CMD_FAIL", "1")
	if resFail, errFail := pyClient.StopDockerOllama(); errFail == nil || resFail.Success {
		t.Errorf("StopDockerOllama fail attendu, obtenu %+v (%v)", resFail, errFail)
	}
}

func TestPythonClientGetConfigSaveConfigAndPush(t *testing.T) {
	t.Setenv("PYTHON_BIN", os.Getenv("PYTHON_BIN"))
	t.Setenv("USE_DOCKER_LLM", os.Getenv("USE_DOCKER_LLM"))
	t.Setenv("MOCK_INTERFACE", os.Getenv("MOCK_INTERFACE"))
	t.Setenv("MOCK_AI", os.Getenv("MOCK_AI"))

	appRoot := t.TempDir()
	fakePy := filepath.Join(appRoot, "fake_py")
	if runtime.GOOS == "windows" {
		fakePy += ".exe"
	}
	writeFakePython(t, fakePy, `{"success": true, "message": "ok"}`, 0)
	if err := bridge.WritePythonBinSetting(appRoot, fakePy); err != nil {
		t.Fatal(err)
	}

	pyClient := bridge.NewPythonClientWithAppRoot(appRoot, appRoot)
	if _, err := pyClient.GetConfig(); err != nil {
		t.Errorf("GetConfig err : %v", err)
	}
	if res, err := pyClient.SaveConfig("http://localhost:11434", "gemma4:26b", 30, false, true); err != nil || !res.Success {
		t.Errorf("SaveConfig err : %v (%+v)", err, res)
	}
	if res, err := pyClient.SaveConfigWithDockerLLM("http://localhost:11434", "gemma4:26b", 30, false, true, true); err != nil || !res.Success {
		t.Errorf("SaveConfigWithDockerLLM err : %v (%+v)", err, res)
	}
	if res, err := pyClient.Push(); err != nil || !res.Success {
		t.Errorf("Push err : %v (%+v)", err, res)
	}

	// Scénarios d'erreur PythonClient (JSON invalide, success=false, exit 1)
	for _, tc := range []struct {
		name     string
		stdout   string
		exitCode int
	}{
		{"invalid_json", "not-json", 0},
		{"action_failed", `{"success": false, "error": "erreur métier simulée"}`, 0},
		{"exit_nonzero", "crash stderr", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subRoot := t.TempDir()
			subFakePy := filepath.Join(subRoot, "fake_py")
			if runtime.GOOS == "windows" {
				subFakePy += ".exe"
			}
			writeFakePython(t, subFakePy, tc.stdout, tc.exitCode)
			if err := bridge.WritePythonBinSetting(subRoot, subFakePy); err != nil {
				t.Fatal(err)
			}
			subClient := bridge.NewPythonClientWithAppRoot(subRoot, subRoot)
			if _, err := subClient.GetRepoStatus(); tc.exitCode != 0 && err == nil {
				t.Errorf("GetRepoStatus devrait échouer sur exit 1")
			}
			if _, err := subClient.GetDiff(); err == nil {
				t.Errorf("GetDiff devrait échouer (%s)", tc.name)
			}
			if res, err := subClient.StageAll(); tc.name == "action_failed" {
				if err != nil || res.Success {
					t.Errorf("StageAll action_failed attendu !Success sans erreur, obtenu %+v (%v)", res, err)
				}
			} else if err == nil {
				t.Errorf("StageAll devrait échouer (%s)", tc.name)
			}
			if _, err := subClient.GenerateCommit("fb"); err == nil {
				t.Errorf("GenerateCommit devrait échouer (%s)", tc.name)
			}
			if res, err := subClient.ApplyCommit("msg"); tc.name == "action_failed" {
				if err != nil || res.Success {
					t.Errorf("ApplyCommit action_failed attendu !Success sans erreur, obtenu %+v (%v)", res, err)
				}
			} else if err == nil {
				t.Errorf("ApplyCommit devrait échouer (%s)", tc.name)
			}
			if res, err := subClient.Push(); tc.name == "action_failed" {
				if err != nil || res.Success {
					t.Errorf("Push action_failed attendu !Success sans erreur, obtenu %+v (%v)", res, err)
				}
			} else if err == nil {
				t.Errorf("Push devrait échouer (%s)", tc.name)
			}
			if _, err := subClient.GetReleaseNotes("v1", "v2"); err == nil {
				t.Errorf("GetReleaseNotes devrait échouer (%s)", tc.name)
			}
			if _, err := subClient.GetRecentCommits(5); err == nil {
				t.Errorf("GetRecentCommits devrait échouer (%s)", tc.name)
			}
			if _, err := subClient.PingOllama(); tc.name != "action_failed" && err == nil {
				t.Errorf("PingOllama devrait échouer (%s)", tc.name)
			}
		})
	}
}

func TestBridgeClientWrappersSaveMarkdownAndPythonProbes(t *testing.T) {
	t.Setenv("PYTHON_BIN", "")
	t.Setenv("USE_DOCKER_LLM", "")
	t.Setenv("MOCK_INTERFACE", "")
	t.Setenv("MOCKAGE_INTERFACE", "")
	t.Setenv("MOCK_AI", "")

	// 1. BridgeClient mode mock : couverture complète des méthodes délégataires
	gitRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(gitRoot, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	nestedRepo := filepath.Join(gitRoot, "sub", "pkg")
	if err := os.MkdirAll(nestedRepo, 0755); err != nil {
		t.Fatal(err)
	}

	mockBridge := bridge.NewBackendClientWithAppRoot(nestedRepo, "", true, true, false)
	if _, err := mockBridge.GetRepoStatus(); err != nil {
		t.Errorf("Bridge GetRepoStatus err : %v", err)
	}
	if _, err := mockBridge.GetDiff(); err != nil {
		t.Errorf("Bridge GetDiff err : %v", err)
	}
	if _, err := mockBridge.StageAll(); err != nil {
		t.Errorf("Bridge StageAll err : %v", err)
	}
	if _, err := mockBridge.GenerateCommit("type: feat"); err != nil {
		t.Errorf("Bridge GenerateCommit err : %v", err)
	}
	if _, err := mockBridge.ApplyCommit("feat: ok"); err != nil {
		t.Errorf("Bridge ApplyCommit err : %v", err)
	}
	if _, err := mockBridge.Push(); err != nil {
		t.Errorf("Bridge Push err : %v", err)
	}
	if _, err := mockBridge.GetReleaseNotes("v1", "v2"); err != nil {
		t.Errorf("Bridge GetReleaseNotes err : %v", err)
	}
	if _, err := mockBridge.GetRecentCommits(0); err != nil {
		t.Errorf("Bridge GetRecentCommits err : %v", err)
	}
	if _, err := mockBridge.PingOllama(); err != nil {
		t.Errorf("Bridge PingOllama err : %v", err)
	}
	if cfg, err := mockBridge.GetConfig(); err != nil || !cfg.MockInterface || !cfg.MockAI {
		t.Errorf("Bridge GetConfig inattendu : %+v (%v)", cfg, err)
	}
	if err := mockBridge.SaveMarkdownFile("release-notes/mock.md", "# Mock RN"); err != nil {
		t.Errorf("Bridge SaveMarkdownFile err : %v", err)
	}
	if _, err := mockBridge.SaveConfig("http://localhost:11434", "gemma4:26b", 45, true, true); err != nil {
		t.Errorf("Bridge SaveConfig err : %v", err)
	}

	// 2. BridgeClient mode réel + PythonClient.SaveMarkdownFile + FindGitRoot hors dépôt
	appRoot := t.TempDir()
	fakePy := filepath.Join(appRoot, "fake_py_ok")
	if runtime.GOOS == "windows" {
		fakePy += ".exe"
	}
	writeFakePython(t, fakePy, `{"is_git_repo": true, "branch": "main", "success": true, "message": "ok"}`, 0)
	_ = os.WriteFile(filepath.Join(nestedRepo, ".env"), []byte("MOCK_INTERFACE=false\nPYTHON_BIN="+fakePy+"\n"), 0644)

	realBridge := bridge.NewBackendClientWithAppRoot(nestedRepo, nestedRepo, false, false, false)
	if _, err := realBridge.GetRepoStatus(); err != nil {
		t.Errorf("Real Bridge GetRepoStatus err : %v", err)
	}
	if _, err := realBridge.SaveConfigWithDockerLLM("http://localhost:11434", "gemma4:26b", 30, false, false, false); err != nil {
		t.Errorf("Real Bridge SaveConfigWithDockerLLM err : %v", err)
	}
	if err := realBridge.SaveMarkdownFile("release-notes/real.md", "# Real RN"); err != nil {
		t.Errorf("Real Bridge SaveMarkdownFile err : %v", err)
	}
	if _, err := os.Stat(filepath.Join(gitRoot, "release-notes", "real.md")); err != nil {
		t.Errorf("Fichier markdown non créé à la racine Git : %v", err)
	}

	outsideGit := t.TempDir()
	if gotRoot := bridge.FindGitRoot(outsideGit); gotRoot != outsideGit {
		t.Errorf("FindGitRoot hors dépôt = %q, attendu %q", gotRoot, outsideGit)
	}

	// 3. PythonClient : GenerateCommit success=false sans message d'erreur (fallback timeout)
	pyTimeoutRoot := t.TempDir()
	fakePyTimeout := filepath.Join(pyTimeoutRoot, "fake_py_timeout")
	if runtime.GOOS == "windows" {
		fakePyTimeout += ".exe"
	}
	writeFakePython(t, fakePyTimeout, `{"success": false}`, 0)
	_ = bridge.WritePythonBinSetting(pyTimeoutRoot, fakePyTimeout)
	pyTimeout := bridge.NewPythonClientWithAppRoot(pyTimeoutRoot, pyTimeoutRoot)
	if _, err := pyTimeout.GenerateCommit(""); err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Errorf("attendu fallback timeout, obtenu : %v", err)
	}

	// 4. VerifyPythonCandidate / CheckPythonEnvironment / ReadMockSettingFromEnv / FindAppRoot
	if _, err := bridge.VerifyPythonCandidate(appRoot, filepath.Join(appRoot, "absent"), false); err == nil {
		t.Errorf("VerifyPythonCandidate sur binaire absent devrait échouer")
	}
	if _, err := bridge.VerifyPythonCandidate(appRoot, "", true); err == nil {
		t.Errorf("VerifyPythonCandidate auto sans .venv devrait échouer")
	}
	probeDir := t.TempDir()
	venvDir := filepath.Join(probeDir, ".venv", "bin")
	probePy := filepath.Join(venvDir, "python")
	if runtime.GOOS == "windows" {
		venvDir = filepath.Join(probeDir, ".venv", "Scripts")
		probePy = filepath.Join(venvDir, "python.exe")
	}
	if err := os.MkdirAll(venvDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFakePython(t, probePy, `{"executable":"/venv/python","version":"3.14","missing_deps":[],"app_load_error":"","success":true}`, 0)
	t.Setenv("PYTHON_BIN", "")
	if err := bridge.CheckPythonEnvironment(probeDir); err != nil {
		t.Errorf("CheckPythonEnvironment .venv valide échoué : %v", err)
	}
	if rep, err := bridge.VerifyPythonCandidate(probeDir, "", true); err != nil || !rep.Success {
		t.Errorf("VerifyPythonCandidate auto .venv valide échoué : %+v (%v)", rep, err)
	}

	// CheckPythonEnvironment avec app_load_error et dépendances manquantes
	probeErrPy := filepath.Join(probeDir, "err_py")
	if runtime.GOOS == "windows" {
		probeErrPy += ".exe"
	}
	writeFakePython(t, probeErrPy, `{"executable":"/p","version":"3.14","missing_deps":[],"app_load_error":"boom","success":false}`, 0)
	_ = bridge.WritePythonBinSetting(probeDir, probeErrPy)
	if err := bridge.CheckPythonEnvironment(probeDir); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("CheckPythonEnvironment app_load_error attendu, obtenu : %v", err)
	}
	probeDepsPy := filepath.Join(probeDir, "err_deps_py")
	if runtime.GOOS == "windows" {
		probeDepsPy += ".exe"
	}
	writeFakePython(t, probeDepsPy, `{"executable":"/p","version":"3.14","missing_deps":["yaml"],"app_load_error":"","success":false}`, 0)
	_ = bridge.WritePythonBinSetting(probeDir, probeDepsPy)
	if err := bridge.CheckPythonEnvironment(probeDir); err == nil || !strings.Contains(err.Error(), "yaml") {
		t.Errorf("CheckPythonEnvironment missing_deps attendu, obtenu : %v", err)
	}

	// ReadMockSettingFromEnv (.env + MOCKAGE_INTERFACE) et FindAppRoot (SMART_COMMIT_APP_ROOT + src/cli)
	mockEnvDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(mockEnvDir, ".env"), []byte("# commentaire\nMOCK_INTERFACE=true\n"), 0644)
	if !bridge.ReadMockSettingFromEnv(mockEnvDir) {
		t.Errorf("ReadMockSettingFromEnv .env attendu true")
	}
	t.Setenv("MOCKAGE_INTERFACE", "oui")
	if !bridge.ReadMockSettingFromEnv(mockEnvDir) {
		t.Errorf("ReadMockSettingFromEnv MOCKAGE_INTERFACE attendu true")
	}
	t.Setenv("SMART_COMMIT_APP_ROOT", appRoot)
	if got := bridge.FindAppRoot(filepath.Join(appRoot, "src"), filepath.Join(appRoot, "cli")); got != appRoot {
		t.Errorf("FindAppRoot = %q, attendu %q", got, appRoot)
	}
}

func TestBridgeEnvMockAndPythonEdgeCases(t *testing.T) {
	t.Setenv("GITELLIGENCE_APP_ROOT", "")
	t.Setenv("SMART_COMMIT_APP_ROOT", "")
	t.Setenv("PYTHON_BIN", "")
	t.Setenv("PYTHONPATH", "/tmp/existing_pp")
	t.Setenv("MOCK_AI", "")
	t.Setenv("MOCK_INTERFACE", "")
	t.Setenv("ENABLE_NOTIFICATIONS", "")

	// 1. FindAppRoot / FindAppEnvPath / LoadConfigFromEnv / Read* sans .env puis avec .env
	if envPath := bridge.FindAppEnvPath(""); envPath == "" {
		t.Errorf("FindAppEnvPath vide inattendu")
	}
	emptyDir := t.TempDir()
	_ = bridge.ReadMockSettingFromEnv(emptyDir)
	_ = bridge.ReadMockAISettingFromEnv(emptyDir)
	if !bridge.ReadEnableNotificationsFromEnv(emptyDir) {
		t.Errorf("ReadEnableNotificationsFromEnv par défaut attendu true")
	}
	cfgDefault := bridge.LoadConfigFromEnv(emptyDir, false)
	if cfgDefault.TimeoutS <= 0 {
		t.Errorf("LoadConfigFromEnv timeout défaut invalide")
	}
	_ = os.WriteFile(filepath.Join(emptyDir, ".env"), []byte("# cmt\nOLLAMA_TIMEOUT_S=notanumber\nENABLE_NOTIFICATIONS=false\nPYTHON_BIN=/bin/true\n"), 0644)
	if bridge.ReadEnableNotificationsFromEnv(emptyDir) {
		t.Errorf("ReadEnableNotificationsFromEnv=false attendu")
	}
	_ = bridge.WriteNotificationsSetting(emptyDir, true)
	_ = bridge.WritePythonBinSetting(emptyDir, "/bin/sh")
	_ = bridge.WritePythonBinSetting(emptyDir, "")
	_ = bridge.LoadConfigFromEnv(emptyDir, true)

	// Erreurs d'écriture quand .env est un dossier existant
	dirErrEnv := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirErrEnv, ".env"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = bridge.WriteNotificationsSetting(dirErrEnv, true)
	_ = bridge.WritePythonBinSetting(dirErrEnv, "/bin/sh")

	bErr := bridge.NewBackendClientWithAppRoot(dirErrEnv, dirErrEnv, true, true, false)
	if _, err := bErr.SaveConfigWithDockerLLM("http://x", "m", 10, true, false); err == nil {
		t.Errorf("Bridge SaveConfigWithDockerLLM sur .env dossier devrait échouer")
	}
	mErr := bridge.NewMockClientWithAppRoot(dirErrEnv, "")
	if _, err := mErr.SaveConfig("http://x", "m", 10, true); err == nil {
		t.Errorf("Mock SaveConfig sur .env dossier devrait échouer")
	}
	if _, err := mErr.SaveConfigWithDockerLLM("http://x", "m", 10, true, false); err == nil {
		t.Errorf("Mock SaveConfigWithDockerLLM sur .env dossier devrait échouer")
	}
	pErr := bridge.NewPythonClientWithAppRoot(dirErrEnv, dirErrEnv)
	if _, err := pErr.SaveConfig("http://x", "m", 10, false); err == nil {
		t.Errorf("Python SaveConfig sur .env dossier devrait échouer")
	}
	if _, err := pErr.SaveConfigWithDockerLLM("http://x", "m", 10, false, false); err == nil {
		t.Errorf("Python SaveConfigWithDockerLLM sur .env dossier devrait échouer")
	}

	// 2. MockClient surcharges + GenerateCommit selon feedback
	mOver := bridge.NewMockClientWithAppRoot(emptyDir, "")
	mOver.SimulateDelay = false
	mOver.CustomRepoStatus = &models.RepoStatus{IsGitRepo: true, Branch: "custom"}
	mOver.CustomReleaseNotes = &models.ReleaseNotesResponse{Success: true, Markdown: "# Custom"}
	mOver.CustomCommits = &models.CommitsResponse{Success: true, Commits: []models.CommitItem{{Sha: "1"}}}
	mOver.CustomPing = &models.PingResponse{Success: true, Reachable: true, LatencyMs: 5}
	if st, err := mOver.GetRepoStatus(); err != nil || st.Branch != "custom" {
		t.Errorf("CustomRepoStatus non pris en compte : %+v (%v)", st, err)
	}
	if rn, err := mOver.GetReleaseNotes("", ""); err != nil || rn.Markdown != "# Custom" {
		t.Errorf("CustomReleaseNotes non pris en compte : %+v (%v)", rn, err)
	}
	if cs, err := mOver.GetRecentCommits(0); err != nil || len(cs.Commits) != 1 {
		t.Errorf("CustomCommits non pris en compte : %+v (%v)", cs, err)
	}
	if pg, err := mOver.PingOllama(); err != nil || pg.LatencyMs != 5 {
		t.Errorf("CustomPing non pris en compte : %+v (%v)", pg, err)
	}
	for _, fb := range []string{"", "type: fix", "type: docs", "type: chore"} {
		if prop, err := mOver.GenerateCommit(fb); err != nil || !prop.Success {
			t.Errorf("Mock GenerateCommit(%q) err : %v", fb, err)
		}
	}

	// 3. NewPythonClient & NewBackendClientWithAppRoot sur chemin non-testDir
	_ = bridge.NewPythonClient("/nonexistent-gitelligence-repo")
	_ = bridge.NewBackendClientWithAppRoot("/nonexistent-gitelligence-repo", "", false, false)

	// 4. VerifyPythonCandidate avec activate valide + runPythonProbe erreur exit / JSON invalide
	candDir := t.TempDir()
	actPath := filepath.Join(candDir, "activate")
	if err := os.WriteFile(actPath, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}
	compPy := filepath.Join(candDir, "python")
	if runtime.GOOS == "windows" {
		compPy += ".exe"
	}
	writeFakePython(t, compPy, `{"executable":"/p","version":"3.14","missing_deps":[],"app_load_error":"","success":true}`, 0)
	if rep, err := bridge.VerifyPythonCandidate(candDir, actPath, false); err != nil || !rep.Success {
		t.Errorf("VerifyPythonCandidate activate valide échoué : %+v (%v)", rep, err)
	}
	badExitPy := filepath.Join(candDir, "bad_exit")
	if runtime.GOOS == "windows" {
		badExitPy += ".exe"
	}
	writeFakePython(t, badExitPy, "boom", 1)
	if _, err := bridge.VerifyPythonCandidate(candDir, badExitPy, false); err == nil {
		t.Errorf("VerifyPythonCandidate exit 1 attendu en erreur")
	}
	badJsonPy := filepath.Join(candDir, "bad_json")
	if runtime.GOOS == "windows" {
		badJsonPy += ".exe"
	}
	writeFakePython(t, badJsonPy, "not-json", 0)
	if _, err := bridge.VerifyPythonCandidate(candDir, badJsonPy, false); err == nil {
		t.Errorf("VerifyPythonCandidate json invalide attendu en erreur")
	}

	// 5. runPythonCommand avec appRoot sans src/ (fallback candidats ./src / repo/src) et writeFileInRepo bloqué par un fichier
	noSrcApp := t.TempDir()
	repoWithSrc := t.TempDir()
	_ = os.MkdirAll(filepath.Join(repoWithSrc, "src"), 0755)
	_ = os.WriteFile(filepath.Join(repoWithSrc, "blocker"), []byte("x"), 0644)
	okPy := filepath.Join(noSrcApp, "ok_py")
	if runtime.GOOS == "windows" {
		okPy += ".exe"
	}
	writeFakePython(t, okPy, `{"is_git_repo": true, "branch": "main"}`, 0)
	_ = bridge.WritePythonBinSetting(noSrcApp, okPy)
	_ = bridge.WritePythonBinSetting(repoWithSrc, okPy)
	pyCand := bridge.NewPythonClientWithAppRoot(repoWithSrc, noSrcApp)
	if _, err := pyCand.GetRepoStatus(); err != nil {
		t.Errorf("PythonClient GetRepoStatus sans src dans appRoot : %v", err)
	}
	if err := pyCand.SaveMarkdownFile("blocker/note.md", "# x"); err == nil {
		t.Errorf("SaveMarkdownFile sous fichier bloquant devrait échouer")
	}

	// 6. DockerOllamaStatus avec exit non-nul sans stderr (detail = err.Error())
	if runtime.GOOS != "windows" {
		binDir := t.TempDir()
		_ = os.WriteFile(filepath.Join(binDir, "docker"), []byte("#!/bin/sh\nexit 1\n"), 0755)
		_ = os.WriteFile(filepath.Join(noSrcApp, "docker-compose.yml"), []byte("services:\n  ollama:\n"), 0644)
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		st, _ := pyCand.DockerOllamaStatus()
		if st == nil || st.Success {
			t.Errorf("DockerOllamaStatus exit 1 sans stderr attendu !Success")
		}
	}

	// 7. MockClient.GenerateCommit avec CustomError et CustomCommitProposal + WriteEnvFileWithDockerLLM préservation + src/cli normalisé
	mOver.CustomError = errors.New("gen fail")
	if _, err := mOver.GenerateCommit("fb"); err == nil {
		t.Errorf("Mock GenerateCommit avec CustomError attendu en erreur")
	}
	mOver.CustomError = nil
	mOver.CustomCommitProposal = &models.CommitProposal{Success: true, Type: "perf", Subject: "custom"}
	if prop, err := mOver.GenerateCommit(""); err != nil || prop.Type != "perf" {
		t.Errorf("Mock CustomCommitProposal non pris en compte : %+v (%v)", prop, err)
	}

	envRoot := t.TempDir()
	_ = os.WriteFile(filepath.Join(envRoot, ".env"), []byte(strings.Join([]string{
		"# header",
		"OLLAMA_BASE_URL=http://custom:11434",
		"OLLAMA_MODEL=llama3",
		"OLLAMA_TIMEOUT_S=90",
		"MOCK_INTERFACE=true",
		"MOCK_AI=true",
		"USE_DOCKER_LLM=true",
		"ENABLE_NOTIFICATIONS=false",
		"PYTHON_BIN=/bin/true",
		"OLLAMA_NUM_CTX=4096",
	}, "\n")+"\n"), 0644)
	t.Setenv("USE_DOCKER_LLM", "")
	cfgFull := bridge.LoadConfigFromEnv(envRoot, false)
	if cfgFull.TimeoutS != 90 || !cfgFull.DockerLLM || !cfgFull.MockInterface || cfgFull.EnableNotifications {
		t.Errorf("LoadConfigFromEnv inattendu : %+v", cfgFull)
	}
	if err := bridge.WriteEnvFileWithDockerLLM(filepath.Join(envRoot, "src", "cli", ".env"), "http://custom:11434", "llama3", 90, false, false); err != nil {
		t.Errorf("WriteEnvFileWithDockerLLM src/cli err : %v", err)
	}
	if _, err := bridge.VerifyPythonCandidate(candDir, compPy, false); err != nil {
		t.Errorf("VerifyPythonCandidate direct python err : %v", err)
	}
	if got := bridge.FindGitRoot("/"); got != "/" {
		t.Errorf("FindGitRoot('/') = %q", got)
	}
	t.Setenv("GITELLIGENCE_APP_ROOT", envRoot)
	_ = bridge.WritePythonBinSetting(envRoot, compPy)
	if err := bridge.CheckPythonEnvironment(""); err != nil {
		t.Errorf("CheckPythonEnvironment('') err : %v", err)
	}
}
