//go:build !headless

package main

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	stdRuntime "runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend/public/appicon.png
var appIcon []byte

// browseDirectoryDialog ouvre le sélecteur natif de dossier via Wails Desktop.
func (a *App) browseDirectoryDialog() (dir string, err error) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx == nil || ctx.Value("frontend") == nil {
		return "", fmt.Errorf("contexte wails non initialisé")
	}
	defer func() {
		if r := recover(); r != nil {
			dir = ""
			err = fmt.Errorf("sélecteur natif indisponible hors fenêtre Wails : %v", r)
		}
	}()
	dir, err = wailsRuntime.OpenDirectoryDialog(ctx, wailsRuntime.OpenDialogOptions{
		Title: "Sélectionner un dépôt Git",
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// emitWailsEvent émet un événement temps réel vers le frontend Wails lorsqu'une fenêtre est active.
func (a *App) emitWailsEvent(eventName string, data interface{}) {
	a.mu.RLock()
	ctx := a.ctx
	a.mu.RUnlock()
	if ctx == nil || ctx.Value("frontend") == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	wailsRuntime.EventsEmit(ctx, eventName, data)
}

// ensureLinuxDesktopEntry installe l'icône et le fichier git-gui.desktop dans le répertoire
// utilisateur XDG afin que les compositeurs Wayland (KDE Plasma, GNOME...) affichent
// le logo Gitelligence dans la barre des tâches au lieu de l'icône générique Wayland.
func ensureLinuxDesktopEntry(iconBytes []byte) {
	if stdRuntime.GOOS != "linux" || len(iconBytes) == 0 {
		return
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return
		}
		dataHome = filepath.Join(home, ".local", "share")
	}

	iconDir := filepath.Join(dataHome, "icons", "hicolor", "512x512", "apps")
	iconPath := filepath.Join(iconDir, "gitelligence-gui.png")
	if err := os.MkdirAll(iconDir, 0o755); err == nil {
		existing, errRead := os.ReadFile(iconPath)
		if errRead != nil || !bytes.Equal(existing, iconBytes) {
			_ = os.WriteFile(iconPath, iconBytes, 0o644)
		}
	}

	appsDir := filepath.Join(dataHome, "applications")
	desktopPath := filepath.Join(appsDir, "git-gui.desktop")
	if err := os.MkdirAll(appsDir, 0o755); err == nil {
		entry := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Gitelligence
Comment=Assistant Git Intelligent
Icon=%s
StartupWMClass=git-gui
NoDisplay=true
`, iconPath)
		existing, errRead := os.ReadFile(desktopPath)
		if errRead != nil || string(existing) != entry {
			_ = os.WriteFile(desktopPath, []byte(entry), 0o644)
		}
	}
}

// runDesktopApp lance la fenêtre native Wails v2.
func runDesktopApp(app *App, embeddedAssets embed.FS, devMode bool) error {
	ensureLinuxDesktopEntry(appIcon)
	return wails.Run(&options.App{
		Title:            "Gitelligence — Assistant Git Intelligent",
		Width:            1240,
		Height:           840,
		MinWidth:         980,
		MinHeight:        680,
		WindowStartState: options.Maximised,
		AssetServer: &assetserver.Options{
			Assets: embeddedAssets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 13, B: 22, A: 255}, // #090D16
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
		Debug: options.Debug{
			OpenInspectorOnStartup: devMode,
		},
		Linux: &linux.Options{
			Icon:        appIcon,
			ProgramName: "git-gui",
		},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "Gitelligence",
				Message: "Assistant Git Intelligent",
				Icon:    appIcon,
			},
		},
	})
}
