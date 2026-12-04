package round

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/healthkeytest"
)

// The host refuses a key that is not lowercase letters, digits and hyphens starting with a letter, or is
// longer than 32 characters (libs/core/kernel/domain/plugin/health.go, CheckHealthKey).
func TestEveryHealthKeyOfTheLoopIsValid(t *testing.T) {
	for _, key := range []string{keyUnreachable, keyFailed} {
		if !healthkeytest.IsValid(key) {
			t.Errorf("the key %q is not valid", key)
		}
	}
}
