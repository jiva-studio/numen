package container

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

func TestAPluginCommandOfTheCommandLineCallsThroughTheRowsOfItsPlugin(t *testing.T) {
	cfg, _ := openRowsInstallation(t)
	cfg.IndexPath = indexfile.GetPath(t)
	cfg.RegistryPath = filepath.Join(t.TempDir(), "vaults.json")
	v := vaulttest.NewVault(t, map[string]string{"Lecture.md": "# Lecture\n"})
	testsupport.SaveVaults(t, cfg.RegistryPath, v)
	openWork := newCLIPluginWork(cfg.buildPluginInstall(), cfg.Execution, cfg.buildSettingsWiring(), &cliRun{tasks: run.NewTasks()})

	closeWork, err := openCLIPluginWork(openWork, t.Context(), v, getRunningExecution(cfg.Execution, cfg.SafeMode).Runtime.Listing, indexPlanOf(cfg).ChunkPolicy, cfg.buildVaultWiring())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := closeWork(); err != nil {
			t.Error(err)
		}
	})

	calls := cfg.Endpoints.Endpoint.GetModelCalls()
	if calls == nil {
		t.Fatal("a plugin of a command line run has no connection to call: every call answers no connection")
	}
	_, err = calls.Call(t.Context(), rowsPlugin, modelcall.Request{Operation: "llm.complete"}, func([]byte) error { return nil })
	var failed *connection.AllFailedError
	if !errors.As(err, &failed) || len(failed.Failures) != 3 {
		t.Errorf("err = %v, want the three rows of the plugin tried", err)
	}
}
