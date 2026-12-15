package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

var errPicker = errors.New("the picker cannot be shown")

// failingDialog names a path and fails.
type failingDialog struct{ *pathDialog }

func (failingDialog) ChooseFile(context.Context, string, string, []string) (string, bool, error) {
	return "/home/a/letters.txt", true, errPicker
}

func TestAPickerThatFailsWritesNothing(t *testing.T) {
	choose := NewChoosePluginPath(failingDialog{}, listPathPlugins, func([]settingsdomain.Setting) error {
		t.Error("something was written")
		return nil
	})

	chosen, err := choose.Execute(t.Context(), "a.b", "dictionary")

	if !errors.Is(err, errPicker) || chosen.IsChosen {
		t.Errorf("chosen = %+v, %v, want nothing and the failure of the picker", chosen, err)
	}
}

func TestThePathSettingOfALaterPluginIsFound(t *testing.T) {
	plugins := func() []plugin.Info {
		return append([]plugin.Info{{ID: "c.d", Settings: []plugin.Setting{{Key: "dictionary", Type: manifest.SettingTypeFile}}}}, listPathPlugins()...)
	}
	var written []settingsdomain.Setting
	choose := NewChoosePluginPath(&pathDialog{path: "/home/a/letters.txt"}, plugins, func(content []settingsdomain.Setting) error {
		written = content
		return nil
	})

	if _, err := choose.Execute(t.Context(), "a.b", "dictionary"); err != nil {
		t.Fatal(err)
	}
	if len(written) != 1 || written[0].Path[0] != "a.b" {
		t.Errorf("written = %+v, want the setting of a.b", written)
	}
}
