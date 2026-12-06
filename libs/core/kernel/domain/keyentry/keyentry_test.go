package keyentry_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
)

func TestTheEntriesOfLicensesAndConnectionsHaveTheirOwnPrefixes(t *testing.T) {
	if got := keyentry.GetLicenseName("lic-1"); got != "license/lic-1" {
		t.Errorf("license entry = %q", got)
	}
	if got := keyentry.GetConnectionName("conn-1", "token"); got != "connection/conn-1/token" {
		t.Errorf("connection entry = %q", got)
	}
}

func TestASecretIsReadBackOnlyUnderTheFingerprintItWasStoredWith(t *testing.T) {
	fingerprint := keyentry.GetFingerprint("openai", "https://api.example")
	entry := keyentry.EncodeSecret(fingerprint, "s:ecret")

	if value, found := keyentry.ReadSecret(entry, fingerprint); !found || value != "s:ecret" {
		t.Errorf("ReadSecret = %q, %v, want the value after the first separator", value, found)
	}
	other := keyentry.GetFingerprint("openai", "https://other.example")
	if _, found := keyentry.ReadSecret(entry, other); found {
		t.Error("a secret was read under the fingerprint of another address")
	}
	if _, found := keyentry.ReadSecret("no separator", fingerprint); found {
		t.Error("an entry with no fingerprint was read")
	}
}
