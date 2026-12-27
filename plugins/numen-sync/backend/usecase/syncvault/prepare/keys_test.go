package prepare

import (
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
)

// The host refuses a key that is not lowercase letters, digits and hyphens starting with a letter, or is
// longer than 32 characters (libs/core/kernel/domain/plugin/health.go, CheckHealthKey).
func TestEveryHealthKeyOfAVaultIsValid(t *testing.T) {
	const ulid = "01M7WEFFR86SKR8EG3SV5HF4XS"
	for _, prefix := range []string{keyWentBack, keyEpochUntrusted, keyDiverged} {
		if key := healthkey.Create(prefix, ulid); !healthkeytest.IsValid(key) {
			t.Errorf("the key %q of the prefix %q is not valid", key, prefix)
		}
	}
}

func TestEveryHealthTextOfARestoreFitsTheItem(t *testing.T) {
	for _, text := range []string{textWentBack, textEpochUntrusted, textEpochMismatch, textDiverged} {
		if count := utf8.RuneCountInString(text); count > health.MaxTextLength {
			t.Errorf("the text %q has %d characters, want at most %d", text, count, health.MaxTextLength)
		}
	}
}
