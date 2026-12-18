package tui

import (
	"context"
	"errors"
	"strings"

	bridge "gitelligence-bridge"
)

func cancelBackendGeneration(client bridge.BackendClient) {
	if client != nil {
		client.CancelGeneration()
	}
}

func isGenerationCanceledErr(err error) bool {
	return err != nil && (errors.Is(err, bridge.ErrGenerationCanceled) || errors.Is(err, context.Canceled))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func boolText(v bool) string {
	if v {
		return "Activé"
	}
	return "Désactivé"
}

func operationLabel(op string) string {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "merge":
		return "fusion (merge)"
	case "rebase":
		return "rebasage (rebase)"
	case "cherry-pick":
		return "cherry-pick"
	case "revert":
		return "revert"
	default:
		return "opération Git"
	}
}
