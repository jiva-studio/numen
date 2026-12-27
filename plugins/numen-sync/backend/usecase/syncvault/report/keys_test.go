package report

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

// The host refuses a key that is not lowercase letters, digits and hyphens starting with a letter, or is
// longer than 32 characters (libs/core/kernel/domain/plugin/health.go, CheckHealthKey).
func TestEveryHealthKeyOfAVaultIsValid(t *testing.T) {
	const ulid = "01M7WEFFR86SKR8EG3SV5HF4XS"
	for _, prefix := range []string{
		keyConflicts, keyUnverified, keyCaseClash, keyStorageFull, keyUploadReservationsFull, keyRejected, keyOtherIdentity, share.RotationPendingKey,
	} {
		if key := healthkey.Create(prefix, ulid); !healthkeytest.IsValid(key) {
			t.Errorf("the key %q of the prefix %q is not valid", key, prefix)
		}
	}
}

func TestSettle_WarnsOfAPendingRotationOfALongFolderNameInATextTheItemHasRoomFor(t *testing.T) {
	warnings := syncvaulttest.NewHealth()
	folder := "Recipes " + strings.Repeat("of the garden ", 14)

	err := NewReporter(warnings, nil, "").Settle(t.Context(), "recipes", share.RotationPendingError{Folders: []string{folder}})

	text := warnings.Reported[healthkey.Create(share.RotationPendingKey, "recipes")].Text
	if count := utf8.RuneCountInString(text); err != nil || count != health.MaxTextLength || !strings.Contains(text, "Recipes of the garden") {
		t.Errorf("err = %v, text %q of %d characters, want %d with the start of the folder", err, text, count, health.MaxTextLength)
	}
}
