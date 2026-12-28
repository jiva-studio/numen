package downloader

import (
	"encoding/json"
	"slices"
	"testing"
)

const automaticCaptions = "downloadCaptionsAutomatically"

// The plugin wakes on a change of a link note while Download captions automatically is on, and the setting is off by default.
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

	want := []activationEvent{{Event: "onFilesChanged:note:link", When: "config." + manifest.ID + "." + automaticCaptions + " == true"}}
	if !slices.Equal(manifest.ActivationEvents, want) {
		t.Errorf("the activation events are %+v, want %+v", manifest.ActivationEvents, want)
	}
	for _, setting := range manifest.Settings {
		if setting.Key != automaticCaptions {
			continue
		}
		if setting.Type != "boolean" || setting.Default != false {
			t.Errorf("the setting is %+v, want a boolean that is off by default", setting)
		}
		return
	}
	t.Errorf("the settings have no %s", automaticCaptions)
}
