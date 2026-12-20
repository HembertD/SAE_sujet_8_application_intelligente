//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd

package ui

import (
	"fmt"
)

func getPlatformTerminalSize() (int, int, bool) {
	return DefaultLayoutWidth, 24, false
}

func enterPlatformRawMode() (func(), error) {
	return nil, fmt.Errorf("mode raw natif indisponible sur cette plateforme")
}
