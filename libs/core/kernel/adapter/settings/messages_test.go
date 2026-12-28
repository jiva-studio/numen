package settings_test

import (
	"errors"
	"strings"
	"testing"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestNonObjectJSONFileIsRejectedWithTheBytePosition(t *testing.T) {
	t.Parallel()
	for _, one := range []struct{ body, want string }{
		{`null`, "numen.json: the file is not a JSON object"},
		{`{"app":`, "numen.json: invalid JSON at byte"},
		{`[1]`, "a value has the wrong type at byte"},
	} {
		body, want := one.body, one.want
		_, err := openAt(write(t, body))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: said %v, want %q in it", body, err, want)
		}
	}
	if _, err := openAt(write(t, `null`)); !errors.Is(err, settingsdomain.ErrNotASetting) {
		t.Errorf("null: said %v, want a value that is not a setting", err)
	}
}
