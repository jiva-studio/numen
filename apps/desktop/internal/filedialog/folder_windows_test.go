package filedialog

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestGetStartingFolderOpensTheDocumentsFolderNotTheWorkingDirectory(t *testing.T) {
	documents, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		t.Fatal(err)
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(system)

	got := getStartingFolder("")
	if got != documents || strings.EqualFold(got, system) {
		t.Errorf("getStartingFolder(\"\") = %q, want %q", got, documents)
	}
}
