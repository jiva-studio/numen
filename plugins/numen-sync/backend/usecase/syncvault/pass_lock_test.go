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

// fileLists records the vaults a file list was put for.
type fileLists struct {
	syncvault.Reporter
	putFor []domain.VaultID
	err    error
}

func (l *fileLists) PutFileList(_ context.Context, id domain.VaultID) error {
	l.putFor = append(l.putFor, id)
	return l.err
}

func newLinkedVault(t *testing.T, link vaultlink.Link) (*hoststore.Links, domain.VaultID) {
	t.Helper()
	const id domain.VaultID = "notes"
	links := hoststore.NewLinks(hoststore.New(storetest.NewHost(id)))
	if link.RemoteVaultID != "" {
		if err := links.WriteLink(t.Context(), id, link); err != nil {
			t.Fatal(err)
		}
	}
	return links, id
}

func TestSyncVault_ReturnsErrNotConnectedForAVaultWithoutALink(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{})
	lists := &fileLists{}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Reports: lists}})

	if err := uc.Execute(t.Context(), id); !errors.Is(err, syncvault.ErrNotConnected) {
		t.Errorf("Execute() = %v, want ErrNotConnected", err)
	}
	if len(lists.putFor) != 0 {
		t.Errorf("putFor = %v, want no vault", lists.putFor)
	}
}

func TestSyncVault_PassesOverAReceivedShareWithTheStepOfReceivedShares(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00", Kind: vaultlink.KindReceived})
	received, lists := &countedReceived{}, &fileLists{}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Received: received, Reports: lists}})

	if err := uc.Execute(t.Context(), id); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if received.calls != 1 {
		t.Errorf("the step of received shares ran %d times, want 1", received.calls)
	}
	if !slices.Equal(lists.putFor, []domain.VaultID{id}) {
		t.Errorf("putFor = %v, want %s", lists.putFor, id)
	}
}

// countedPusher counts the calls that look for changes to send.
type countedPusher struct{ calls int }

func (p *countedPusher) Execute(context.Context, ports.PushInput) (ports.PushResult, error) {
	p.calls++
	return ports.PushResult{}, nil
}

func (p *countedPusher) HasUnsent(context.Context, ports.PushInput) (ports.PushResult, bool, error) {
	p.calls++
	return ports.PushResult{}, false, nil
}

func TestSyncVault_SendsNoChangeOfAReceivedShare(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00", Kind: vaultlink.KindReceived})
	received, pusher := &countedReceived{}, &countedPusher{}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Received: received, Push: pusher, Reports: &fileLists{}}})

	for name, run := range map[string]func(context.Context, domain.VaultID) error{"Execute": uc.Execute, "Flush": uc.Flush, "Pull": uc.Pull} {
		if err := run(t.Context(), id); err != nil {
			t.Fatalf("%s() = %v", name, err)
		}
	}

	if received.calls != 3 || pusher.calls != 0 {
		t.Errorf("the share was pulled %d times and searched for changes %d times, want 3 and 0", received.calls, pusher.calls)
	}
}

func TestSyncVault_SendsTheFileListOfAConnectedVaultBeforeItsFirstStep(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	errOffline := errors.New("the server is away")
	lists := &fileLists{}
	var putBefore []domain.VaultID
	opener := stoppingOpener{onStop: func() { putBefore = slices.Clone(lists.putFor) }, err: errOffline}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Open: opener, Reports: lists}})

	if err := uc.Execute(t.Context(), id); !errors.Is(err, errOffline) {
		t.Fatalf("Execute() = %v, want the error of the open", err)
	}

	if !slices.Equal(putBefore, []domain.VaultID{id}) {
		t.Errorf("putFor at the open = %v, want %s", putBefore, id)
	}
}

func TestSyncVault_EndsThePassWhenTheFileListFails(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	lists, isOpened := &fileLists{err: errors.New("the host is away")}, false
	opener := stoppingOpener{onStop: func() { isOpened = true }}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Open: opener, Reports: lists}})

	if err := uc.Execute(t.Context(), id); !errors.Is(err, lists.err) || isOpened {
		t.Errorf("Execute() = %v with the vault opened: %v, want the error of the list first", err, isOpened)
	}
}

func TestSyncVault_EndsThePassWhenTheVaultDoesNotOpen(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Open: stoppingOpener{isOpen: false}, Reports: &fileLists{}}})

	if err := uc.Execute(t.Context(), id); err != nil {
		t.Errorf("Execute() = %v, want nil for a pass that ends at the open", err)
	}
}

func TestSyncVault_ReturnsTheErrorOfTheOpenOfTheVault(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	errOpen := errors.New("open failed")
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Open: stoppingOpener{isOpen: true, err: errOpen}, Reports: &fileLists{}}})

	err := uc.Execute(t.Context(), id)

	if !errors.Is(err, errOpen) || errors.Is(err, ports.ErrPassCanceled) {
		t.Errorf("Execute() = %v, want the error of the open", err)
	}
}

func TestSyncVault_ReturnsNilForACanceledPassThatEndedWithoutAnError(t *testing.T) {
	t.Parallel()
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	opener := stoppingOpener{started: make(chan struct{}), isOpen: false}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Open: opener, Reports: &fileLists{}}})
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
	links, id := newLinkedVault(t, vaultlink.Link{RemoteVaultID: "00"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opener := stoppingOpener{started: make(chan struct{}), onStop: cancel, isOpen: false, err: context.Canceled}
	uc := syncvault.NewSyncVault(syncvault.Deps{Locker: links, Links: links, Steps: syncvault.Steps{Open: opener, Reports: &fileLists{}}})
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
