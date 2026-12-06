package settings_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestGetAppPathIsTheAppFollowedByTheKeyParts(t *testing.T) {
	got := settings.GetAppPath("appearance.theme")

	if want := []string{"app", "appearance", "theme"}; !slices.Equal(got, want) {
		t.Errorf("GetAppPath() = %v, want %v", got, want)
	}
}

func TestIsAppOwnerIsTrueForTheShellOnly(t *testing.T) {
	if !settings.IsAppOwner("app") || settings.IsAppOwner("notes") || settings.IsAppOwner("") {
		t.Error("IsAppOwner must hold for the owner app and for no other")
	}
}

func TestIsAppPathIsTrueUnderTheShellOnly(t *testing.T) {
	if !settings.IsAppPath([]string{"app", "appearance"}) {
		t.Error("IsAppPath(app/appearance) = false, want true")
	}
	if settings.IsAppPath([]string{"notes", "app"}) || settings.IsAppPath(nil) {
		t.Error("IsAppPath must be false under a plugin and for an empty path")
	}
}
