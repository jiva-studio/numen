package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
)

// A host that links the plugin into its own binary, as the phone does, gives the data folder at registration and sets
// none in the environment of the process.
func TestALinkedSyncKeepsItsChoicesInTheFolderOfItsRegistration(t *testing.T) {
	processDir, grantedDir := t.TempDir(), t.TempDir()
	t.Setenv(cache.EnvDataDir, processDir)
	app := NewApp()
	vars := map[string]string{hostcall.HostPortEnv: "1", hostcall.PluginTokenEnv: "sync-token", cache.EnvDataDir: grantedDir}
	if _, err := server.NewLinkedHandler(vars, app.Mount); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.runtime.stop)

	if err := app.runtime.choices.GetChoices("https://sync.example").Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(grantedDir, "choices.json")); err != nil {
		t.Errorf("the choices are not in the folder of the registration: %v", err)
	}
	if entries, err := os.ReadDir(processDir); err != nil || len(entries) != 0 {
		t.Errorf("the folder of the process environment holds %v, %v, want nothing", entries, err)
	}
}
