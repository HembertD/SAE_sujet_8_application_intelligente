//go:build headless

package main

import (
	"embed"
	"fmt"
)

// browseDirectoryDialog indique l'absence de sélecteur graphique natif dans un build headless.
func (a *App) browseDirectoryDialog() (string, error) {
	return "", fmt.Errorf("sélecteur natif de dossier indisponible en mode headless")
}

// emitWailsEvent est sans effet dans un build headless (la diffusion passe par SSE).
func (a *App) emitWailsEvent(eventName string, data interface{}) {}

// runDesktopApp refuse le démarrage fenêtré sans runtime Wails et oriente vers --serve.
func runDesktopApp(app *App, embeddedAssets embed.FS, devMode bool) error {
	return fmt.Errorf("binaire compilé avec le tag headless : lancez avec --serve 127.0.0.1:0")
}
