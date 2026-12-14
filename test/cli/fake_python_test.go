package cli_test

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Suffixe du fichier annexe qui transforme une copie du binaire de test en faux
// interpréteur Python : "<code de sortie>\n<sortie standard>".
const fakePythonSuffix = ".fake-python"

// fakePythonHang, utilisé comme code de sortie, fait afficher la sortie prévue
// puis bloquer le faux interpréteur, comme un LLM en pleine génération : seul
// un arrêt forcé (annulation) le termine avant fakePythonHangDuration.
const (
	fakePythonHang         = -1
	fakePythonHangDuration = 60 * time.Second
)

// TestMain intercepte l'exécution quand le binaire de test est lancé en tant que
// faux interpréteur (copie créée par writeFakePython) : il affiche la sortie
// prévue et quitte, sans lancer les tests.
func TestMain(m *testing.M) {
	if exe, err := os.Executable(); err == nil {
		if data, err := os.ReadFile(exe + fakePythonSuffix); err == nil {
			code, stdout, _ := strings.Cut(string(data), "\n")
			fmt.Print(stdout)
			exitCode, _ := strconv.Atoi(code)
			if exitCode == fakePythonHang {
				time.Sleep(fakePythonHangDuration)
				exitCode = 0
			}
			os.Exit(exitCode)
		}
	}
	os.Exit(m.Run())
}

// writeFakePython crée à path un faux interpréteur Python qui affiche stdout et
// sort avec exitCode. Copier le binaire de test fonctionne sur tous les OS,
// contrairement à un script "#!/bin/sh" que Windows refuse d'exécuter comme .exe.
func writeFakePython(t *testing.T, path, stdout string, exitCode int) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("binaire de test introuvable : %v", err)
	}
	src, err := os.Open(self)
	if err != nil {
		t.Fatalf("lecture du binaire de test : %v", err)
	}
	defer src.Close()
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		t.Fatalf("création du faux interpréteur : %v", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		t.Fatalf("copie du faux interpréteur : %v", err)
	}
	if err := dst.Close(); err != nil {
		t.Fatalf("fermeture du faux interpréteur : %v", err)
	}
	behavior := fmt.Sprintf("%d\n%s\n", exitCode, stdout)
	if err := os.WriteFile(path+fakePythonSuffix, []byte(behavior), 0644); err != nil {
		t.Fatalf("écriture du comportement du faux interpréteur : %v", err)
	}
}
