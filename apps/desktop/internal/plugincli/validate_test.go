package plugincli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidate_ManifestFilePath(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "manifest.json")
	manifest := `{"id":"md.numen.sample","name":"Sample","version":"1.0.0","protocol":1,"targets":["desktop.editor"],"contributes":{"feature":"Sample","category":"views"}}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	issues, err := Validate(manifestPath)
	if err != nil {
		t.Fatalf("Validate(manifestPath) = %v, want nil", err)
	}
	if len(issues) != 0 {
		t.Errorf("Validate(manifestPath) issues = %v, want none", issues)
	}
}
