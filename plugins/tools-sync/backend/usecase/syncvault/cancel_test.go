package syncvault_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

type blockingOpener struct {
	started chan struct{}
	err     error
}

func (o blockingOpener) Execute(ctx context.Context, _ domain.VaultID, _ vaultlink.Link) (ports.OpenedVault, bool, error) {
	close(o.started)
	<-ctx.Done()
	if o.err != nil {
		return ports.OpenedVault{}, false, o.err
	}
	return ports.OpenedVault{}, false, ctx.Err()
}

func TestSyncVault_PreemptedPassReturnsErrPassCanceled(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "notes", nil)
	links := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := links.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	opener := blockingOpener{started: make(chan struct{}), err: errors.New("stream aborted")}
	uc := syncvault.NewSyncVault(syncvault.Deps{
		Locker: links,
		Links:  links,
		Steps:  syncvault.Steps{Open: opener},
	})

	done := make(chan error, 1)
	go func() { done <- uc.Execute(t.Context(), id) }()

	select {
	case <-opener.started:
	case <-time.After(time.Second):
		t.Fatal("pass did not start")
	}

	unlock, err := links.CancelAndLock(t.Context(), id)
	if err != nil {
		t.Fatalf("CancelAndLock() err = %v", err)
	}
	unlock()

	select {
	case err := <-done:
		if !errors.Is(err, ports.ErrPassCanceled) {
			t.Fatalf("Execute() err = %v, want ErrPassCanceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Execute() did not return after CancelAndLock")
	}
}

func TestSyncVault_ParentContextCancelIsNotMaskedAsErrPassCanceled(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "notes", nil)
	links := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	id := vault.Vault().ID
	if err := links.WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	opener := blockingOpener{started: make(chan struct{})}
	uc := syncvault.NewSyncVault(syncvault.Deps{
		Locker: links,
		Links:  links,
		Steps:  syncvault.Steps{Open: opener},
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- uc.Execute(ctx, id) }()

	select {
	case <-opener.started:
	case <-time.After(time.Second):
		t.Fatal("pass did not start")
	}
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() err = %v, want context.Canceled", err)
		}
		if errors.Is(err, ports.ErrPassCanceled) {
			t.Fatalf("Execute() err = %v, must not be ErrPassCanceled when parent ctx canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Execute() did not return after parent cancel")
	}
}
