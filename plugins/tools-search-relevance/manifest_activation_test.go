package searchrelevance

import (
	"encoding/json"
	"testing"
)

// The feed and incoming manual floors share the file change notification.
func TestManifestActivatesOnFileChanges(t *testing.T) {
	var manifest struct {
		ActivationEvents []struct {
			Event string `json:"event"`
			When  string `json:"when"`
		} `json:"activationEvents"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	want := []string{"onFilesChanged"}
	if len(manifest.ActivationEvents) != len(want) {
		t.Fatalf("the activation events are %+v, want %v", manifest.ActivationEvents, want)
	}
	for n, got := range manifest.ActivationEvents {
		if got.Event != want[n] || got.When != "" {
			t.Errorf("activation event %d is %+v, want %s without a condition", n, got, want[n])
		}
	}
}
