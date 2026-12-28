package taxonomy

import (
	"encoding/json"
	"slices"
	"testing"
)

type activationEvent struct {
	Event string `json:"event"`
	When  string `json:"when"`
}

// The plugin wakes on every change of a note, whatever its settings, and on no other file.
func TestManifestActivatesOnFileChanges(t *testing.T) {
	var manifest struct {
		ActivationEvents []activationEvent `json:"activationEvents"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if want := []activationEvent{{Event: "onFilesChanged:text/markdown"}}; !slices.Equal(manifest.ActivationEvents, want) {
		t.Errorf("the activation events are %+v, want %+v", manifest.ActivationEvents, want)
	}
}
