package settings_test

import (
	"encoding/json"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestCheckKeybindings(t *testing.T) {
	t.Parallel()
	declared := manifest.Setting{Key: "shortcuts.bindings", Type: manifest.SettingTypeKeybindings}
	for name, example := range map[string]struct {
		body    string
		isValid bool
	}{
		"empty":                 {`[]`, true},
		"remove":                {`[{"owner":"app","command":"app:vault.search","key":""}]`, true},
		"plugin":                {`[{"owner":"org.example","command":"org.example:open","key":"mod+f1","when":"target.isNote"}]`, true},
		"arguments":             {`[{"owner":"app","command":"app:file.open","key":"mod+g","values":{"placement":"split"}}]`, true},
		"wrong argument":        {`[{"owner":"app","command":"app:file.open","key":"mod+g","values":{"placement":"floating"}}]`, false},
		"missing key":           {`[{"owner":"app","command":"app:vault.search"}]`, false},
		"bad removal condition": {`[{"owner":"app","command":"app:vault.search","key":"","when":"&&"}]`, false},
		"bad chord":             {`[{"owner":"app","command":"app:vault.search","key":"mod+shift"}]`, false},
		"bad condition":         {`[{"owner":"app","command":"app:vault.search","key":"mod+k","when":"&&"}]`, false},
		"relative command":      {`[{"owner":"app","command":"search","key":"mod+k"}]`, false},
		"missing owner":         {`[{"command":"app:vault.search","key":"mod+k"}]`, false},
		"wrong type":            {`{}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var value any
			if err := json.Unmarshal([]byte(example.body), &value); err != nil {
				t.Fatal(err)
			}
			if err := settings.CheckDeclared(declared, nil, value); (err == nil) != example.isValid {
				t.Fatalf("validation of %s = %v, expected valid = %v", example.body, err, example.isValid)
			}
		})
	}
}
