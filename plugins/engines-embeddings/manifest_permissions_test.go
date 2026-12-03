package embeddings

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestManifestDeclaresTheDependencyFetchPermission(t *testing.T) {
	var manifest struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	want := []string{"dependency:fetch", "index:read", "vault:read"}
	got := slices.Clone(manifest.Permissions)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the permissions are %v, want %v", manifest.Permissions, want)
	}
}
