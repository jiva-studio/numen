package service_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
)

func TestDisconnectVault_ForgetsTheLinkAndSendsNothingToTheServer(t *testing.T) {
	w := newWorld(t)
	w.c.Connect(t, "Test")
	w.c.WriteNote("Test", "Food/Soup.md", "carrots")
	if err := w.c.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}
	backend := service.NewBackend(w.c.SyncDeps()).WithUnsent(syncvault.NewUnsent(w.c.NewSyncVault()))
	before := w.server.CountRequests()

	err := backend.Vaults.DisconnectVault(t.Context(), "Test")

	if err != nil {
		t.Fatal(err)
	}
	if after := w.server.CountRequests(); after != before {
		t.Errorf("the server got %d requests, want none", after-before)
	}
	if vaults := listVaults(t, backend); len(vaults) != 1 || vaults[0].State != api.StateNotConnected {
		t.Errorf("vaults = %+v, want Test not connected", vaults)
	}
	remote, err := backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})
	if err != nil || len(remote.Vaults) != 1 || remote.Vaults[0].IsConnected {
		t.Errorf("remote = %+v, %v, want the synced vault kept on the server and not connected", remote, err)
	}
}
