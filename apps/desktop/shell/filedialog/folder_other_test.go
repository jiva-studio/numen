//go:build !windows

package filedialog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetStartingFolderOpensTheDocumentsFolder(t *testing.T) {
	home := t.TempDir()
	documents := filepath.Join(home, "Documents")
	if err := os.Mkdir(documents, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)

	if got := getStartingFolder(""); got != documents {
		t.Errorf("getStartingFolder(\"\") = %q, want %q", got, documents)
	}
}

func TestGetStartingFolderOpensTheHomeFolderWithoutDocuments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if got := getStartingFolder(""); got != home {
		t.Errorf("getStartingFolder(\"\") = %q, want %q", got, home)
	}
}
