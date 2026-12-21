package service_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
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

func TestDisconnectVault_RefusesAVaultWithANoteTheServerDoesNotHold(t *testing.T) {
	w := newWorld(t)
	w.c.Connect(t, "Test")
	w.c.WriteNote("Test", "Food/Soup.md", "carrots")
	if err := w.c.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}
	w.c.WriteNote("Test", "Food/Bread.md", "flour")
	backend := service.NewBackend(w.c.SyncDeps()).WithUnsent(syncvault.NewUnsent(w.c.NewSyncVault()))
	before := w.server.CountRequests()

	err := backend.Vaults.DisconnectVault(t.Context(), "Test")

	if !errors.Is(err, vaultlink.ErrUnsent) {
		t.Errorf("error = %v, want the changes not on the server", err)
	}
	if after := w.server.CountRequests(); after != before {
		t.Errorf("the server got %d requests, want none", after-before)
	}
	if vaults := listVaults(t, backend); len(vaults) != 1 || vaults[0].State != api.StateConnected {
		t.Errorf("vaults = %+v, want Test still connected", vaults)
	}
}

func TestDisconnectVault_RefusesAVaultThatIsNotSyncedAndASharedFolder(t *testing.T) {
	w := newWorld(t)
	owner, reader := w.c, synctest.NewReaderComputer(t, w.server, w.clock, "Reader")
	owner.Connect(t, "Test")
	received := receiveFood(t, owner, reader)
	backend := service.NewBackend(reader.SyncDeps()).WithUnsent(syncvault.NewUnsent(reader.NewSyncVault()))

	unsyncedErr := backend.Vaults.DisconnectVault(t.Context(), "Reader")
	receivedErr := backend.Vaults.DisconnectVault(t.Context(), received)

	if !errors.Is(unsyncedErr, share.ErrNotConnected) {
		t.Errorf("a vault that is not synced: error = %v, want the vault not connected", unsyncedErr)
	}
	if !errors.Is(receivedErr, share.ErrReceivedStop) {
		t.Errorf("a shared folder: error = %v, want it left instead", receivedErr)
	}
}
