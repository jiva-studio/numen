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

func TestGetStartingFolderOpensTheHomeFolderWhenDocumentsIsAFile(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "Documents"), []byte("a file, not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)

	if got := getStartingFolder(""); got != home {
		t.Errorf("getStartingFolder(\"\") = %q, want %q", got, home)
	}
}

// Without a home folder the dialog names no folder: a Documents folder of the working directory is not taken for
// the user's.
func TestGetStartingFolderNamesNoFolderWithoutAHome(t *testing.T) {
	here := t.TempDir()
	if err := os.Mkdir(filepath.Join(here, "Documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)
	t.Setenv("HOME", "")

	if got := getStartingFolder(""); got != "" {
		t.Errorf("getStartingFolder(\"\") = %q without a home, want none", got)
	}
}
