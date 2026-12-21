package core_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func TestGetLegalURLReadsTheAccountManifest(t *testing.T) {
	phone := core.NewCore()

	if terms := phone.GetLegalURL("terms"); !strings.HasPrefix(terms, "https://") || !strings.Contains(terms, "terms") {
		t.Errorf(`GetLegalURL("terms") = %q, want the address of the terms`, terms)
	}
	if privacy := phone.GetLegalURL("privacy"); !strings.HasPrefix(privacy, "https://") || !strings.Contains(privacy, "privacy") {
		t.Errorf(`GetLegalURL("privacy") = %q, want the address of the privacy policy`, privacy)
	}
	if unknown := phone.GetLegalURL("unknown"); unknown != "" {
		t.Errorf(`GetLegalURL("unknown") = %q, want ""`, unknown)
	}
}
