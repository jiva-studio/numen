package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	setting "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type noRefresh struct{}

func (noRefresh) Refresh() {}

func openValues(t *testing.T) *Values {
	t.Helper()
	least, most := 0.8, 1.75
	declared := func(owner string) ([]manifest.Setting, bool) {
		return []manifest.Setting{
			{Key: "appearance.mode", Type: manifest.SettingTypeEnum, Options: manifest.SettingOptions{{Value: "system"}, {Value: "dark"}}},
			{Key: "appearance.textScale", Type: manifest.SettingTypeRange, Min: &least, Max: &most},
		}, owner == "app"
	}
	path := filepath.Join(t.TempDir(), "numen.json")
	store := settingsadapter.NewStore(settingsadapter.NewFiles(), func() (string, error) { return path, nil }, nil, nil)
	check := setting.NewCheckSettings(settingsadapter.JSONCodec{}, declared, nil, none.PluginSettings{})
	values := NewValues(
		setting.NewGet(store.ReadJSON, store.GetPath, nil, nil, nil),
		setting.NewWriteSettings(check, store, noRefresh{}), nil,
	)
	return &values
}

func readSettings(t *testing.T, values *Values) *v1.GetSettingsResponse {
	t.Helper()
	response, err := values.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return response.Msg
}

func writeAppearance(t *testing.T, values *Values, key, value string) error {
	t.Helper()
	_, err := values.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{
		Settings: []*v1.Setting{{KeyPath: []string{"app", "appearance", key}, Value: value}},
	}))
	return err
}

func TestWriteSettings_NextGetSettingsReturnsSaved(t *testing.T) {
	values := openValues(t)
	before := readSettings(t, values)
	if before.GetPath() == "" || !strings.Contains(before.GetSettingsJson(), `"mode":"system"`) {
		t.Fatalf("the settings of a new installation are %s at %q", before.GetSettingsJson(), before.GetPath())
	}

	if err := writeAppearance(t, values, "mode", `"dark"`); err != nil {
		t.Fatal(err)
	}

	if now := readSettings(t, values).GetSettingsJson(); !strings.Contains(now, `"mode":"dark"`) {
		t.Errorf("the settings are %s", now)
	}
}

func TestWriteSettings_RefusedValueIsAnInvalidArgument(t *testing.T) {
	for name, one := range map[string]struct{ key, value string }{
		"not JSON":      {"mode", `dark`},
		"wrong type":    {"mode", `7`},
		"out of bounds": {"textScale", `5`},
	} {
		t.Run(name, func(t *testing.T) {
			values := openValues(t)
			before := readSettings(t, values).GetSettingsJson()

			if err := writeAppearance(t, values, one.key, one.value); connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Fatalf("got %v, want invalid argument", err)
			}

			if now := readSettings(t, values).GetSettingsJson(); now != before {
				t.Errorf("the settings are %s", now)
			}
		})
	}
}
