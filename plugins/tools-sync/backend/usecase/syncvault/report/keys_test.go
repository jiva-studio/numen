package report

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/healthkeytest"
)

// The host refuses a key that is not lowercase letters, digits and hyphens starting with a letter, or is
// longer than 32 characters (libs/core/kernel/domain/plugin/health.go, CheckHealthKey).
func TestEveryHealthKeyOfAVaultIsValid(t *testing.T) {
	const ulid = "01M7WEFFR86SKR8EG3SV5HF4XS"
	for _, prefix := range []string{keyConflicts, keyUnverified, keyCaseClash, keyStorageFull, keyUploadReservationsFull} {
		if key := healthkey.Create(prefix, ulid); !healthkeytest.IsValid(key) {
			t.Errorf("the key %q of the prefix %q is not valid", key, prefix)
		}
	}
}
