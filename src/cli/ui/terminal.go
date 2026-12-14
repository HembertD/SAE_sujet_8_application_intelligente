package ui

import (
	"fmt"
	"os"
	"sync"
)

const (
	// MinLayoutWidth est la largeur minimale garantie pour préserver la lisibilité des cartes.
	MinLayoutWidth = 72
	// DefaultLayoutWidth est la largeur par défaut hors terminal interactif (tests, redirections).
	DefaultLayoutWidth = 84
	// MaxLayoutWidth borne la largeur sur les très grands écrans pour conserver une lecture confortable.
	MaxLayoutWidth = 108
)

var (
	terminalStateMu      sync.Mutex
	activeRestoreHandler func()
)

// IsInteractiveStdin indique si l'entrée standard est reliée à un terminal interactif.
func IsInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
}

// IsInteractiveStdout indique si la sortie standard est reliée à un terminal interactif.
func IsInteractiveStdout() bool {
	info, err := os.Stdout.Stat()
	return err == nil && (info.Mode()&os.ModeCharDevice) != 0
}

// TerminalSize retourne les dimensions (colonnes, lignes) du terminal courant,
// ou (DefaultLayoutWidth, 24) si la taille ne peut pas être détectée.
func TerminalSize() (int, int) {
	w, h, ok := getPlatformTerminalSize()
	if !ok || w <= 0 {
		return DefaultLayoutWidth, 24
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}

// LayoutWidth calcule la largeur optimale des cadres TUI en fonction du terminal courant.
// Hors terminal (tests unitaires, redirections), elle renvoie DefaultLayoutWidth (84)
// pour un rendu déterministe et aéré.
func LayoutWidth() int {
	if !IsInteractiveStdout() {
		return DefaultLayoutWidth
	}
	w, _ := TerminalSize()
	// Marge de 2 colonnes pour éviter tout retour à la ligne automatique sur le bord droit.
	target := w - 2
	if target < MinLayoutWidth {
		return MinLayoutWidth
	}
	if target > MaxLayoutWidth {
		return MaxLayoutWidth
	}
	return target
}

// EnterRawMode bascule l'entrée standard en mode touche-par-touche (non-canonique, sans écho)
// et renvoie une fonction de restauration idempotente.
// La fonction de restauration est également enregistrée pour être invoquée en cas de signal OS.
func EnterRawMode() (func(), error) {
	restorePlatform, err := enterPlatformRawMode()
	if err != nil {
		return nil, err
	}

	var once sync.Once
	restore := func() {
		once.Do(func() {
			terminalStateMu.Lock()
			activeRestoreHandler = nil
			terminalStateMu.Unlock()
			if restorePlatform != nil {
				restorePlatform()
			}
			fmt.Print(ShowCursor + Reset)
		})
	}

	terminalStateMu.Lock()
	activeRestoreHandler = restore
	terminalStateMu.Unlock()

	return restore, nil
}

// RestoreTerminal restaure immédiatement l'état du terminal si un composant interactif
// était en mode raw (utile notamment dans le gestionnaire SIGINT/SIGTERM de main.go).
func RestoreTerminal() {
	terminalStateMu.Lock()
	fn := activeRestoreHandler
	terminalStateMu.Unlock()
	if fn != nil {
		fn()
		return
	}
	fmt.Print(ShowCursor + Reset)
}
