package syncvault_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
)

// stoppingOpener answers the open of a vault with isOpen and err; with started set it waits for the end of the context
// of the pass first, and then runs onStop.
type stoppingOpener struct {
	started chan struct{}
	onStop  func()
	isOpen  bool
	err     error
}

func (o stoppingOpener) Execute(ctx context.Context, _ domain.VaultID, _ vaultlink.Link) (ports.OpenedVault, bool, error) {
	if o.started != nil {
		close(o.started)
		<-ctx.Done()
	}
	if o.onStop != nil {
		o.onStop()
	}
	return ports.OpenedVault{}, o.isOpen, o.err
}

type countedReceived struct{ calls int }

func (r *countedReceived) Execute(context.Context, domain.VaultID) error {
	r.calls++
	return nil
}

func newLinkedVault(t *testing.T, link vaultlink.Link) (*hoststore.Links, *storetest.Host, domain.VaultID) {
	t.Helper()
	const id domain.VaultID = "notes"
	host := storetest.NewHost(id)
	links := hoststore.NewLinks(hoststore.New(host))
	if link.RemoteVaultID != "" {
		if err := links.WriteLink(t.Context(), id, link); err != nil {
			t.Fatal(err)
		}
	}
	return links, host, id
}

func TestSyncVault_ReturnsErrNotConnectedForAVaultWithoutALink(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{})
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host})

	if err := uc.Execute(t.Context(), id); !errors.Is(err, syncvault.ErrNotConnected) {
		t.Errorf("Execute() = %v, want ErrNotConnected", err)
	}
	if len(host.PutLists) != 0 {
		t.Errorf("the host was told of the files of %v, want of no vault", host.PutLists)
	}
}

func TestSyncVault_PassesOverAReceivedShareWithTheStepOfReceivedShares(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00", Kind: vaultlink.KindReceived})
	received := &countedReceived{}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host, Steps: syncvault.Steps{Received: received}})

	if err := uc.Execute(t.Context(), id); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if received.calls != 1 {
		t.Errorf("the step of received shares ran %d times, want 1", received.calls)
	}
	if !slices.Equal(host.PutLists, []domain.VaultID{id}) {
		t.Errorf("the host was told of the files of %v, want of %s", host.PutLists, id)
	}
}

func TestSyncVault_TellsTheHostOfAConnectedVaultBeforeItsFirstStep(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	errOffline := errors.New("the server is away")
	var told []domain.VaultID
	opener := stoppingOpener{onStop: func() { told = slices.Clone(host.PutLists) }, err: errOffline}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host, Steps: syncvault.Steps{Open: opener}})

	if err := uc.Execute(t.Context(), id); !errors.Is(err, errOffline) {
		t.Fatalf("Execute() = %v, want the error of the open", err)
	}

	if !slices.Equal(told, []domain.VaultID{id}) {
		t.Errorf("the host was told of the files of %v before the open, want of %s", told, id)
	}
}

func TestSyncVault_EndsThePassWhenTheVaultDoesNotOpen(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host, Steps: syncvault.Steps{Open: stoppingOpener{isOpen: false}}})

	if err := uc.Execute(t.Context(), id); err != nil {
		t.Errorf("Execute() = %v, want nil for a pass that ends at the open", err)
	}
}

func TestSyncVault_ReturnsTheErrorOfTheOpenOfTheVault(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	errOpen := errors.New("open failed")
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host, Steps: syncvault.Steps{Open: stoppingOpener{isOpen: true, err: errOpen}}})

	err := uc.Execute(t.Context(), id)

	if !errors.Is(err, errOpen) || errors.Is(err, ports.ErrPassCanceled) {
		t.Errorf("Execute() = %v, want the error of the open", err)
	}
}

func TestSyncVault_ReturnsNilForACanceledPassThatEndedWithoutAnError(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	opener := stoppingOpener{started: make(chan struct{}), isOpen: false}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host, Steps: syncvault.Steps{Open: opener}})
	ended := make(chan error, 1)
	go func() { ended <- uc.Execute(t.Context(), id) }()
	<-opener.started

	unlock, err := links.CancelAndLock(t.Context(), id)
	if err != nil {
		t.Fatalf("CancelAndLock() = %v", err)
	}
	unlock()

	if err := <-ended; err != nil {
		t.Errorf("Execute() = %v, want nil: the pass ended without an error", err)
	}
}

func TestSyncVault_ReturnsTheErrorOfItsContextWhenItEndsAfterThePassWasCanceled(t *testing.T) {
	t.Parallel()
	links, host, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opener := stoppingOpener{started: make(chan struct{}), onStop: cancel, isOpen: false, err: context.Canceled}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Host: host, Steps: syncvault.Steps{Open: opener}})
	ended := make(chan error, 1)
	go func() { ended <- uc.Execute(ctx, id) }()
	<-opener.started

	unlock, err := links.CancelAndLock(t.Context(), id)
	if err != nil {
		t.Fatalf("CancelAndLock() = %v", err)
	}
	unlock()

	if err := <-ended; !errors.Is(err, context.Canceled) || errors.Is(err, ports.ErrPassCanceled) {
		t.Errorf("Execute() = %v, want the error of its context and not ErrPassCanceled", err)
	}
}
