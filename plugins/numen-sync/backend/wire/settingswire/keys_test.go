package settingswire

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
)

func TestHealthKeysAreValid(t *testing.T) {
	for _, key := range []string{keyEpochRoot, keyInsecureServer, keyInsecureSignInServer} {
		if !healthkeytest.IsValid(key) {
			t.Errorf("the key %q is not valid", key)
		}
	}
}
