//go:build numen_debug

package hostcall_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

func TestAPluginRunsOnMockEnginesOnlyOnTheHostRunMode(t *testing.T) {
	for value, want := range map[string]bool{"": false, "true": false, "mock": true} {
		t.Setenv(hostcall.RunModeEnv, value)
		if got := hostcall.IsMockRun(); got != want {
			t.Errorf("IsMockRun with %q = %v, want %v", value, got, want)
		}
	}
}
