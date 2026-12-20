//go:build release && windows

package bridge

import _ "embed"

const embeddedBackendName = "gitelligence-backend.exe"

//go:embed embedded/gitelligence-backend.exe
var embeddedBackendBytes []byte

//go:embed embedded/.env.exemple
var embeddedEnvExample []byte
