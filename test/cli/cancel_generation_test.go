package cli_test

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gitelligence-bridge"
	"gitelligence-bridge/models"
)

// cancelTimeout borne l'attente du retour d'une génération annulée : bien en
// dessous de la durée d'une génération simulée (>= 1,2 s) et du blocage du
// faux interpréteur (60 s), pour prouver que l'annulation coupe court.
const cancelTimeout = 5 * time.Second

// assertCanceled vérifie qu'une erreur est bien une annulation volontaire,
// reconnaissable à la fois par ErrGenerationCanceled et context.Canceled.
func assertCanceled(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, bridge.ErrGenerationCanceled) {
		t.Fatalf("attendu ErrGenerationCanceled, obtenu : %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ErrGenerationCanceled doit envelopper context.Canceled : %v", err)
	}
}

// runAndCancel lance generate dans un goroutine, attend le premier événement
// de progression (la génération est alors réellement en cours), l'annule et
// renvoie l'erreur obtenue ainsi que la durée totale.
func runAndCancel(t *testing.T, client interface{ CancelGeneration() bool }, generate func(onProgress func(models.GenerationProgress)) error) (error, time.Duration) {
	t.Helper()
	started := make(chan struct{}, 1)
	onProgress := func(models.GenerationProgress) {
		select {
		case started <- struct{}{}:
		default:
		}
	}

	start := time.Now()
	result := make(chan error, 1)
	go func() { result <- generate(onProgress) }()

	select {
	case <-started:
	case err := <-result:
		t.Fatalf("la génération s'est terminée avant l'annulation : %v", err)
	case <-time.After(cancelTimeout):
		t.Fatal("aucun événement de progression reçu")
	}

	if !client.CancelGeneration() {
		t.Fatal("CancelGeneration doit renvoyer true pendant une génération")
	}

	select {
	case err := <-result:
		return err, time.Since(start)
	case <-time.After(cancelTimeout):
		t.Fatal("la génération n'a pas rendu la main après CancelGeneration")
		return nil, 0
	}
}

func TestMockCancelGenerationInterruptsEveryGeneration(t *testing.T) {
	mock := bridge.NewMockClient(t.TempDir())
	conflicts, err := mock.ListConflicts()
	if err != nil {
		t.Fatal(err)
	}
	conflictPath := ""
	for _, f := range conflicts.Conflicts {
		if f.ResolutionSupported {
			conflictPath = f.Path
			break
		}
	}
	if conflictPath == "" {
		t.Fatal("aucun conflit simulé résolvable")
	}

	cases := map[string]func(func(models.GenerationProgress)) error{
		"commit": func(p func(models.GenerationProgress)) error {
			res, err := mock.GenerateCommitWithProgress("", p)
			if res != nil {
				t.Errorf("aucune proposition attendue après annulation, obtenu %+v", res)
			}
			return err
		},
		"release-notes": func(p func(models.GenerationProgress)) error {
			_, err := mock.GetReleaseNotesWithProgress("v1.0.0", "v1.1.0", p)
			return err
		},
		"conflit": func(p func(models.GenerationProgress)) error {
			_, err := mock.ResolveConflictWithProgress(conflictPath, p)
			return err
		},
	}
	for name, generate := range cases {
		t.Run(name, func(t *testing.T) {
			err, elapsed := runAndCancel(t, mock, generate)
			assertCanceled(t, err)
			// Une génération simulée complète dure au moins 1,2 s.
			if elapsed > time.Second {
				t.Errorf("annulation trop lente : %v", elapsed)
			}
		})
	}

	// Le conflit n'a pas été consommé par la résolution annulée.
	after, _ := mock.ListConflicts()
	if len(after.Conflicts) != len(conflicts.Conflicts) {
		t.Errorf("l'annulation ne doit rien modifier : %d conflits avant, %d après", len(conflicts.Conflicts), len(after.Conflicts))
	}
}

func TestCancelGenerationWithoutGenerationReturnsFalse(t *testing.T) {
	mock := bridge.NewMockClient(t.TempDir())
	if mock.CancelGeneration() {
		t.Error("rien à annuler : CancelGeneration doit renvoyer false")
	}

	// Une génération terminée ne laisse rien à annuler, et la suivante
	// fonctionne normalement.
	mock.SimulateDelay = false
	if _, err := mock.GenerateCommit(""); err != nil {
		t.Fatalf("GenerateCommit : %v", err)
	}
	if mock.CancelGeneration() {
		t.Error("génération terminée : CancelGeneration doit renvoyer false")
	}
	if _, err := mock.GenerateCommit(""); err != nil {
		t.Fatalf("une génération après annulation doit fonctionner : %v", err)
	}
}

func TestBridgeClientCancelGenerationDelegates(t *testing.T) {
	t.Setenv("MOCK_AI", "true")
	dir := t.TempDir()
	client := bridge.NewBackendClientWithAppRoot(dir, dir, true, true)
	if client.CancelGeneration() {
		t.Error("rien à annuler : CancelGeneration doit renvoyer false")
	}
	err, _ := runAndCancel(t, client, func(p func(models.GenerationProgress)) error {
		_, err := client.GenerateCommitWithProgress("", p)
		return err
	})
	assertCanceled(t, err)
}

// newHangingPythonClient crée un PythonClient dont l'interpréteur affiche
// stdout puis bloque, comme Python en attente de la réponse d'Ollama.
func newHangingPythonClient(t *testing.T, stdout string) *bridge.PythonClient {
	t.Helper()
	t.Setenv("PYTHON_BIN", "")
	appRoot := t.TempDir()
	fakePy := filepath.Join(appRoot, "fake_py_hang")
	if runtime.GOOS == "windows" {
		fakePy += ".exe"
	}
	writeFakePython(t, fakePy, stdout, fakePythonHang)
	if err := bridge.WritePythonBinSetting(appRoot, fakePy); err != nil {
		t.Fatal(err)
	}
	return bridge.NewPythonClientWithAppRoot(appRoot, appRoot)
}

func TestPythonCancelGenerationKillsStreamingProcess(t *testing.T) {
	progress := `{"event":"progress","phase":"thinking","model":"gemma4:26b"}`
	py := newHangingPythonClient(t, progress)

	cases := map[string]func(func(models.GenerationProgress)) error{
		"commit": func(p func(models.GenerationProgress)) error {
			_, err := py.GenerateCommitWithProgress("", p)
			return err
		},
		"release-notes": func(p func(models.GenerationProgress)) error {
			_, err := py.GetReleaseNotesWithProgress("v1.0.0", "v1.1.0", p)
			return err
		},
		"conflit": func(p func(models.GenerationProgress)) error {
			_, err := py.ResolveConflictWithProgress("app.py", p)
			return err
		},
	}
	for name, generate := range cases {
		t.Run(name, func(t *testing.T) {
			err, elapsed := runAndCancel(t, py, generate)
			assertCanceled(t, err)
			if elapsed > cancelTimeout {
				t.Errorf("le processus Python n'a pas été arrêté : %v", elapsed)
			}
		})
	}
}

func TestPythonCancelGenerationKillsBlockingProcess(t *testing.T) {
	// Sans onProgress, la génération passe par runPythonCommand (pas de flux) :
	// l'annulation doit aussi tuer ce processus.
	py := newHangingPythonClient(t, "")
	result := make(chan error, 1)
	go func() {
		_, err := py.GenerateCommit("")
		result <- err
	}()

	deadline := time.Now().Add(cancelTimeout)
	for !py.CancelGeneration() {
		if time.Now().After(deadline) {
			t.Fatal("la génération n'a jamais démarré")
		}
		time.Sleep(10 * time.Millisecond)
	}

	select {
	case err := <-result:
		assertCanceled(t, err)
	case <-time.After(cancelTimeout):
		t.Fatal("GenerateCommit n'a pas rendu la main après CancelGeneration")
	}
}

func TestPythonTechnicalErrorIsNotACancellation(t *testing.T) {
	t.Setenv("PYTHON_BIN", "")
	appRoot := t.TempDir()
	fakePy := filepath.Join(appRoot, "fake_py_crash")
	if runtime.GOOS == "windows" {
		fakePy += ".exe"
	}
	writeFakePython(t, fakePy, "Traceback: boom", 1)
	if err := bridge.WritePythonBinSetting(appRoot, fakePy); err != nil {
		t.Fatal(err)
	}
	py := bridge.NewPythonClientWithAppRoot(appRoot, appRoot)

	_, err := py.GenerateCommitWithProgress("", func(models.GenerationProgress) {})
	if err == nil {
		t.Fatal("attendu une erreur pour un backend en échec")
	}
	if errors.Is(err, bridge.ErrGenerationCanceled) || errors.Is(err, context.Canceled) {
		t.Errorf("une panne technique ne doit pas passer pour une annulation : %v", err)
	}
	if py.CancelGeneration() {
		t.Error("génération terminée : CancelGeneration doit renvoyer false")
	}
}
