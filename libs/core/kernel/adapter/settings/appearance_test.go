package settings_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
)

func TestTabsPositionDefaultsToTop(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`{"app":{"appearance":{"mode":"dark"}}}`,
		`{"app":{"appearance":{"tabsPosition":"side"}}}`,
	} {
		cfg, err := openAt(write(t, body))
		if err != nil {
			t.Fatal(err)
		}
		if position, _ := settings.NewValues(&cfg).GetValue("app", "appearance", "tabsPosition"); position != "top" {
			t.Errorf("tabsPosition in %s is %q, want top", body, position)
		}
	}
}

func TestScales_AcceptBothBounds(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, `{"app":{"appearance":{"interfaceScale":0.8,"textScale":1.75}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Appearance.InterfaceScale != 0.8 || cfg.Appearance.TextScale != 1.75 {
		t.Errorf("the appearance is %+v", cfg.Appearance)
	}
}

func TestInterfaceScale_FallsBackToTheDesktopScale(t *testing.T) {
	for _, one := range []struct {
		name    string
		desktop string
		body    string
		want    float64
	}{
		{"no scale in the file", "1.5", `{}`, 1.5},
		{"only the text scale in the file", "1.5", `{"app":{"appearance":{"textScale":1.25}}}`, 1.5},
		{"the interface scale in the file", "1.5", `{"app":{"appearance":{"interfaceScale":1.25}}}`, 1.25},
		{"a desktop scale out of bounds", "3", `{}`, 1},
	} {
		t.Run(one.name, func(t *testing.T) {
			t.Setenv("GDK_DPI_SCALE", one.desktop)
			cfg, err := openAt(write(t, one.body))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Appearance.InterfaceScale != one.want {
				t.Errorf("the interface scale is %v, want %v", cfg.Appearance.InterfaceScale, one.want)
			}
		})
	}
}
