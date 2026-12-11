package receive_test

import (
	"context"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
)

// olderLog is a server that serves the share log as it was: only the entries up to a version, and the owner chain it
// had.
type olderLog struct {
	ports.ShareReader
	last  uint64
	chain []byte
	fork  bool
}

func (o olderLog) GetLog(ctx context.Context, id []byte, since uint64) (share.LogPage, error) {
	page, err := o.ShareReader.GetLog(ctx, id, since)
	var kept []*share.LogEntry
	for _, entry := range page.Entries {
		if entry.Version > o.last {
			continue
		}
		if o.fork {
			entry.ShareBody = append([]byte{0}, entry.ShareBody...)
		}
		kept = append(kept, entry)
	}
	if o.chain != nil {
		page.OwnerChain = o.chain
	}
	page.Entries = kept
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

func TestPullShare_RejectsLogMissingReaderLastEntry(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	w.shareWith(t, synctest.NewReaderComputer(t, w.server, w.clock, "Bo"), "Bo")
	if err := w.reader.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}
	held := w.reader.Link(t, received.VaultID).Received.ServerVersion

	err := w.pullWith(t, received.VaultID, olderLog{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, last: held - 1, chain: nil, fork: false})

	if !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("error = %v, want ErrRolledBack for a log that ends before the entry the reader holds", err)
	}
	if got := w.reader.Link(t, received.VaultID).Received.ServerVersion; got != held {
		t.Errorf("the reader holds version %d after the refused pass, want %d", got, held)
	}
}

func TestPullShare_RejectsLogWithDifferentEntryAtReaderPosition(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	held := w.reader.Link(t, received.VaultID).Received.ServerVersion

	err := w.pullWith(t, received.VaultID, olderLog{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, last: held, chain: nil, fork: true})

	if !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("error = %v, want ErrRolledBack for an entry whose id differs from the stored one", err)
	}
}

func TestPullShare_ErrorsOnRevisionOfEpochAboveKnownLog(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	removed := w.shareWith(t, w.reader, "Anna")
	staying := synctest.NewReaderComputer(t, w.server, w.clock, "Bo")
	stayingVault := w.receive(t, staying, w.shareWith(t, staying, "Bo"))
	if err := w.owner.RemoveReader(t.Context(), owned, folder, removed.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	held := staying.Link(t, stayingVault.VaultID).Received.ServerVersion
	group := staying.SyncDeps().ReceivedShares
	group.Shares = olderLog{ShareReader: staying.SyncDeps().ReceivedShares.Shares, last: held, chain: nil, fork: false}

	_, err := group.NewPullShare().Execute(t.Context(), stayingVault.VaultID)

	if !errors.Is(err, share.ErrRolledBack) {
		t.Errorf("error = %v, want ErrRolledBack for a revision of epoch 1 while the log held ends at epoch 0", err)
	}
	wantNoNote(t, staying, stayingVault.VaultID, "Bread.md")
	if err := staying.Sync(t.Context(), stayingVault.VaultID); err != nil {
		t.Fatal(err)
	}
	wantNote(t, staying, stayingVault.VaultID, "Bread.md", "flour")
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

func TestPullShare_RefusesAnOwnerChainOlderThanTheOneStored(t *testing.T) {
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
	synctest.NewSecondComputer(t, server, clock, "Copy", words)
	if err := reader.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatalf("a chain that extends the stored one is accepted: %v", err)
	}
	held := reader.Link(t, received.VaultID).Received.ServerVersion
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	err = w.pullWith(t, received.VaultID, olderLog{ShareReader: reader.SyncDeps().ReceivedShares.Shares, last: held, chain: before, fork: false})

	if err == nil {
		t.Error("a pass over an owner chain shorter than the stored one succeeded, want a refusal")
	}
	wantNoNote(t, reader, received.VaultID, "Bread.md")
}

// renamingShares renames the vault in the link while the pull reads the changes of the share.
type renamingShares struct {
	ports.ShareReader
	rename func()
}

func (r renamingShares) GetSharePage(ctx context.Context, id []byte, since uint64, limit uint32) (note.SharePage, error) {
	r.rename()
	return r.ShareReader.GetSharePage(ctx, id, since, limit)
}

func TestPullShare_KeepsAChangeOfTheLinkMadeWhileItRuns(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	w.owner.WriteNote(owned, "Food/Stew.md", "beef")
	w.syncOwner(t)
	shares := renamingShares{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, rename: func() {
		err := w.reader.State.UpdateLink(t.Context(), received.VaultID, func(link *vaultlink.Link) error {
			link.CatalogName = "Renamed"
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}}

	if err := w.pullWith(t, received.VaultID, shares); err != nil {
		t.Fatal(err)
	}

	if got := w.reader.Link(t, received.VaultID).CatalogName; got != "Renamed" {
		t.Errorf("catalog name = %q, want Renamed", got)
	}
	wantNote(t, w.reader, received.VaultID, "Stew.md", "beef")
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
	synctest.NewSecondComputer(t, server, clock, "Copy", words)
	if adopted, err := chaincourier.NewAdopt(first.ChainDeps()).Execute(t.Context()); err != nil || !adopted {
		t.Fatalf("adopted = %v, error = %v, want the chain of the second device adopted", adopted, err)
	}
	second := synctest.NewReaderComputer(t, server, clock, "Second")
	invitation := w.shareWith(t, second, "Bo")
	group := second.SyncDeps().ReceivedShares
	group.Shares = olderLog{ShareReader: group.Shares, last: math.MaxUint64, chain: before, fork: false}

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

// linksAndRecords is the state a pull of a received share reads and writes.
type linksAndRecords interface {
	ports.Links
	ports.Records
}

// fileCheckingRecords reads the pulled note at every write of the records.
type fileCheckingRecords struct {
	linksAndRecords

	read    func(path string) bool
	missing []string
}

func (f *fileCheckingRecords) WriteRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) error {
	for _, record := range records {
		if !f.read(record.Path) {
			f.missing = append(f.missing, record.Path)
		}
	}
	return f.linksAndRecords.WriteRecords(ctx, id, records)
}

func TestPullShare_WritesTheFileBeforeItPersistsTheRecordOfIt(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	group := w.reader.SyncDeps().ReceivedShares
	spy := &fileCheckingRecords{linksAndRecords: group.State, read: func(path string) bool { _, ok := w.reader.ReadNote(received.VaultID, path); return ok }, missing: nil}
	group.State = spy

	if _, err := group.NewPullShare().Execute(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}

	if len(spy.missing) != 0 {
		t.Errorf("records of %v were persisted before their files were written", spy.missing)
	}
	wantNote(t, w.reader, received.VaultID, "Bread.md", "flour")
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
