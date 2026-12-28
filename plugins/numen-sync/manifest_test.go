package sync_test

import (
	"encoding/json"
	"slices"
	"testing"

	numensync "github.com/jiva-studio/numen/plugins/numen-sync"
)

func TestManifestTargetsTheEditorAndThePhone(t *testing.T) {
	var manifest struct {
		Targets []string `json:"targets"`
	}
	if err := json.Unmarshal(numensync.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"desktop.notes", "mobile.notes"} {
		if !slices.Contains(manifest.Targets, want) {
			t.Errorf("targets = %v, want %s among them", manifest.Targets, want)
		}
	}
}

func TestManifestDeclaresTheFilesItProvides(t *testing.T) {
	var manifest struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := json.Unmarshal(numensync.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(manifest.Capabilities, "files.provider") {
		t.Errorf("capabilities = %v, want files.provider among them", manifest.Capabilities)
	}
}

// The plugin wakes on every change of every file, whatever its settings.
func TestManifestActivatesOnEveryFileChange(t *testing.T) {
	type activationEvent struct {
		Event string `json:"event"`
		When  string `json:"when"`
	}
	var manifest struct {
		ActivationEvents []activationEvent `json:"activationEvents"`
	}
	if err := json.Unmarshal(numensync.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if want := []activationEvent{{Event: "onFilesChanged"}}; !slices.Equal(manifest.ActivationEvents, want) {
		t.Errorf("the activation events are %+v, want %+v", manifest.ActivationEvents, want)
	}
}

func TestManifestDownloadsBigFilesOnDemandByDefault(t *testing.T) {
	var manifest struct {
		Settings []struct {
			Key     string `json:"key"`
			Type    string `json:"type"`
			Title   string `json:"title"`
			Default any    `json:"default"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(numensync.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, setting := range manifest.Settings {
		if setting.Key != "downloadOnDemand" {
			continue
		}
		if setting.Type != "boolean" || setting.Default != true || setting.Title != "setting.downloadOnDemand" {
			t.Errorf("setting = %+v, want a boolean titled setting.downloadOnDemand, on by default", setting)
		}
		return
	}
	t.Error("settings have no downloadOnDemand")
}
