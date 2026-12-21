package account_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account"
)

func TestManifestTargetsTheEditorAndThePhone(t *testing.T) {
	var manifest struct {
		Targets []string `json:"targets"`
	}
	if err := json.Unmarshal(account.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"desktop.notes", "mobile.notes"} {
		if !slices.Contains(manifest.Targets, want) {
			t.Errorf("targets = %v, want %s among them", manifest.Targets, want)
		}
	}
}

func TestManifestRunsWithTheIdentityAndIsOnByDefault(t *testing.T) {
	var manifest struct {
		IsOffByDefault *bool `json:"isOffByDefault"`
		Backend        struct {
			Lifecycle string   `json:"lifecycle"`
			Requires  []string `json:"requires"`
		} `json:"backend"`
	}
	if err := json.Unmarshal(account.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.IsOffByDefault != nil || manifest.Backend.Lifecycle != "persistent" || !slices.Equal(manifest.Backend.Requires, []string{"identity"}) {
		t.Errorf("manifest = %+v, want a persistent backend that requires the identity and no isOffByDefault", manifest)
	}
}
