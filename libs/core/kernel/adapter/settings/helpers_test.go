package settings_test

import (
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const pluginID = "md.numen.sample.speech"

func declaredSettings(owner string) ([]manifest.Setting, bool) {
	switch owner {
	case settingsdomain.AppOwner:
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
	return settingsdomain.CheckValue(declaredSettings, installedThemes, path, value)
}

// A file without a size uses the desktop's scale; unsetting GDK_DPI_SCALE keeps
// the tests independent of the session environment.
func TestMain(m *testing.M) {
	if err := os.Unsetenv("GDK_DPI_SCALE"); err != nil {
		log.Fatal(err)
	}
	os.Exit(m.Run())
}

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func openAt(path string) (settings.File, error) {
	target := settings.NewAppDeclaration().CreateDefaultFile()
	err := settings.NewFiles().OpenAt(path, &target)
	return target, err
}

func newDocument() *settings.File {
	target := settings.NewAppDeclaration().CreateDefaultFile()
	return &target
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
