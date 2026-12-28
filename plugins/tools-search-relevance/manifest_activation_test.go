package searchrelevance

import (
	"encoding/json"
	"testing"
)

// The plugin wakes when an indexing pass changed the index, whatever its settings, and on no other event.
func TestManifestActivatesOnIndexChanges(t *testing.T) {
	var manifest struct {
		ActivationEvents []struct {
			Event string `json:"event"`
			When  string `json:"when"`
		} `json:"activationEvents"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if got := manifest.ActivationEvents; len(got) != 1 || got[0].Event != "onIndexChanged" || got[0].When != "" {
		t.Errorf("the activation events are %+v, want onIndexChanged alone", manifest.ActivationEvents)
	}
}
