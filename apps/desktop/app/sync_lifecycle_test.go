package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// pluginLifecycleCall is a call of the methods Suspend and Resume a plugin answers, which only the phone sends.
var pluginLifecycleCall = regexp.MustCompile(`["'](Suspend|Resume)["']`)

// TestTheDesktopNeverSuspendsThePlugins guards that a hidden or minimized window keeps the sync running: the desktop
// asks no plugin to Suspend or Resume.
func TestTheDesktopNeverSuspendsThePlugins(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "node_modules" || entry.Name() == "dist" || entry.Name() == "build") {
			return filepath.SkipDir
		}
		if entry.IsDir() || strings.HasSuffix(path, "_test.go") || !isSource(path) {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if found := pluginLifecycleCall.Find(text); found != nil {
			t.Errorf("%s calls %s: a desktop window that is hidden or minimized must keep the sync running", path, found)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isSource(path string) bool {
	switch filepath.Ext(path) {
	case ".go", ".ts", ".vue":
		return !strings.HasSuffix(path, ".test.ts")
	}
	return false
}
