//go:build linux

package ui

import (
	"os"

	"golang.org/x/sys/unix"
)

func getPlatformTerminalSize() (int, int, bool) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws == nil {
		ws, err = unix.IoctlGetWinsize(int(os.Stdin.Fd()), unix.TIOCGWINSZ)
		if err != nil || ws == nil {
			return 0, 0, false
		}
	}
	return int(ws.Col), int(ws.Row), ws.Col > 0
}

func enterPlatformRawMode() (func(), error) {
	fd := int(os.Stdin.Fd())
	oldState, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}

	newState := *oldState
	// Mode cbreak : désactive l'écho et la mise en tampon par ligne tout en
	// conservant les signaux terminal (ISIG) et le traitement de sortie (OPOST).
	newState.Lflag &^= unix.ECHO | unix.ICANON
	newState.Cc[unix.VMIN] = 1
	newState.Cc[unix.VTIME] = 0

	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &newState); err != nil {
		return nil, err
	}

	saved := *oldState
	return func() {
		_ = unix.IoctlSetTermios(fd, unix.TCSETS, &saved)
	}, nil
}
