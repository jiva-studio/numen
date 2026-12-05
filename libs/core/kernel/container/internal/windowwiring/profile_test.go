package windowwiring_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
)

func TestTheEditorWindowHasThePluginVaultAndTheTextVersions(t *testing.T) {
	profile := windowwiring.GetEditorProfile()

	if !profile.HasPluginVault || !profile.HasTextVersions {
		t.Errorf("editor profile = %+v, want the plugin vault and the text versions", profile)
	}
}

func TestTheFlashcardsWindowHasNeitherThePluginVaultNorTheTextVersions(t *testing.T) {
	profile := windowwiring.GetFlashcardsProfile()

	if profile.HasPluginVault || profile.HasTextVersions {
		t.Errorf("flashcards profile = %+v, want neither", profile)
	}
}
