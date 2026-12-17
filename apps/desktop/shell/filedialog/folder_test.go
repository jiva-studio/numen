package filedialog

import "testing"

func TestGetStartingFolderKeepsTheFolderTheCallerNames(t *testing.T) {
	named := t.TempDir()
	if got := getStartingFolder(named); got != named {
		t.Errorf("getStartingFolder(%q) = %q, want it unchanged", named, got)
	}
}
