//go:build numen_debug

package process

import "testing"

func TestADebugBuildPassesTheTestVariablesToAPlugin(t *testing.T) {
	for _, key := range []string{"NUMEN_TEST_MOCK_EMBED_LOG", "NUMEN_TEST_MOCK_EMBED_HOLD_FILE", "NUMEN_TEST_LANTERN"} {
		if !IsWhitelistedEnv(key) {
			t.Errorf("%s does not reach a plugin process of a debug build", key)
		}
	}
}
