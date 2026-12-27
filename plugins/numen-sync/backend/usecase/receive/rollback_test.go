package receive_test

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive"
)

// olderLog is a server that serves the share log with the owner chain it had.
type olderLog struct {
	ports.ShareReader
	chain []byte
}

func (o olderLog) GetLog(ctx context.Context, id []byte, since uint64) (share.LogPage, error) {
	page, err := o.ShareReader.GetLog(ctx, id, since)
	page.OwnerChain = o.chain
	return page, err
}

// olderChanges is a server that answers every read of the share changes with a page it served before.
type olderChanges struct {
	ports.ShareReader
	page note.SharePage
}

func (o olderChanges) GetSharePage(_ context.Context, _ []byte, _ uint64, _ uint32) (note.SharePage, error) {
	return o.page, nil
}

func (w *world) shareID(t *testing.T, id domain.VaultID) []byte {
	t.Helper()
	raw, err := hex.DecodeString(w.reader.Link(t, id).Received.ShareRootID)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (w *world) pullWith(t *testing.T, id domain.VaultID, shares ports.ShareReader) error {
	t.Helper()
	group := w.reader.SyncDeps().ReceivedShares
	group.Shares = shares
	_, err := group.NewPullShare().Execute(t.Context(), id)
	return err
}

func TestPullShare_RefusesAFileServedAtAnOlderRevisionThanTheReaderSaw(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	older, err := w.reader.SyncDeps().ReceivedShares.Shares.GetSharePage(t.Context(), w.shareID(t, received.VaultID), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots and leeks")
	w.syncOwner(t)
	if err := w.reader.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}

	err = w.pullWith(t, received.VaultID, olderChanges{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, page: older})

	if !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("error = %v, want ErrRolledBack for a file served at its first revision again", err)
	}
	wantNote(t, w.reader, received.VaultID, "Soup.md", "carrots and leeks")
}

func TestPullShare_AcceptsTheSameRevisionServedAgain(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	page, err := w.reader.SyncDeps().ReceivedShares.Shares.GetSharePage(t.Context(), w.shareID(t, received.VaultID), 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.pullWith(t, received.VaultID, olderChanges{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, page: page}); err != nil {
		t.Errorf("a head served twice is no rollback: %v", err)
	}
}

func TestAcceptInvitation_RefusesAnOwnerChainShorterThanTheOneOfTheInvitation(t *testing.T) {
	words := synctest.NewWords(t)
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	first := synctest.NewFirstComputer(t, server, clock, string(owned), words)
	first.Connect(t, owned)
	reader := synctest.NewReaderComputer(t, server, clock, "Reader")
	w := &world{server: server, clock: clock, owner: first, reader: reader}
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, reader, w.shareWith(t, reader, "Anna"))
	page, err := reader.SyncDeps().ReceivedShares.Shares.GetLog(t.Context(), w.shareID(t, received.VaultID), 0)
	if err != nil {
		t.Fatal(err)
	}
	before := page.OwnerChain
	synctest.NewSecondComputer(t, server, clock, "Copy", words, first)
	second := synctest.NewReaderComputer(t, server, clock, "Second")
	invitation := w.shareWith(t, second, "Bo")
	group := second.SyncDeps().ReceivedShares
	group.Shares = olderLog{ShareReader: group.Shares, chain: before}

	_, err = receive.NewAcceptInvitation(group.NewReceiveDeps()).Execute(t.Context(), invitation.Text)

	if err == nil {
		t.Error("an invitation was accepted over an owner chain shorter than its own, want a refusal")
	}
}

type recordingVaults struct {
	ports.VaultList
	removed []domain.VaultID
}

func (r *recordingVaults) RemoveVault(ctx context.Context, id domain.VaultID) (string, error) {
	r.removed = append(r.removed, id)
	return r.VaultList.RemoveVault(ctx, id)
}

type refusingLocker struct{}

func (refusingLocker) LockVault(context.Context, domain.VaultID) (func(), error) {
	return nil, errors.New("the lock is refused")
}

func (l refusingLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := l.LockVault(ctx, id)
	return ctx, unlock, err
}

func (l refusingLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return l.LockVault(ctx, id)
}

func (refusingLocker) IsLocked(domain.VaultID) bool { return false }

func TestAcceptInvitation_RemovesTheVaultItAddedWhenItCannotLockIt(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	invitation := w.shareWith(t, w.reader, "Anna")
	deps := w.reader.ReceiveDeps()
	vaults := &recordingVaults{VaultList: deps.Vaults}
	deps.Vaults, deps.Locker = vaults, refusingLocker{}

	if _, err := receive.NewAcceptInvitation(deps).Execute(t.Context(), invitation.Text); err == nil {
		t.Fatal("the refused lock was not seen")
	}

	if len(vaults.removed) != 1 {
		t.Errorf("removed vaults = %v, want the one vault that was added", vaults.removed)
	}
}

func TestPullShare_RefusesAFileServedAtAVersionBelowTheNewestEvenAfterManyNewerRevisions(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	older, err := w.reader.SyncDeps().ReceivedShares.Shares.GetSharePage(t.Context(), w.shareID(t, received.VaultID), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 12 {
		w.owner.WriteNote(owned, "Food/Soup.md", "carrots and "+strings.Repeat("leeks ", i+1))
		w.syncOwner(t)
		if err := w.reader.Sync(t.Context(), received.VaultID); err != nil {
			t.Fatal(err)
		}
	}

	err = w.pullWith(t, received.VaultID, olderChanges{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, page: older})

	if !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("error = %v, want ErrRolledBack for a file served at its first version after twelve newer ones", err)
	}
}
