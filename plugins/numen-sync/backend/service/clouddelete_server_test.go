package service_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
)

func newSyncedBackend(t *testing.T) (*service.Backend, api.RemoteVault) {
	t.Helper()
	w := newWorld(t)
	w.c.Connect(t, "Test")
	w.c.WriteNote("Test", "Food/Soup.md", "carrots")
	if err := w.c.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}
	backend := service.NewBackend(w.c.SyncDeps())
	return backend, listRemote(t, backend)[0]
}

func listRemote(t *testing.T, backend *service.Backend) []api.RemoteVault {
	t.Helper()
	remote, err := backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return remote.Vaults
}

func TestListRemoteVaults_ListsTheSizeInTheCloudAndAVaultThatStoppedSyncing(t *testing.T) {
	backend, remote := newSyncedBackend(t)
	if remote.SizeBytes == 0 {
		t.Errorf("size = %d, want the bytes of the synced note", remote.SizeBytes)
	}

	if _, err := backend.Vaults.StopSyncingVault(t.Context(), api.StopSyncingVaultRequest{VaultID: "Test"}); err != nil {
		t.Fatal(err)
	}

	listed := listRemote(t, backend)
	if len(listed) != 1 || listed[0].IsConnected || listed[0].SizeBytes != remote.SizeBytes {
		t.Errorf("remote = %+v, want the vault kept, not connected, with the size %d", listed, remote.SizeBytes)
	}
}
