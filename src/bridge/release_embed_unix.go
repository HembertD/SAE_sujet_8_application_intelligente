//go:build release && !windows

package bridge

import _ "embed"

const embeddedBackendName = "gitelligence-backend"

//go:embed embedded/gitelligence-backend
var embeddedBackendBytes []byte

//go:embed embedded/.env.exemple
var embeddedEnvExample []byte
