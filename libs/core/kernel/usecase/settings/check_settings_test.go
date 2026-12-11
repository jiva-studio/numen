package settings_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const scansPlugin = "org.example.scans"

func declareScans(owner string) ([]manifest.Setting, bool) {
	if owner != scansPlugin {
		return nil, false
	}
	return []manifest.Setting{
		{Key: "isAutomatic", Type: "boolean"},
		{Key: "theme", Type: "enum", OptionsFrom: settingsdomain.RegistryThemes},
	}, true
}

func listThemes(name string) ([]string, bool) {
	if name != settingsdomain.RegistryThemes {
		return nil, false
	}
	return []string{"preset:night"}, true
}

// CheckSettings decodes each value, checks it against declarations and registries, and wraps
// domain rejections in ErrNotASetting.
func TestCheckSettingsRejectsAValueOutsideTheDeclaration(t *testing.T) {
	cases := map[string]struct {
		key, json string
		want      error
	}{
		"a declared value":                {"isAutomatic", `true`, nil},
		"a value outside the declaration": {"isAutomatic", `"yes"`, settingsdomain.ErrWrongType},
		"an installed theme":              {"theme", `"preset:night"`, nil},
		"a theme not installed":           {"theme", `"preset:dawn"`, settingsdomain.ErrNotAnOption},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			check := settings.NewCheckSettings(jsonCodec{}, declareScans, listThemes, none.PluginSettings{})

			err := check.Execute([]settingsdomain.Setting{{Path: []string{scansPlugin, one.key}, JSON: one.json}})

			if one.want == nil {
				if err != nil {
					t.Fatalf("err = %v, want none", err)
				}
				return
			}
			if !errors.Is(err, settingsdomain.ErrNotASetting) || !errors.Is(err, one.want) {
				t.Errorf("err = %v, want ErrNotASetting and %v", err, one.want)
			}
		})
	}
}
