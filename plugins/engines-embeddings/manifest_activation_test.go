package embeddings

import (
	"encoding/json"
	"testing"
)

// The plugin starts when the core asks for vectors and wakes on no event of the index.
func TestManifestActivatesOnNoEvent(t *testing.T) {
	var manifest struct {
		ActivationEvents []struct {
			Event string `json:"event"`
			When  string `json:"when"`
		} `json:"activationEvents"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.ActivationEvents) != 0 {
		t.Errorf("the activation events are %+v, want none", manifest.ActivationEvents)
	}
}
