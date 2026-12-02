package settings_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestANotASettingErrorCarriesItsReason(t *testing.T) {
	reason := errors.New("not a number")

	err := settings.NewNotASettingError(reason)

	if !errors.Is(err, settings.ErrNotASetting) || !errors.Is(err, reason) {
		t.Errorf("the error %v does not match both", err)
	}
	if got, want := err.Error(), settings.ErrNotASetting.Error()+": not a number"; got != want {
		t.Errorf("the message is %q, want %q", got, want)
	}
}
