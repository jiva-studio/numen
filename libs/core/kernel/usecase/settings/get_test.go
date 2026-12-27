package settings_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

var errRead = errors.New("the file cannot be read")

func read() (settingsdomain.Snapshot, error) {
	return settingsdomain.Snapshot{Content: `{"v":1}`, Version: 3}, nil
}

func getPath() (string, error) { return "/home/settings.json", nil }

func TestGetAnswersTheSettingsAndThePlugins(t *testing.T) {
	t.Parallel()
	pluginList := []plugin.Info{
		{
			ID:   "md.numen.test",
			Name: "Test Plugin",
			Settings: []plugin.Setting{
				{Key: "active", Type: "boolean", Title: "Active"},
			},
		},
	}
	get := settings.NewGet(
		read, getPath, func(map[string]map[string]any) []plugin.Info { return pluginList }, nil, nil,
	)

	got, err := get.Execute()
	if err != nil {
		t.Fatal(err)
	}

	if got.Version != 3 {
		t.Errorf("the version is %d, want 3", got.Version)
	}
	if got.Written != `{"v":1}` || got.Path != "/home/settings.json" {
		t.Errorf("the settings stand as %q at %q", got.Written, got.Path)
	}
	if len(got.Plugins) != 1 || got.Plugins[0].ID != "md.numen.test" {
		t.Errorf("the plugins are %v", got.Plugins)
	}
}

func TestGetListsThePluginsWithTheValuesOfTheReadState(t *testing.T) {
	t.Parallel()
	state := map[string]map[string]any{"md.numen.test": {"source": "connection"}}
	var listedUnder map[string]map[string]any
	get := settings.NewGet(
		func() (settingsdomain.Snapshot, error) {
			return settingsdomain.Snapshot{Content: `{"md.numen.test":{"source":"connection"}}`, Version: 4, Plugins: state}, nil
		},
		getPath,
		func(stored map[string]map[string]any) []plugin.Info {
			listedUnder = stored
			return nil
		},
		nil, nil,
	)

	if _, err := get.Execute(); err != nil {
		t.Fatal(err)
	}

	if got := listedUnder["md.numen.test"]["source"]; got != "connection" {
		t.Errorf("the plugins are listed with the source %v, want the one of the state read", got)
	}
}

func TestGetAnswersNoPluginsWhereNoneAreBound(t *testing.T) {
	t.Parallel()
	get := settings.NewGet(read, getPath, nil, nil, nil)

	got, err := get.Execute()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Plugins) != 0 {
		t.Errorf("the plugins are %v", got.Plugins)
	}
}

func TestGet_ErrorWhenFileUnreadable(t *testing.T) {
	t.Parallel()
	get := settings.NewGet(
		func() (settingsdomain.Snapshot, error) { return settingsdomain.Snapshot{}, errRead },
		getPath, nil, nil, nil,
	)

	if _, err := get.Execute(); !errors.Is(err, errRead) {
		t.Fatalf("error is %v, want the read error", err)
	}
}

func TestGetAnswersTheDeclarationOfTheShell(t *testing.T) {
	t.Parallel()
	get := settings.NewGet(
		read, getPath, nil,
		func() []plugin.Setting {
			return []plugin.Setting{{Key: "appearance.mode", Type: "enum", Title: "Mode"}}
		},
		func() []manifest.SettingGroup { return []manifest.SettingGroup{{ID: "a", Title: "A"}} },
	)

	got, err := get.Execute()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.App) != 1 || got.App[0].Key != "appearance.mode" {
		t.Errorf("the declaration of the shell is %v", got.App)
	}
	if len(got.AppGroups) != 1 || got.AppGroups[0].ID != "a" {
		t.Errorf("the groups of the shell are %v", got.AppGroups)
	}
}

func TestGetFailsWhenThePathOfTheFileCannotBeFound(t *testing.T) {
	get := settings.NewGet(read, func() (string, error) { return "", errRead }, nil, nil, nil)

	got, err := get.Execute()

	if !errors.Is(err, errRead) || got.Written != "" {
		t.Errorf("the settings are %+v and the error %v, want none and the reason", got, err)
	}
}
