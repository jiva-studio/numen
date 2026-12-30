package core_test

import (
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func TestGetLegalURLReturnsThePageForTheApp(t *testing.T) {
	phone := core.NewCore()

	for id, want := range map[string]string{
		"terms":          "https://numen.md/in-app/sync/terms/",
		"privacy":        "https://numen.md/in-app/sync/privacy/",
		"computePrivacy": "https://numen.md/in-app/compute/privacy/",
		"unknown":        "",
	} {
		if got := phone.GetLegalURL(id); got != want {
			t.Errorf("GetLegalURL(%q) = %q, want %q", id, got, want)
		}
	}
}
