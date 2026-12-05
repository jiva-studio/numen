//go:build numen_debug

package main

import (
	"os"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

// debugMockVariable names the variable that has a debug build start the plugins on mock engines.
const debugMockVariable = "NUMEN_DEBUG_MOCK_ML"

func applyDebugRunMode(setRunMode func(mode string)) {
	if os.Getenv(debugMockVariable) == "true" {
		setRunMode(container.RunModeMock)
	}
}
