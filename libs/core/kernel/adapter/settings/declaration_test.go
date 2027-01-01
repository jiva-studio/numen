package settings_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	domainsettings "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func findDeclaredSetting(t *testing.T, key string) manifest.Setting {
	t.Helper()
	for _, one := range settings.NewAppDeclaration().GetAppDeclaration() {
		if one.Key == key {
			return one
		}
	}
	t.Fatalf("the shell does not declare %s", key)
	return manifest.Setting{}
}

func TestTheDeclarationOfTheShellBreaksNoRuleOfAManifest(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("app.json")
	if err != nil {
		t.Fatal(err)
	}
	var declaration map[string]any
	if err := json.Unmarshal(data, &declaration); err != nil {
		t.Fatal(err)
	}
	declared, isList := declaration["settings"].([]any)
	if !isList || len(declared) == 0 {
		t.Fatal("the shell declares nothing")
	}
	// The key of a shell setting is a path joined by dots; a manifest key of a plugin is one segment.
	pluginSettings := make([]any, 0, len(declared))
	for _, one := range declared {
		setting, isObject := one.(map[string]any)
		key, isText := setting["key"].(string)
		if !isObject || !isText {
			t.Fatalf("a setting of the shell has no key: %v", one)
		}
		if key == "shortcuts.bindings" && setting["type"] == manifest.SettingTypeKeybindings {
			// The user assigns shortcuts only in the application settings.
			continue
		}
		setting["key"] = strings.ReplaceAll(key, ".", "")
		pluginSettings = append(pluginSettings, setting)
	}
	declaration["settings"] = pluginSettings
	declaration["id"], declaration["name"], declaration["version"] = "md.numen.app", "App", "1.0.0"
	holder, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manifestjson.Decode(holder); err != nil {
		t.Errorf("the declaration breaks %v", err)
	}
}

func TestTheThemeListsItsOptionsFromTheRegistryOfInstalledThemes(t *testing.T) {
	t.Parallel()
	declared := findDeclaredSetting(t, "appearance.theme")
	if declared.OptionsFrom != "themes" {
		t.Errorf("the theme lists its options from %q", declared.OptionsFrom)
	}
	if len(declared.Options) != 0 {
		t.Errorf("the theme lists options of its own: %v", declared.Options)
	}
	if declared.Default != settings.DefaultTheme {
		t.Errorf("the theme defaults to %v", declared.Default)
	}
}

func TestEveryDefaultOfTheShellIsReadFromTheDeclaration(t *testing.T) {
	t.Parallel()
	file := settings.NewAppDeclaration().CreateDefaultFile()
	for _, declared := range settings.NewAppDeclaration().GetAppDeclaration() {
		if declared.Default == nil {
			continue
		}
		path := append([]string{domainsettings.AppOwner}, strings.Split(declared.Key, ".")...)
		got, ok := settings.NewValues(&file).GetValue(path...)
		if !ok || got != declared.Default {
			t.Errorf("%v is %v (found %v) in the default file, and %v in the declaration", path, got, ok, declared.Default)
		}
	}
}

func TestEverySettingFlaggedForThePaletteIsABooleanAnEnumOrARange(t *testing.T) {
	t.Parallel()
	for _, declared := range settings.NewAppDeclaration().GetAppDeclaration() {
		if !declared.Palette {
			continue
		}
		switch declared.Type {
		case "string":
			if len(declared.Options) == 0 {
				t.Errorf("%s has no palette choices", declared.Key)
			}
		case "boolean", "enum", "range":
		default:
			t.Errorf("%s is offered in the palette as a %s, which has no choice step", declared.Key, declared.Type)
		}
	}
}

func TestEverySettingOfTheShellNamesADeclaredGroupOrNone(t *testing.T) {
	t.Parallel()
	declared := map[string]bool{}
	for _, one := range settings.NewAppDeclaration().GetAppSettingGroups() {
		declared[one.ID] = true
	}
	for _, one := range settings.NewAppDeclaration().GetAppDeclaration() {
		if one.Group != "" && !declared[one.Group] {
			t.Errorf("%s names the group %q, which the shell does not declare", one.Key, one.Group)
		}
	}
}

func TestDmabufRendererSetting_ShownOnLinuxOnlyAndOffByDefault(t *testing.T) {
	t.Parallel()
	declared := findDeclaredSetting(t, "performance.disableDmabufRenderer")
	shell := manifest.Settings(settings.NewAppDeclaration().GetAppDeclaration())
	for platform, want := range map[string]bool{"linux": true, "darwin": false, "windows": false, "android": false} {
		if got := shell.IsShownOn(declared, nil, platform); got != want {
			t.Errorf("shown on %s = %v, want %v", platform, got, want)
		}
	}
	if settings.NewAppDeclaration().CreateDefaultFile().Performance.DisableDmabufRenderer {
		t.Error("the default performance turns the renderer off")
	}
}

func TestEveryEntryOfVaultDataOfTheAppDeclarationIsListed(t *testing.T) {
	declared := settings.GetVaultData(settings.NewAppDeclaration())

	if listed := vaultdata.ListEntries(declared, nil); len(listed) != len(declared) {
		t.Errorf("listed %+v of %+v: a mask of the core names files in a folder whose name has no dot", listed, declared)
	}
}
