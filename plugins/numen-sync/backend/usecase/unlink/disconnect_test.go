package unlink_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/unlink"
)

// unsentChanges answers whether a vault has unsent changes and counts the questions.
type unsentChanges struct {
	isUnsent bool
	asked    int
}

func (u *unsentChanges) HasUnsent(context.Context, domain.VaultID) (bool, error) {
	u.asked++
	return u.isUnsent, nil
}

func newLinkedVault(t *testing.T, kind string) (*hoststore.Links, domain.VaultID) {
	t.Helper()
	vault := hosttest.CreateOnDisk(t, "first", nil)
	state := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := state.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00", Kind: kind}); err != nil {
		t.Fatal(err)
	}
	return state, id
}

func newDisconnect(state *hoststore.Links, unsent *unsentChanges) *unlink.Disconnect {
	return unlink.NewDisconnect(unlink.DisconnectDeps{Links: state, Forget: state, Locker: state, Unsent: unsent, Errors: nil})
}

func TestDisconnect_CancelsTheRunningPassAndForgetsAVaultWhoseChangesAllReachedTheServer(t *testing.T) {
	state, id := newLinkedVault(t, vaultlink.KindOwn)
	passCtx, unlockPass, err := state.LockPass(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	passExited := make(chan error, 1)
	go func() {
		<-passCtx.Done()
		cause := context.Cause(passCtx)
		unlockPass()
		passExited <- cause
	}()

	err = newDisconnect(state, &unsentChanges{}).Execute(t.Context(), id)

	if err != nil {
		t.Fatal(err)
	}
	if cause := <-passExited; !errors.Is(cause, ports.ErrPassCanceled) {
		t.Errorf("pass cancel cause = %v, want ErrPassCanceled", cause)
	}
	if _, err := state.ReadLink(t.Context(), id); !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("ReadLink after the disconnection = %v, want ErrNotConnected", err)
	}
}

func TestDisconnect_KeepsTheLinkOfAVaultWithAnUnsentChange(t *testing.T) {
	state, id := newLinkedVault(t, vaultlink.KindOwn)

	err := newDisconnect(state, &unsentChanges{isUnsent: true}).Execute(t.Context(), id)

	if !errors.Is(err, vaultlink.ErrUnsent) {
		t.Errorf("error = %v, want ErrUnsent", err)
	}
	if _, err := state.ReadLink(t.Context(), id); err != nil {
		t.Errorf("the link is gone: %v", err)
	}
}

func TestDisconnect_RefusesASharedFolderAndAVaultThatIsNotSyncedWithoutReadingItsChanges(t *testing.T) {
	state, received := newLinkedVault(t, vaultlink.KindReceived)
	unsynced := hosttest.CreateOnDisk(t, "second", nil)
	unsyncedState := hoststore.NewLinks(hoststore.New(synctest.Host{Root: unsynced}))
	unsent := &unsentChanges{}

	receivedErr := newDisconnect(state, unsent).Execute(t.Context(), received)
	unsyncedErr := newDisconnect(unsyncedState, unsent).Execute(t.Context(), unsynced.Vault().ID)

	if !errors.Is(receivedErr, domainshare.ErrReceivedStop) {
		t.Errorf("a shared folder: error = %v, want it left instead", receivedErr)
	}
	if !errors.Is(unsyncedErr, domainshare.ErrNotConnected) {
		t.Errorf("a vault that is not synced: error = %v, want the vault not connected", unsyncedErr)
	}
	if unsent.asked != 0 {
		t.Errorf("the changes were read %d times, want none", unsent.asked)
	}
	if _, err := state.ReadLink(t.Context(), received); err != nil {
		t.Errorf("the link of the shared folder is gone: %v", err)
	}
}
