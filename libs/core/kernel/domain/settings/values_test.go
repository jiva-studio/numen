package settings_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestGetAppPathSplitsTheKeyAtItsDotsUnderTheApp(t *testing.T) {
	got := settings.GetAppPath("appearance.theme")

	if want := []string{"app", "appearance", "theme"}; !slices.Equal(got, want) {
		t.Errorf("GetAppPath() = %v, want %v", got, want)
	}
}
