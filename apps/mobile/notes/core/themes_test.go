package core_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const draculaTheme = "plugin:md.numen.themes.presets/dracula"

func listThemeNames(t *testing.T, p *phone) (names []string, applied string) {
	t.Helper()
	answer := p.ask(t, numenv1connect.ThemeServiceListThemesProcedure, map[string]any{})
	themes, _ := answer["themes"].([]any)
	for _, one := range themes {
		entry, _ := one.(map[string]any)
		names = append(names, asString(t, entry["name"]))
	}
	applied, _ = answer["appliedTheme"].(string)
	return names, applied
}

func TestThePhoneListsTheThemesOfThePresetThemesPlugin(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	names, _ := listThemeNames(t, p)

	for _, want := range []string{"preset:numen", draculaTheme, "plugin:md.numen.themes.presets/solarized"} {
		if !slices.Contains(names, want) {
			t.Errorf("themes = %v, want %s among them", names, want)
		}
	}
}

func TestThePhoneReadsTheStylesheetOfAPluginTheme(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	answer := p.ask(t, numenv1connect.ThemeServiceReadThemeProcedure, map[string]any{"name": draculaTheme})

	if css, _ := answer["css"].(string); !strings.Contains(css, "--numen-surface") {
		t.Errorf("the Dracula stylesheet is %q, want the tokens of the theme", css)
	}
}

func TestThePhoneKeepsTheThemeChosenAfterARestart(t *testing.T) {
	dir := t.TempDir()
	first := startPhone(t, dir, newMemoryKeyVault())
	first.ask(t, numenv1connect.ThemeServiceWriteAppearanceProcedure, map[string]any{"name": draculaTheme, "mode": "MODE_SYSTEM"})
	http.DefaultClient.CloseIdleConnections()
	if err := first.core.Stop(); err != nil {
		t.Fatal(err)
	}

	again := startPhone(t, dir, newMemoryKeyVault())

	if _, applied := listThemeNames(t, again); applied != draculaTheme {
		t.Errorf("applied theme after a restart = %q, want %s", applied, draculaTheme)
	}
}
