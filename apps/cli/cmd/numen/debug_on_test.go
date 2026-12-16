//go:build numen_debug

package main

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestTheDebugVariableStartsThePluginsInTheMockRunMode(t *testing.T) {
	for value, want := range map[string][]string{"": nil, "false": nil, "true": {container.RunModeMock}} {
		t.Setenv(debugMockVariable, value)
		var modes []string

		applyDebugRunMode(func(mode string) { modes = append(modes, mode) })

		if len(modes) != len(want) || (len(want) == 1 && modes[0] != want[0]) {
			t.Errorf("run modes set with %q = %v, want %v", value, modes, want)
		}
	}
}
