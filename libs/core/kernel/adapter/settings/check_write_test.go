package settings_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	domainsettings "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const pluginID = "md.numen.sample.speech"

func declaredSettings(owner string) ([]manifest.Setting, bool) {
	switch owner {
	case domainsettings.AppOwner:
		return settings.NewAppDeclaration().GetAppDeclaration(), true
	case pluginID:
		return []manifest.Setting{
			{Key: "model", Type: "enum", Title: "Model", Options: manifest.SettingOptions{{Value: "small"}, {Value: "large"}}},
			{Key: "maxTokens", Type: "number", Title: "Tokens"},
			{Key: "temperature", Type: "range", Title: "Temperature", Min: new(float64(0)), Max: new(float64(2))},
			{Key: "label", Type: "string", Title: "Label"},
			{Key: "verbose", Type: "boolean", Title: "Verbose"},
		}, true
	}
	return nil, false
}

func installedThemes(name string) ([]string, bool) {
	if name == "themes" {
		return []string{"preset:numen", "mine:dracula", "plugin:md.numen.sample.themes/night"}, true
	}
	return nil, false
}

func check(path []string, value any) error {
	return domainsettings.CheckValue(declaredSettings, installedThemes, path, value)
}

func TestAPluginMayWriteASettingOfTheShell(t *testing.T) {
	t.Parallel()
	if err := check([]string{domainsettings.AppOwner, "appearance", "mode"}, "dark"); err != nil {
		t.Errorf("a declared setting of the shell was rejected: %v", err)
	}
}

func TestAThemeThatIsNotInstalledIsRejected(t *testing.T) {
	t.Parallel()
	err := check([]string{domainsettings.AppOwner, "appearance", "theme"}, "mine:absent")
	if !errors.Is(err, domainsettings.ErrNotAnOption) {
		t.Errorf("a theme outside the registry gave %v", err)
	}
}

func TestAThemeOfAPluginIsAcceptedWhileItIsInstalled(t *testing.T) {
	t.Parallel()
	err := check([]string{domainsettings.AppOwner, "appearance", "theme"}, "plugin:md.numen.sample.themes/night")
	if err != nil {
		t.Errorf("an installed plugin theme was rejected: %v", err)
	}
}
