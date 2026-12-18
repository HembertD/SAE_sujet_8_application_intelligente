//go:build darwin || freebsd || openbsd || netbsd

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
	oldState, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return nil, err
	}

	newState := *oldState
	newState.Lflag &^= unix.ECHO | unix.ICANON
	newState.Cc[unix.VMIN] = 1
	newState.Cc[unix.VTIME] = 0

	if err := unix.IoctlSetTermios(fd, unix.TIOCSETA, &newState); err != nil {
		return nil, err
	}

	saved := *oldState
	return func() {
		_ = unix.IoctlSetTermios(fd, unix.TIOCSETA, &saved)
	}, nil
}
