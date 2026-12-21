package core_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func TestLegalURLReadsTheAccountManifest(t *testing.T) {
	phone := core.NewCore()

	if terms := phone.LegalURL("terms"); !strings.HasPrefix(terms, "https://") || !strings.Contains(terms, "terms") {
		t.Errorf(`LegalURL("terms") = %q, want the address of the terms`, terms)
	}
	if privacy := phone.LegalURL("privacy"); !strings.HasPrefix(privacy, "https://") || !strings.Contains(privacy, "privacy") {
		t.Errorf(`LegalURL("privacy") = %q, want the address of the privacy policy`, privacy)
	}
	if unknown := phone.LegalURL("refunds"); unknown != "" {
		t.Errorf(`LegalURL("refunds") = %q, want ""`, unknown)
	}
}
