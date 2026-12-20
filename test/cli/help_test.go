package cli_test

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-cli/flags"
	"gitelligence-cli/ui"
	"gitelligence-cli/version"
)

// TestVersionPackage vérifie les constantes et le formatage du package dédié version
func TestVersionPackage(t *testing.T) {
	if version.Number != "1.0.0" {
		t.Errorf("attendu version 1.0.0, obtenu %s", version.Number)
	}
	if version.AppName != "Gitelligence" {
		t.Errorf("attendu AppName Gitelligence, obtenu %s", version.AppName)
	}
	if version.BinaryName != "git-generator" {
		t.Errorf("attendu BinaryName git-generator, obtenu %s", version.BinaryName)
	}
	vStr := version.String()
	if !strings.Contains(vStr, "Gitelligence (git-generator) version 1.0.0") {
		t.Errorf("version.String() inattendu : %s", vStr)
	}
}

// TestFlagsPackage vérifie l'initialisation des pointeurs et des valeurs par défaut dans flags
func TestFlagsPackage(t *testing.T) {
	if flags.Dev == nil || *flags.Dev != false {
		t.Errorf("flags.Dev inattendu : attendu false, obtenu %v", flags.Dev)
	}
	if flags.MockInterface == nil || *flags.MockInterface != false {
		t.Errorf("flags.MockInterface inattendu : attendu false, obtenu %v", flags.MockInterface)
	}
	if flags.MockIA == nil || *flags.MockIA != false {
		t.Errorf("flags.MockIA inattendu : attendu false, obtenu %v", flags.MockIA)
	}
	if flags.DockerLLM == nil || *flags.DockerLLM != false {
		t.Errorf("flags.DockerLLM inattendu : attendu false, obtenu %v", flags.DockerLLM)
	}
	if flags.Repo == nil || *flags.Repo != "." {
		t.Errorf("flags.Repo inattendu : attendu '.', obtenu %v", flags.Repo)
	}
	if flags.AppDir == nil || *flags.AppDir != "" {
		t.Errorf("flags.AppDir inattendu : attendu '', obtenu %v", flags.AppDir)
	}
	if flags.PythonBin == nil || *flags.PythonBin != "" {
		t.Errorf("flags.PythonBin inattendu : attendu '', obtenu %v", flags.PythonBin)
	}
}

// TestGeneralHelpContent vérifie que l'aide contient toutes les informations requises
func TestGeneralHelpContent(t *testing.T) {
	helpText := ui.GetGeneralHelp()
	rawText := ui.StripANSI(helpText)

	// 1. Nom, binaire et version
	requiredHeaders := []string{
		"Gitelligence",
		"git-generator",
		"v" + version.Number,
		"Assistant Git intelligent",
	}
	for _, req := range requiredHeaders {
		if !strings.Contains(rawText, req) {
			t.Errorf("L'aide devrait contenir '%s'", req)
		}
	}

	// 2. Sections obligatoires au format standard Linux
	requiredSections := []string{
		"Utilisation :",
		"Options :",
		"Initialiser l'environnement Python (.venv) :",
		"Variables d'environnement (.env) :",
	}
	for _, sec := range requiredSections {
		if !strings.Contains(rawText, sec) {
			t.Errorf("L'aide devrait contenir la section '%s'", sec)
		}
	}

	// 3. Tutoriel d'environnement Python adapté à l'OS (sans mention trompeuse d'activation manuelle)
	expectedSetupCmd := bridge.SetupEnvCommand()
	if !strings.Contains(rawText, expectedSetupCmd) {
		t.Errorf("L'aide devrait contenir la commande d'environnement '%s'", expectedSetupCmd)
	}
	if strings.Contains(rawText, "source .venv/bin/activate") {
		t.Errorf("L'aide ne devrait pas demander d'activer manuellement le .venv (le CLI le détecte automatiquement)")
	}

	// 4. Drapeaux CLI et valeurs par défaut
	expectedFlags := []struct {
		flag string
		def  string
	}{
		{"--repo", "."},
		{"--app-dir", "auto-détecté"},
		{"--dev", "false"},
		{"--mockInterface", "false"},
		{"--mockIA", "false"},
		{"--docker-llm", "false"},
		{"--python-bin", "auto-détecté"},
		{"--help", ""},
		{"--version", ""},
	}
	for _, f := range expectedFlags {
		if !strings.Contains(rawText, f.flag) {
			t.Errorf("L'aide devrait documenter le drapeau '%s'", f.flag)
		}
		if f.def != "" && !strings.Contains(rawText, f.def) {
			t.Errorf("L'aide devrait documenter la valeur par défaut '%s' pour '%s'", f.def, f.flag)
		}
	}

	// 5. Variables d'environnement et valeurs par défaut
	expectedEnvVars := []struct {
		name string
		def  string
	}{
		{"OLLAMA_BASE_URL", "http://10.22.28.190:11434"},
		{"OLLAMA_MODEL", "gemma4:26b"},
		{"OLLAMA_TIMEOUT_S", "300"},
		{"OLLAMA_NUM_CTX", "32768"},
		{"ENABLE_NOTIFICATIONS", "true"},
		{"PYTHON_BIN", "auto-détecté"},
		{"MOCK_INTERFACE", "false"},
		{"MOCK_AI", "false"},
		{"USE_DOCKER_LLM", "false"},
	}
	for _, ev := range expectedEnvVars {
		if !strings.Contains(rawText, ev.name) {
			t.Errorf("L'aide devrait documenter la variable d'environnement '%s'", ev.name)
		}
		if !strings.Contains(rawText, ev.def) {
			t.Errorf("L'aide devrait documenter la valeur par défaut '%s' pour '%s'", ev.def, ev.name)
		}
	}
}

// TestPrintHelpOutput valide le comportement de PrintHelp et PrintVersion
func TestPrintHelpOutput(t *testing.T) {
	var buf bytes.Buffer
	ui.PrintHelp(&buf)
	if !strings.Contains(buf.String(), "Gitelligence") {
		t.Errorf("PrintHelp devrait afficher l'aide générale")
	}

	buf.Reset()
	ui.PrintVersion(&buf)
	if !strings.Contains(buf.String(), version.Number) {
		t.Errorf("PrintVersion devrait afficher le numéro de version")
	}
}

// TestHelpAndVersionDetection vérifie la détection robuste des drapeaux d'aide et de version
func TestHelpAndVersionDetection(t *testing.T) {
	tests := []struct {
		args     []string
		wantHelp bool
	}{
		{args: []string{}, wantHelp: false},
		{args: []string{"--help"}, wantHelp: true},
		{args: []string{"-h"}, wantHelp: true},
		{args: []string{"-help"}, wantHelp: true},
		{args: []string{"help"}, wantHelp: true},
		{args: []string{"--repo", ".", "--help"}, wantHelp: true},
		{args: []string{"--dev", "-h"}, wantHelp: true},
		{args: []string{"--repo", "."}, wantHelp: false},
		{args: []string{"--dev"}, wantHelp: false},
		{args: []string{"--repo", "help"}, wantHelp: false},
		{args: []string{"--app-dir", "help"}, wantHelp: false},
		{args: []string{"--repo=help"}, wantHelp: false},
		{args: []string{"--app-dir=help"}, wantHelp: false},
		{args: []string{"--repo", "help", "--help"}, wantHelp: true},
	}

	for _, tt := range tests {
		gotHelp := ui.IsHelpRequested(tt.args)
		if gotHelp != tt.wantHelp {
			t.Errorf("IsHelpRequested(%v): gotHelp=%v, want=%v", tt.args, gotHelp, tt.wantHelp)
		}
	}

	// Tests de détection de version
	if !ui.IsVersionRequested([]string{"-v"}) {
		t.Errorf("IsVersionRequested(['-v']) attendu true")
	}
	if !ui.IsVersionRequested([]string{"--version"}) {
		t.Errorf("IsVersionRequested(['--version']) attendu true")
	}
	if ui.IsVersionRequested([]string{"--repo", "."}) {
		t.Errorf("IsVersionRequested sans flag version attendu false")
	}
	if ui.IsVersionRequested([]string{"--repo", "-v"}) {
		t.Errorf("IsVersionRequested avec '--repo -v' attendu false")
	}
}

// TestBinaryHelpEndToEnd exécute le binaire compilé pour s'assurer du code 0 et de la non-activation de la TUI
func TestBinaryHelpEndToEnd(t *testing.T) {
	cliDir, err := filepath.Abs("../../src/cli")
	if err != nil {
		t.Fatalf("impossible de résoudre src/cli : %v", err)
	}

	cases := []struct {
		name       string
		args       []string
		wantExit   int
		shouldFind []string
	}{
		{
			name:       "Global --help",
			args:       []string{"run", ".", "--help"},
			wantExit:   0,
			shouldFind: []string{"Gitelligence", "Utilisation :", "Options :", "setup_python_env.py"},
		},
		{
			name:       "Global -h",
			args:       []string{"run", ".", "-h"},
			wantExit:   0,
			shouldFind: []string{"Gitelligence", "Variables d'environnement (.env) :"},
		},
		{
			name:       "Global help",
			args:       []string{"run", ".", "help"},
			wantExit:   0,
			shouldFind: []string{"Gitelligence", "Options :"},
		},
		{
			name:       "Version --version",
			args:       []string{"run", ".", "--version"},
			wantExit:   0,
			shouldFind: []string{"Gitelligence", version.Number},
		},
		{
			name:       "Version -v",
			args:       []string{"run", ".", "-v"},
			wantExit:   0,
			shouldFind: []string{"Gitelligence", version.Number},
		},
		{
			name:       "Priorité --help sur --version",
			args:       []string{"run", ".", "--version", "--help"},
			wantExit:   0,
			shouldFind: []string{"Utilisation :", "Options :"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("go", tc.args...)
			cmd.Dir = cliDir

			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out

			runErr := cmd.Run()
			exitCode := 0
			if runErr != nil {
				if exitErr, ok := runErr.(*exec.ExitError); ok {
					exitCode = exitErr.ExitCode()
				} else {
					t.Fatalf("échec de l'exécution de la commande : %v", runErr)
				}
			}

			if exitCode != tc.wantExit {
				t.Errorf("code de sortie inattendu : obtenu %d, attendu %d (sortie : %s)", exitCode, tc.wantExit, out.String())
			}

			outClean := ui.StripANSI(out.String())
			for _, exp := range tc.shouldFind {
				if !strings.Contains(outClean, exp) {
					t.Errorf("texte attendu non trouvé '%s' dans la sortie : %s", exp, outClean)
				}
			}
		})
	}

	// Vérifier qu'une option inconnue écrit l'erreur ET l'aide sur stderr (et rien sur stdout) avec code 2
	t.Run("Option inconnue vers stderr", func(t *testing.T) {
		binName := "git-generator-test"
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		binPath := filepath.Join(t.TempDir(), binName)
		buildCmd := exec.Command("go", "build", "-o", binPath, ".")
		buildCmd.Dir = cliDir
		if out, buildErr := buildCmd.CombinedOutput(); buildErr != nil {
			t.Fatalf("échec compilation binaire de test : %v (%s)", buildErr, string(out))
		}

		cmd := exec.Command(binPath, "--option-inconnue-xyz")

		var stdoutBuf, stderrBuf bytes.Buffer
		cmd.Stdout = &stdoutBuf
		cmd.Stderr = &stderrBuf

		runErr := cmd.Run()
		exitErr, ok := runErr.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 2 {
			t.Fatalf("code de sortie attendu 2 pour option inconnue, obtenu %v (stderr : %s)", runErr, stderrBuf.String())
		}
		if stdoutBuf.Len() != 0 {
			t.Errorf("stdout devrait être vide en cas d'option inconnue, obtenu : %s", stdoutBuf.String())
		}
		stderrClean := ui.StripANSI(stderrBuf.String())
		if !strings.Contains(stderrClean, "Utilisation :") {
			t.Errorf("l'aide devrait être affichée sur stderr en cas d'option inconnue, obtenu : %s", stderrClean)
		}
	})
}

// TestDynamicFlagRegistration vérifie que l'ajout d'une option via flag.CommandLine
// est automatiquement répercuté dans l'aide et reconnu par IsHelpRequested sans modification manuelle.
func TestDynamicFlagRegistration(t *testing.T) {
	// Déclaration dynamique d'une option
	_ = flag.String("dyn-test-flag", "valeur123", "Option de test dynamique")

	helpText := ui.GetGeneralHelp()
	rawText := ui.StripANSI(helpText)

	if !strings.Contains(rawText, "--dyn-test-flag") {
		t.Errorf("L'aide devrait contenir le drapeau dynamique '--dyn-test-flag'")
	}
	if !strings.Contains(rawText, "valeur123") {
		t.Errorf("L'aide devrait contenir la valeur par défaut 'valeur123'")
	}
	if !strings.Contains(rawText, "Option de test dynamique") {
		t.Errorf("L'aide devrait contenir la description de l'option dynamique")
	}

	// Vérifie que la détection d'aide dynamique ignore la valeur d'une option dynamique
	if ui.IsHelpRequested([]string{"--dyn-test-flag", "help"}) {
		t.Errorf("IsHelpRequested(['--dyn-test-flag', 'help']) devrait renvoyer false")
	}
	if !ui.IsHelpRequested([]string{"--dyn-test-flag", "help", "--help"}) {
		t.Errorf("IsHelpRequested(['--dyn-test-flag', 'help', '--help']) devrait renvoyer true")
	}
}

// TestEnvVariablesSyncWithEnvExemple vérifie que la liste ui.EnvVariables reste
// strictement synchronisée avec le fichier .env.exemple à la racine du projet.
//
// Contexte et justification :
//   - Le binaire ./git-generator doit rester 100 % autonome et fonctionner même en
//     l'absence de fichier .env ou .env.exemple à proximité lors de l'exécution de --help.
//   - Pour cette raison (et parce que les commentaires multi-lignes de .env.exemple sont
//     trop verbeux pour une aide CLI concise), ui.EnvVariables est déclaré statiquement
//     dans src/cli/ui/help.go avec des descriptions adaptées.
//   - Ce test joue le rôle de garde-fou automatique en CI / go test : si une variable est
//     ajoutée, supprimée ou si sa valeur par défaut change dans .env.exemple sans mise à
//     jour de ui.EnvVariables, ce test échoue immédiatement pour éviter tout décalage.
func TestEnvVariablesSyncWithEnvExemple(t *testing.T) {
	envExemplePath := filepath.Join("..", "..", ".env.exemple")
	data, err := os.ReadFile(envExemplePath)
	if err != nil {
		t.Fatalf("impossible de lire %s : %v", envExemplePath, err)
	}

	// Extraction des paires CLE=VALEUR depuis .env.exemple (en ignorant commentaires et lignes vides)
	envExempleVars := make(map[string]string)
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		envExempleVars[key] = val
	}

	if len(envExempleVars) == 0 {
		t.Fatalf("aucune variable extraite depuis %s", envExemplePath)
	}

	// Indexation des variables documentées dans ui.EnvVariables
	documentedVars := make(map[string]ui.EnvVarInfo, len(ui.EnvVariables))
	for _, ev := range ui.EnvVariables {
		documentedVars[ev.Name] = ev
	}

	// 1. Vérifier que chaque variable de .env.exemple est documentée avec la bonne valeur par défaut
	for key, expectedVal := range envExempleVars {
		doc, ok := documentedVars[key]
		if !ok {
			t.Errorf("la variable %q est définie dans .env.exemple mais absente de ui.EnvVariables (help.go)", key)
			continue
		}
		// Cas particulier : PYTHON_BIN est vide dans .env.exemple et affiché comme "auto-détecté"
		if key == "PYTHON_BIN" && expectedVal == "" {
			expectedVal = "auto-détecté"
		}
		if doc.Default != expectedVal {
			t.Errorf("valeur par défaut désynchronisée pour %q : .env.exemple=%q, ui.EnvVariables=%q", key, expectedVal, doc.Default)
		}
	}

	// 2. Vérifier qu'aucune variable documentée dans ui.EnvVariables n'est absente de .env.exemple
	for _, ev := range ui.EnvVariables {
		if _, ok := envExempleVars[ev.Name]; !ok {
			t.Errorf("la variable %q est documentée dans ui.EnvVariables (help.go) mais n'existe plus dans .env.exemple", ev.Name)
		}
	}
}
