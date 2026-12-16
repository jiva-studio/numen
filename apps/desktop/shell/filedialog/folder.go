package filedialog

import (
	"os"
	"path/filepath"
)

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
