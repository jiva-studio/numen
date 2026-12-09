package app

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

// pluginLifecycleCall is a call of the methods Suspend and Resume a plugin answers, which only the phone sends.
var pluginLifecycleCall = regexp.MustCompile(`["'](Suspend|Resume)["']`)

// TestTheDesktopNeverSuspendsThePlugins guards that a hidden or minimized window keeps the sync running: the desktop
// asks no plugin to Suspend or Resume.
func TestTheDesktopNeverSuspendsThePlugins(t *testing.T) {
	desktop := os.DirFS("..")
	err := fs.WalkDir(desktop, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "node_modules" || entry.Name() == "dist" || entry.Name() == "build") {
			return fs.SkipDir
		}
		if entry.IsDir() || strings.HasSuffix(name, "_test.go") || !isSource(name) {
			return nil
		}
		text, err := fs.ReadFile(desktop, name)
		if err != nil {
			return err
		}
		if found := pluginLifecycleCall.Find(text); found != nil {
			t.Errorf("%s calls %s: a desktop window that is hidden or minimized must keep the sync running", name, found)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isSource(name string) bool {
	switch path.Ext(name) {
	case ".go", ".ts", ".vue":
		return !strings.HasSuffix(name, ".test.ts")
	}
	return false
}
