package container

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestThePagesLoadOnlyThePluginsThatDeclareAFrontend(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	manifests := map[string]string{
		"server": `{"id": "md.numen.server", "name": "Server", "version": "1.0.0", "targets": ["desktop.notes"],
			"backend": {"entrypoint": "bin/server"}}`,
		"view": `{"id": "md.numen.view", "name": "View", "version": "1.0.0", "targets": ["desktop.notes"],
			"frontend": {}}`,
	}
	for dir, manifest := range manifests {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := NewTestInstallation(Config{}, newPluginHost(t, "desktop.notes", root))

	if got := cfg.Execution.Runtime.Manifests.ListFrontendPluginIDs(); !slices.Equal(got, []string{"md.numen.view"}) {
		t.Fatalf("ListFrontendPluginIDs() = %v, want [md.numen.view]", got)
	}
}
