package ocr

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

func TestManifestActivatesOnlyInAutomaticModes(t *testing.T) {
	type activationEvent struct {
		Event string `json:"event"`
		When  string `json:"when"`
	}
	var manifest struct {
		ID               string            `json:"id"`
		ActivationEvents []activationEvent `json:"activationEvents"`
		Settings         []struct {
			Key     string `json:"key"`
			Type    string `json:"type"`
			Default any    `json:"default"`
			Options []struct {
				Value string `json:"value"`
			} `json:"options"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}

	when := "config." + manifest.ID + "." + settings.SettingRecognizeMode + " in ['whenNoTextLayer', 'always']"
	var want []activationEvent
	for _, contentType := range []string{"application/pdf", "image/png", "image/jpeg", "image/gif", "image/webp"} {
		want = append(want, activationEvent{Event: "onFilesChanged:" + contentType, When: when})
	}
	if !slices.Equal(manifest.ActivationEvents, want) {
		t.Errorf("the activation events are %+v, want %+v", manifest.ActivationEvents, want)
	}
	for _, setting := range manifest.Settings {
		if setting.Key != settings.SettingRecognizeMode {
			continue
		}
		var modes []string
		for _, option := range setting.Options {
			modes = append(modes, option.Value)
		}
		if setting.Type != "enum" || setting.Default != "off" || !slices.Equal(modes, []string{"off", "whenNoTextLayer", "always"}) {
			t.Errorf("the setting is %+v, want three modes with off as the default", setting)
		}
		return
	}
	t.Errorf("the settings have no %s", settings.SettingRecognizeMode)
}
