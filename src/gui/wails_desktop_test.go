//go:build !headless

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopEntryAndWailsDialogGuards(t *testing.T) {
	// Early return si iconBytes est vide
	ensureLinuxDesktopEntry(nil)

	// Création dans un XDG_DATA_HOME isolé + second appel idempotent
	xdgTmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdgTmp)
	ensureLinuxDesktopEntry([]byte("fake-png-bytes"))

	desktopPath := filepath.Join(xdgTmp, "applications", "git-gui.desktop")
	iconPath := filepath.Join(xdgTmp, "icons", "hicolor", "512x512", "apps", "gitelligence-gui.png")
	if _, err := os.Stat(desktopPath); err != nil {
		t.Fatalf("git-gui.desktop non créé : %v", err)
	}
	if _, err := os.Stat(iconPath); err != nil {
		t.Fatalf("icône hicolor non créée : %v", err)
	}
	// Idempotence (fichiers déjà identiques)
	ensureLinuxDesktopEntry([]byte("fake-png-bytes"))

	// Repli sur $HOME/.local/share lorsque XDG_DATA_HOME est vide
	homeTmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", homeTmp)
	ensureLinuxDesktopEntry([]byte("fake-png-home"))
	if _, err := os.Stat(filepath.Join(homeTmp, ".local", "share", "applications", "git-gui.desktop")); err != nil {
		t.Fatalf("git-gui.desktop non créé dans HOME/.local/share : %v", err)
	}

	// Test des gardes de browseDirectoryDialog et emitWailsEvent hors fenêtre Wails
	app := NewApp(t.TempDir(), t.TempDir(), true, true, true, false)
	app.ctx = context.Background()

	if _, err := app.browseDirectoryDialog(); err == nil {
		t.Error("browseDirectoryDialog hors fenêtre Wails doit retourner une erreur")
	}
	app.emitWailsEvent("generation:progress", map[string]string{"phase": "test"})
}
