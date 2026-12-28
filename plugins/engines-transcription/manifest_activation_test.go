package transcription

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
)

// The plugin wakes on a change of a file of exactly the types its decoder reads while Transcribe automatically is on, and the setting is off by default.
func TestManifestActivatesOnlyWhileTheSwitchIsOn(t *testing.T) {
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
		} `json:"settings"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}

	when := "config." + manifest.ID + "." + feed.SettingAutomatic + " == true"
	var want []activationEvent
	for _, contentType := range listContentTypes() {
		want = append(want, activationEvent{Event: "onFilesChanged:" + contentType, When: when})
	}
	if !slices.Equal(manifest.ActivationEvents, want) {
		t.Errorf("the activation events are %+v, want %+v", manifest.ActivationEvents, want)
	}
	for _, setting := range manifest.Settings {
		if setting.Key != feed.SettingAutomatic {
			continue
		}
		if setting.Type != "boolean" || setting.Default != false {
			t.Errorf("the setting is %+v, want a boolean that is off by default", setting)
		}
		return
	}
	t.Errorf("the settings have no %s", feed.SettingAutomatic)
}
