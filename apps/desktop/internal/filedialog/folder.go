package filedialog

import (
	"os"
	"path/filepath"
)

// getStartingFolder returns the folder a dialog opens at: startingAt when the caller names one, else the
// user's documents folder, else the home folder.
// A dialog given no folder opens at the working directory on Windows, which is System32 for a packaged app.
func getStartingFolder(startingAt string) string {
	if startingAt != "" {
		return startingAt
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	if documents := getDocumentsFolder(home); isFolder(documents) {
		return documents
	}
	return home
}

func isFolder(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func getHomeDocumentsFolder(home string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Documents")
}
