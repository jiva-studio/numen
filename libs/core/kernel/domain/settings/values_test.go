package settings_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestTheDeclaredKeyOfAShellSettingIsSplitAtItsDotsUnderTheApp(t *testing.T) {
	got := settings.AppPath("appearance.theme")

	if want := []string{"app", "appearance", "theme"}; !slices.Equal(got, want) {
		t.Errorf("AppPath() = %v, want %v", got, want)
	}
}
