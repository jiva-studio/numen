package container_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// Reading a vault is work, and work is one entry in the list of operations. Each
// pass removes its entry when it ends, so a fully read vault reports no operations.
func TestAVaultReportsNoOperationsOnceItIsRead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    indexfile.GetPath(t),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	}, nil)
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(root, "alpha", false); err != nil {
		t.Fatal(err)
	}
	installation, err := cfg.OpenWindow(cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, t.Context(), container.WindowRequest{Vault: getVaultToShow(t, cfg.Config), Out: os.Stderr})
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, installation)

	server := httptest.NewServer(installation.NewHandler(http.NotFoundHandler(), numenv1connect.WindowServiceName))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client := numenv1connect.NewWindowServiceClient(server.Client(), server.URL)
	tasks, err := client.WatchTasks(ctx, connect.NewRequest(&v1.WatchTasksRequest{WindowId: "editor"}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, tasks)
	for tasks.Receive() {
		if len(tasks.Msg().GetTasks()) == 0 {
			return
		}
	}
	t.Fatalf("task stream ended before the work finished: %v", tasks.Err())
}

func getVaultToShow(t *testing.T, cfg container.Config) domain.Vault {
	t.Helper()
	toShow, err := cfg.OpenVaultToShow()
	if err != nil {
		t.Fatal(err)
	}
	shown, err := toShow.Execute("")
	if err != nil {
		t.Fatal(err)
	}
	return shown
}
