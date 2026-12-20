package cli_test

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitelligence-cli/ui"
)

// TestDevScopeGuard vérifie que seuls les mocks sont protégés par --dev.
// Les options d'utilisation normale (--python-bin, --docker-llm) restent
// accessibles sans --dev : elles exécutent le vrai backend.
func TestDevScopeGuard(t *testing.T) {
	cliDir, err := filepath.Abs("../../src/cli")
	if err != nil {
		t.Fatalf("impossible de résoudre src/cli : %v", err)
	}

	// Cas bloquants : les mocks sans --dev doivent afficher le message dédié.
	blocked := []struct {
		name string
		args []string
	}{
		{"mockIA", []string{"run", ".", "--mockIA"}},
		{"mockInterface", []string{"run", ".", "--mockInterface"}},
	}
	for _, tc := range blocked {
		t.Run("bloque_"+tc.name, func(t *testing.T) {
			cmd := exec.Command("go", tc.args...)
			cmd.Dir = cliDir
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out

			err := cmd.Run()
			exitCode := 0
			if err != nil {
				if exitErr, ok := err.(*exec.ExitError); ok {
					exitCode = exitErr.ExitCode()
				} else {
					t.Fatalf("échec de l'exécution : %v", err)
				}
			}
			if exitCode != 1 {
				t.Errorf("code de sortie attendu 1, obtenu %d (sortie : %s)", exitCode, ui.StripANSI(out.String()))
			}
			if !strings.Contains(ui.StripANSI(out.String()), "Mode Développeur Requis") {
				t.Errorf("message 'Mode Développeur Requis' absent de la sortie : %s", ui.StripANSI(out.String()))
			}
		})
	}

	// Cas autorisés : aucune erreur "Mode Développeur Requis", même si le
	// lancement s'arrête ensuite (environnement Python absent / TUI non TTY).
	allowed := []struct {
		name string
		args []string
	}{
		{"python-bin", []string{"run", ".", "--python-bin", "/tmp/fake-python"}},
		{"docker-llm", []string{"run", ".", "--docker-llm"}},
	}
	for _, tc := range allowed {
		t.Run("autorise_"+tc.name, func(t *testing.T) {
			cmd := exec.Command("go", tc.args...)
			cmd.Dir = cliDir
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out

			done := make(chan error, 1)
			go func() { done <- cmd.Run() }()
			select {
			case <-done:
				// Terminé normalement.
			case <-time.After(5 * time.Second):
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
			}

			clean := ui.StripANSI(out.String())
			if strings.Contains(clean, "Mode Développeur Requis") {
				t.Errorf("%s ne doit pas être protégé par --dev ; sortie : %s", tc.name, clean)
			}
		})
	}
}
