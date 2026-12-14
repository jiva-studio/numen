package settings_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestLaunchRulesAccepted(t *testing.T) {
	declared := manifest.Setting{Key: "launch.rules", Type: manifest.SettingTypeLaunchRules}
	rules := []any{
		map[string]any{"id": "ubuntu-unprivileged-userns", "enabled": false},
		map[string]any{
			"id":          "wayland-off",
			"description": "Draw through X11",
			"when":        []any{map[string]any{"os": "linux"}},
			"set":         map[string]any{"GDK_BACKEND": "x11"},
		},
	}
	if err := settings.CheckDeclared(declared, nil, rules); err != nil {
		t.Fatalf("the rules were refused: %v", err)
	}
}

func TestLaunchRulesRefused(t *testing.T) {
	declared := manifest.Setting{Key: "launch.rules", Type: manifest.SettingTypeLaunchRules}
	for name, value := range map[string]any{
		"object":           map[string]any{"id": "a"},
		"text rule":        []any{"a"},
		"id missing":       []any{map[string]any{"enabled": false}},
		"id empty":         []any{map[string]any{"id": ""}},
		"enabled text":     []any{map[string]any{"id": "a", "enabled": "no"}},
		"description list": []any{map[string]any{"id": "a", "description": []any{}}},
		"when object":      []any{map[string]any{"id": "a", "when": map[string]any{"os": "linux"}}},
		"condition text":   []any{map[string]any{"id": "a", "when": []any{"linux"}}},
		"set list":         []any{map[string]any{"id": "a", "set": []any{"A=1"}}},
		"variable number":  []any{map[string]any{"id": "a", "set": map[string]any{"A": 1.0}}},
	} {
		if err := settings.CheckDeclared(declared, nil, value); !errors.Is(err, settings.ErrWrongType) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	twice := []any{map[string]any{"id": "a"}, map[string]any{"id": "a"}}
	if err := settings.CheckDeclared(declared, nil, twice); !errors.Is(err, settings.ErrInvalidListItem) {
		t.Errorf("a rule listed twice gave %v", err)
	}
}
