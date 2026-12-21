package core_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func TestTheCoreGivesTheAddressesOfTheTermsAndThePrivacyPolicyOfNumenAccount(t *testing.T) {
	phone := core.NewCore()

	if terms := phone.TermsURL(); !strings.HasPrefix(terms, "https://") || !strings.Contains(terms, "terms") {
		t.Errorf("TermsURL() = %q, want the address of the terms", terms)
	}
	if privacy := phone.PrivacyURL(); !strings.HasPrefix(privacy, "https://") || !strings.Contains(privacy, "privacy") {
		t.Errorf("PrivacyURL() = %q, want the address of the privacy policy", privacy)
	}
}
