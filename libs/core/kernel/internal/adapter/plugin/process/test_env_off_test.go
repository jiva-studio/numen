//go:build !numen_debug

package process

import "testing"

func TestAReleaseBuildPassesNoTestVariableToAPlugin(t *testing.T) {
	for _, key := range []string{"NUMEN_TEST_MOCK_ML", "NUMEN_TEST_MOCK_EMBED_LOG", "NUMEN_TEST_LANTERN"} {
		if IsWhitelistedEnv(key) {
			t.Errorf("%s reaches a plugin process of a release build", key)
		}
	}
}
