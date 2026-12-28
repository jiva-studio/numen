package service_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
)

func syncedWorld(t *testing.T) (*world, *service.Backend, api.RemoteVault) {
	t.Helper()
	w := newWorld(t)
	w.c.Connect(t, "Test")
	w.c.WriteNote("Test", "Food/Soup.md", "carrots")
	if err := w.c.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}
	backend := service.NewBackend(w.c.SyncDeps())
	return w, backend, listRemote(t, backend)[0]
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
	_, backend, remote := syncedWorld(t)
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

func TestStopSyncingVault_DeletingTheCloudCopyRemovesTheVaultFromTheCloudAndKeepsTheFiles(t *testing.T) {
	w, backend, remote := syncedWorld(t)
	if err := w.c.CreateShare(t.Context(), "Test", "Food"); err != nil {
		t.Fatal(err)
	}

	_, err := backend.Vaults.StopSyncingVault(t.Context(), api.StopSyncingVaultRequest{VaultID: "Test", DeleteCloudCopy: true})

	if err != nil {
		t.Fatal(err)
	}
	if got, ok := w.c.ReadNote("Test", "Food/Soup.md"); !ok || got != "carrots" {
		t.Errorf("note = %q (there: %v), want it kept", got, ok)
	}
	if vaults := listVaults(t, backend); vaults[0].State != api.StateNotConnected {
		t.Errorf("state = %q, want not connected", vaults[0].State)
	}
	if listed := listRemote(t, backend); len(listed) != 0 {
		t.Errorf("remote = %+v, want the vault gone", listed)
	}
	usage, err := w.c.Cloud.GetVaultUsage(t.Context())
	if err != nil || len(usage) != 0 {
		t.Errorf("server usage = %v, %v, want none: the vault %s is deleted", usage, err, remote.RemoteID)
	}
	if err := w.c.Sync(t.Context(), "Test"); !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("sync error = %v, want the vault not connected", err)
	}
}
