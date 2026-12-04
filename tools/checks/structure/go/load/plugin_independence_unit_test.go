package load

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetImportsReturnsErrorOnInvalidGoFile(t *testing.T) {
	root := t.TempDir()
	goodFile := filepath.Join(root, "good.go")
	if err := os.WriteFile(goodFile, []byte("package p\nimport \"fmt\"\nvar _ = fmt.Sprint\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badFile := filepath.Join(root, "z_bad.go")
	if err := os.WriteFile(badFile, []byte("not valid go"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := GetImports(root); err == nil {
		t.Error("GetImports on directory containing invalid Go file returned nil error, want parse error")
	}
}
