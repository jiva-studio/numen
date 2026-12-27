package theme_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
)

func TestSplitNameReadsAPresetAndAnOwnTheme(t *testing.T) {
	for _, c := range []struct {
		name   string
		origin theme.Origin
		title  string
	}{
		{"preset:numen", theme.Preset, "numen"},
		{"mine:Late evening", theme.Mine, "Late evening"},
	} {
		origin, title, err := theme.SplitName(c.name)
		if err != nil || origin != c.origin || title != c.title {
			t.Errorf("SplitName(%q) = %q, %q, %v, want %q, %q", c.name, origin, title, err, c.origin, c.title)
		}
		if got := theme.GetName(origin, title); got != c.name {
			t.Errorf("GetName(%q, %q) = %q, want %q", origin, title, got, c.name)
		}
	}
}

func TestSplitNameRefusesEveryOtherName(t *testing.T) {
	for _, name := range []string{
		"", "numen", "other:numen", "plugin:night", "plugin:org.example.themes/night",
		"mine:", "mine:.", "mine:..", "mine:../numen", `mine:..\numen`, "mine:a/b", "mine:a\x00b", "preset:/etc/passwd",
	} {
		if origin, title, err := theme.SplitName(name); !errors.Is(err, theme.ErrNoTheme) || origin != "" || title != "" {
			t.Errorf("SplitName(%q) = %q, %q, %v, want ErrNoTheme", name, origin, title, err)
		}
	}
}

func TestSplitPluginName(t *testing.T) {
	name := theme.BuildPluginName("org.example.themes", "night")
	if name != "plugin:org.example.themes/night" {
		t.Errorf("BuildPluginName = %q", name)
	}
	if pluginID, themeID, isValid := theme.SplitPluginName(name); !isValid || pluginID != "org.example.themes" || themeID != "night" {
		t.Errorf("SplitPluginName(%q) = %q, %q, %v", name, pluginID, themeID, isValid)
	}
	for _, name := range []string{"plugin:", "plugin:org.example.themes", "plugin:org.example.themes/", "plugin:/night"} {
		if _, _, isValid := theme.SplitPluginName(name); isValid {
			t.Errorf("SplitPluginName(%q) is valid", name)
		}
	}
}
