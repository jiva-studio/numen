package syncvault_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
)

const (
	textWentBack       = "The sync server went back to an earlier state"
	textEpochUntrusted = "The restore announcement of the sync server is not signed by a known root key and was ignored"
	keyRunning         = "restore-running"
	keyWentBack        = "restore-went-back"
	keyEpochUntrusted  = "restore-epoch-untrusted"
)

func readServerNotes(t *testing.T, p *pair) map[string]string {
	t.Helper()
	notes := map[string]string{}
	for _, head := range p.a.ReadChanges(t, p.a.GetRemoteID(t, source)) {
		if head.GetRevision().GetDeleted() {
			continue
		}
		key := p.a.GetKeyOf(t, source, head.GetRevision())
		path := synctest.OpenMeta(t, key, head.GetRevision()).Path
		notes[path] = string(p.a.OpenBlob(t, key, head.GetRevision()))
	}
	return notes
}

func wantServerNote(t *testing.T, p *pair, path, text string) {
	t.Helper()
	if got, ok := readServerNotes(t, p)[path]; !ok || got != text {
		t.Errorf("the server holds %q (there: %v) for %s, want %q", got, ok, path, text)
	}
}

func countCommits(p *pair) int {
	return p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure)
}

func readCatalogCache(t *testing.T, c *synctest.Computer) [][]byte {
	t.Helper()
	journal, err := c.State.ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil {
		t.Fatal(err)
	}
	return journal.Entries
}

func rewind(t *testing.T, c *synctest.Computer) {
	t.Helper()
	link := c.Link(t, source)
	link.ServerSeq = 0
	if err := c.State.WriteLink(t.Context(), source, link); err != nil {
		t.Fatal(err)
	}
}

func backup(t *testing.T, p *pair) ownstacktest.Snapshot {
	t.Helper()
	return p.own.CreateSnapshot(t)
}

func restoreServer(t *testing.T, p *pair, kept ownstacktest.Snapshot) {
	t.Helper()
	p.own.RollBack(t, kept)
}

func announce(t *testing.T, p *pair) []byte {
	t.Helper()
	return p.own.CreateRestoreEpoch(t)
}

func TestSyncVault_SendsANoteCreatedAfterTheBackupToTheRestoredServerWithItsOldFileID(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	sync(t, p.b, target)
	before := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))[0].GetRevision()
	restoreServer(t, p, kept)
	announce(t, p)

	sync(t, p.a, source)

	wantServerNote(t, p, "Shopping list.md", "milk")
	after := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))[0].GetRevision()
	if !bytes.Equal(after.GetFileId(), before.GetFileId()) || len(after.GetParentRev()) != 0 {
		t.Errorf("revision = file %x parent %x, want the old file id and no parent", after.GetFileId(), after.GetParentRev())
	}
	if p.a.HasItemKey(keyRunning) {
		t.Error("the recovery is still reported after it ended")
	}
}

func TestSyncVault_SendsEachNoteOnlyOnceAfterTheRestore(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	announce(t, p)
	sync(t, p.a, source)
	commits := countCommits(p)

	sync(t, p.a, source)

	if got := countCommits(p); got != commits {
		t.Errorf("commits grew from %d to %d on the pass after the recovery, want none", commits, got)
	}
}

func TestSyncVault_KeepsTheNewestTextOnBothComputersWhenTheRestoredServerHasAnOlderOne(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	sync(t, p.b, target)
	restoreServer(t, p, kept)
	announce(t, p)

	sync(t, p.a, source)
	sync(t, p.b, target)

	wantNote(t, p.a, source, "Shopping list.md", "bread")
	wantNote(t, p.b, target, "Shopping list.md", "bread")
	wantServerNote(t, p, "Shopping list.md", "bread")
}

func TestSyncVault_TheSecondComputerThatSyncsFirstSendsItsTextOverTheOlderHead(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	sync(t, p.b, target)
	restoreServer(t, p, kept)
	announce(t, p)

	sync(t, p.b, target)

	wantNote(t, p.b, target, "Shopping list.md", "bread")
	wantServerNote(t, p, "Shopping list.md", "bread")
}

func TestSyncVault_KeepsANoteRemovedAfterTheBackupRemoved(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	sync(t, p.b, target)
	kept := backup(t, p)
	p.a.Vaults.With(source).Remove("Shopping list.md")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	announce(t, p)

	sync(t, p.a, source)
	sync(t, p.b, target)

	if _, ok := readServerNotes(t, p)["Shopping list.md"]; ok {
		t.Error("the server holds the removed note again")
	}
	if _, ok := p.a.ReadNote(source, "Shopping list.md"); ok {
		t.Error("the removed note is back on the first computer")
	}
	if _, ok := p.b.ReadNote(target, "Shopping list.md"); ok {
		t.Error("the removed note stays on the second computer")
	}
}

func TestSyncVault_SendsTheNoteOfAComputerThatWasAwayDuringTheRestoreOnce(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.b.GoOffline()
	p.b.WriteNote(target, "Shopping list.md", "eggs")
	restoreServer(t, p, kept)
	announce(t, p)
	p.b.GoOnline()
	commits := countCommits(p)

	sync(t, p.b, target)

	if got := countCommits(p); got != commits+1 {
		t.Errorf("commits = %d, want %d: one commit for the note", got, commits+1)
	}
	sync(t, p.a, source)
	wantServerNote(t, p, "Shopping list.md", "eggs")
}

func TestSyncVault_ListsTheVaultConnectedAfterTheBackupAgain(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.a.AddVault(t, "Work")
	p.a.Connect(t, "Work")
	restoreServer(t, p, kept)
	announce(t, p)

	sync(t, p.a, source)

	listed, err := catalog.NewListRemoteVaults(p.b.CatalogDeps()).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("remote vaults = %+v, want Test and Work", listed)
	}
	names := map[string]bool{}
	for _, one := range listed {
		names[one.Name] = true
	}
	if !names["Work"] {
		t.Errorf("remote vaults = %+v, want Work among them", listed)
	}
}

func TestSyncVault_SendsTheChainOfDevicesTheRestoredServerLost(t *testing.T) {
	stack := ownstacktest.Get(t)
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	p := &pair{own: stack, server: server, a: a}
	kept := backup(t, p)
	p.b = synctest.NewSecondComputer(t, server, clock, string(target), words, a)
	p.b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	sync(t, p.b, target)
	restoreServer(t, p, kept)
	announce(t, p)

	sync(t, p.b, target)

	own, err := p.b.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := p.a.Cloud.GetAccountChain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, own.Chain) {
		t.Error("the chain on the server is not the chain of the second computer after the recovery")
	}
}

func TestSyncVault_AppliesAndSendsNothingWhenTheServerWentBackWithoutAnnouncement(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "eggs")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	commits := countCommits(p)

	sync(t, p.a, source)

	if !p.a.HasItem(textWentBack) {
		t.Errorf("health items = %+v, want %q", p.a.Health.List(), textWentBack)
	}
	wantNote(t, p.a, source, "Shopping list.md", "eggs")
	wantServerNote(t, p, "Shopping list.md", "bread")
	if got := countCommits(p); got != commits {
		t.Errorf("commits grew from %d to %d, want none while the server is not announced", commits, got)
	}
}

func TestSyncVault_ClearsTheWentBackWarningWhenTheRestoreIsAnnounced(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "eggs")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	sync(t, p.a, source)
	announce(t, p)

	sync(t, p.a, source)

	if p.a.HasItemKey(healthkey.Create(keyWentBack, string(source))) {
		t.Errorf("health items = %+v, want the warning cleared", p.a.Health.List())
	}
	wantServerNote(t, p, "Shopping list.md", "eggs")
}

func TestSyncVault_FinishesARecoveryAfterAnInterruptedOne(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.a.WriteNote(source, "One.md", "milk")
	p.a.WriteNote(source, "Two.md", "tea")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	id := announce(t, p)
	p.server.LoseNextResponse("/CommitRevisions")

	err := p.a.Sync(t.Context(), source)

	if !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Fatalf("pass with the response lost = %v, want ErrUnreachable", err)
	}
	if got := p.a.Link(t, source).RestoreEpochID; bytes.Equal(got, id) {
		t.Error("the link holds the new epoch id before the recovery ended")
	}
	sync(t, p.a, source)
	wantServerNote(t, p, "One.md", "milk")
	wantServerNote(t, p, "Two.md", "tea")
	link := p.a.Link(t, source)
	if !bytes.Equal(link.RestoreEpochID, id) || link.Recovery != nil {
		t.Errorf("link = epoch %x recovery %+v, want the new epoch id and no recovery left", link.RestoreEpochID, link.Recovery)
	}
}

func TestSyncVault_KeepsTheNotesWhenTheCloudDeletedTheVaultAndSendsThemAfterANewSubscription(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	p.own.EndSubscriptions(t, 61*24*time.Hour)
	p.own.DeleteAccountData(t)

	if err := p.a.Sync(t.Context(), source); err != nil && !errors.Is(err, syncprotocol.ErrNoVault) {
		t.Fatalf("pass over a deleted vault = %v", err)
	}

	wantNote(t, p.a, source, "Shopping list.md", "milk")
	p.own.EndSubscriptions(t, -30*24*time.Hour)
	sync(t, p.a, source)
	wantServerNote(t, p, "Shopping list.md", "milk")
	wantNote(t, p.a, source, "Shopping list.md", "milk")
}

func TestSyncVault_DeletesNoNoteWhenTheVaultIsUnknownWhileTheSubscriptionIsActive(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	p.own.DeleteAccountData(t)

	sync(t, p.a, source)

	wantNote(t, p.a, source, "Shopping list.md", "milk")
	wantServerNote(t, p, "Shopping list.md", "milk")
}

func TestSyncVault_DeletesNoLocalNoteWhenTheVaultIsCreatedAgainAfterTheAccountDataWasDeleted(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	p.a.WriteNote(source, "Chores.md", "dishes")
	sync(t, p.a, source)
	p.own.DeleteAccountData(t)

	sync(t, p.a, source)

	wantNote(t, p.a, source, "Shopping list.md", "milk")
	wantNote(t, p.a, source, "Chores.md", "dishes")
	wantServerNote(t, p, "Shopping list.md", "milk")
	wantServerNote(t, p, "Chores.md", "dishes")
}

func TestSyncVault_KeepsACachedCatalogLongerThanTheLogOfARolledBackServer(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.a.AddVault(t, "Work")
	p.a.Connect(t, "Work")
	cached := readCatalogCache(t, p.a)
	restoreServer(t, p, kept)
	serverEntries := len(p.a.ReadCatalog(t))

	if _, err := catalog.NewListRemoteVaults(p.a.CatalogDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := readCatalogCache(t, p.a); len(got) != len(cached) || len(got) <= serverEntries {
		t.Errorf("cached catalog entries = %d, want the %d read before the server went back, more than the %d it holds", len(got), len(cached), serverEntries)
	}
}

func TestSyncVault_AppliesNewerTextInsteadOfSendingItsOwnWhenServerAnnouncesRestoreItNeverMade(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	p.a.WriteNote(source, "Shopping list.md", "eggs")
	sync(t, p.a, source)
	announce(t, p)

	sync(t, p.b, target)

	wantNote(t, p.b, target, "Shopping list.md", "eggs")
	wantServerNote(t, p, "Shopping list.md", "eggs")
}

func TestSyncVault_IgnoresARestoreAnnouncementNoKnownRootVouchesForAndKeepsTheLocalNotes(t *testing.T) {
	p := newOwnPair(t)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	announce(t, p)
	p.a.ClearRoots()
	commits := countCommits(p)

	sync(t, p.a, source)

	if !p.a.HasItem(textEpochUntrusted) || !p.a.HasItemKey(healthkey.Create(keyEpochUntrusted, string(source))) {
		t.Errorf("health items = %+v, want %q", p.a.Health.List(), textEpochUntrusted)
	}
	if got := countCommits(p); got != commits {
		t.Errorf("commits grew from %d to %d, want none for an announcement nobody vouches for", commits, got)
	}
	if _, ok := readServerNotes(t, p)["Shopping list.md"]; ok {
		t.Error("the note reached the restored server on the word of an announcement nobody vouches for")
	}
	wantNote(t, p.a, source, "Shopping list.md", "milk")
}

func TestSyncVault_RecreatesVaultOnCatalogEntryOfOtherIdentity(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	remote := p.a.GetRemoteID(t, source)
	clock := synctest.NewClock(synctest.GetStart())
	other := synctest.NewFirstComputer(t, synctest.NewServer(t, clock), clock, "Other", synctest.NewWords(t))
	stale, err := syncprotocol.EncodeCatalogEntry(other.NewCatalogEntry(t, nil, remote, true, []byte("body")))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.a.State.WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{stale}}); err != nil {
		t.Fatal(err)
	}
	p.own.DeleteAccountData(t)

	sync(t, p.a, source)

	wantServerNote(t, p, "Shopping list.md", "milk")
	entries := p.a.ReadCatalog(t)
	public, err := p.a.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	isByOther := func(entry *syncv1.CatalogEntry) bool {
		return !bytes.Equal(entry.GetAuthorDeviceSignKey(), public.DeviceSignKey)
	}
	if len(entries) == 0 || !entries[0].GetCreatesVault() || slices.ContainsFunc(entries, isByOther) {
		t.Errorf("catalog = %d entries, want the vault created again and every entry authored by this device", len(entries))
	}
}

func TestSyncVault_WarnsAndSendsNothingWhenTheServerWentBackBelowWhatItSawAfterThePositionWasRewound(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "eggs")
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	rewind(t, p.a)
	restoreServer(t, p, kept)
	commits := countCommits(p)

	sync(t, p.a, source)

	if !p.a.HasItem(textWentBack) {
		t.Errorf("health items = %+v, want %q", p.a.Health.List(), textWentBack)
	}
	if got := countCommits(p); got != commits {
		t.Errorf("commits grew from %d to %d, want none while the server is not announced", commits, got)
	}
}

func TestSyncVault_SendsWhatTheServerLostAfterTheWarningAndTheAnnouncement(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Shopping list.md", "eggs")
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	rewind(t, p.a)
	restoreServer(t, p, kept)
	sync(t, p.a, source)
	announce(t, p)

	sync(t, p.a, source)

	if p.a.HasItemKey(healthkey.Create(keyWentBack, string(source))) {
		t.Errorf("health items = %+v, want the warning cleared", p.a.Health.List())
	}
	wantServerNote(t, p, "Shopping list.md", "eggs")
	wantServerNote(t, p, "Plan.md", "tea")
	wantNote(t, p.a, source, "Shopping list.md", "eggs")
	wantNote(t, p.a, source, "Plan.md", "tea")
}

func TestSyncVault_ResetsTheHighestHeadWithTheRestore(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	restoreServer(t, p, kept)
	announce(t, p)
	sync(t, p.a, source)

	sync(t, p.a, source)

	if p.a.HasItemKey(healthkey.Create(keyWentBack, string(source))) {
		t.Errorf("health items = %+v, want no warning after the restore ran", p.a.Health.List())
	}
	var head uint64
	for _, stored := range p.a.ReadChanges(t, p.a.GetRemoteID(t, source)) {
		head = max(head, stored.GetSeq())
	}
	if link := p.a.Link(t, source); link.HighSeq != head {
		t.Errorf("highest head = %d, want the head %d of the restored server: the restore lowers it", link.HighSeq, head)
	}
}

type stateAtRecovery struct {
	seq         uint64
	hasShopping bool
	err         error
}

func readStateAtRecovery(ctx context.Context, c *synctest.Computer) stateAtRecovery {
	link, err := c.State.ReadLink(ctx, target)
	if err != nil {
		return stateAtRecovery{err: err}
	}
	records, err := c.State.ReadRecords(ctx, target)
	hasShopping := slices.ContainsFunc(records, func(record transfer.FileRecord) bool { return record.Path == "Shopping list.md" })
	return stateAtRecovery{seq: link.ServerSeq, hasShopping: hasShopping, err: err}
}

type epochOnSecondPage struct {
	issued    chan []byte
	recovered chan stateAtRecovery
	failures  chan error
}

func armRestoreOnSecondPage(t *testing.T, p *pair, kept ownstacktest.Snapshot) epochOnSecondPage {
	t.Helper()
	ctx := t.Context()
	hooks := epochOnSecondPage{issued: make(chan []byte, 1), recovered: make(chan stateAtRecovery, 1), failures: make(chan error, 1)}
	readAtRecovery := func() { hooks.recovered <- readStateAtRecovery(ctx, p.b) }
	onSecondPage := func() { p.server.RunAfterNext("/GetChanges", readAtRecovery) }
	onFirstPage := func() {
		if err := p.own.TryRollBack(kept); err != nil {
			hooks.failures <- err
			return
		}
		id, err := p.own.TryCreateRestoreEpoch()
		if err != nil {
			hooks.failures <- err
			return
		}
		hooks.issued <- id
		p.server.RunAfterNext("/GetChanges", onSecondPage)
	}
	p.server.RunAfterNext("/GetChanges", func() { p.server.RunAfterNext("/GetChanges", onFirstPage) })
	return hooks
}

func TestSyncVault_RecoversWhenTheEpochChangesOnTheSecondPageOfAListing(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	sync(t, p.b, target)
	for i := range 205 {
		p.a.WriteNote(source, fmt.Sprintf("n%03d.md", i), fmt.Sprintf("note %d", i))
	}
	sync(t, p.a, source)
	kept := backup(t, p)
	p.a.Vaults.With(source).Remove("Shopping list.md")
	sync(t, p.a, source)
	p.afterDelay()
	sync(t, p.a, source)
	p.own.ForgetRemovals(t)
	before := p.b.Link(t, target).ServerSeq
	hooks := armRestoreOnSecondPage(t, p, kept)

	sync(t, p.b, target)

	var id []byte
	select {
	case err := <-hooks.failures:
		t.Fatal(err)
	case id = <-hooks.issued:
	default:
		t.Fatal("the server was not restored after the first listing page")
	}
	select {
	case state := <-hooks.recovered:
		if state.err != nil || state.seq != before || !state.hasShopping {
			t.Errorf("at the recovery: position %d, record of Shopping list %v, error %v; want position %d and the record kept",
				state.seq, state.hasShopping, state.err, before)
		}
	default:
		t.Error("no request for changes followed the second listing page")
	}
	if link := p.b.Link(t, target); !bytes.Equal(link.RestoreEpochID, id) {
		t.Errorf("epoch id of the link = %x, want %x: the pass did not run the restore handling", link.RestoreEpochID, id)
	}
	wantNote(t, p.b, target, "Shopping list.md", "milk")
	wantNote(t, p.b, target, "n204.md", "note 204")
	wantServerNote(t, p, "Shopping list.md", "milk")
	wantServerNote(t, p, "n204.md", "note 204")
}

func TestSyncVault_FinishesTheRecoveryOfAComputerThatWasAwayWhenTheServerPrunedTheRemovalOfItsNote(t *testing.T) {
	p := newOwnPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	sync(t, p.b, target)
	pruned := p.heads(t)[0].GetRevision().GetFileId()
	p.a.Vaults.With(source).Remove("Shopping list.md")
	sync(t, p.a, source)
	p.afterDelay()
	sync(t, p.a, source)
	if live := p.getLiveHeads(t); len(live) != 0 {
		t.Fatalf("live files on the server = %d, want the note removed", len(live))
	}
	p.own.ForgetRemovals(t)
	restoreServer(t, p, backup(t, p))
	id := announce(t, p)

	sync(t, p.b, target)

	link := p.b.Link(t, target)
	if !bytes.Equal(link.RestoreEpochID, id) || link.Recovery != nil {
		t.Fatalf("link = epoch %x recovery %+v, want the new epoch id and no recovery left", link.RestoreEpochID, link.Recovery)
	}
	live := p.getLiveHeads(t)
	if len(live) != 1 || bytes.Equal(live[0].GetRevision().GetFileId(), pruned) {
		t.Fatalf("live files on the server = %d, want the note under a new file id, as the server holds the version of the pruned one", len(live))
	}
	wantServerNote(t, p, "Shopping list.md", "milk")
	records, err := p.b.State.ReadRecords(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || !bytes.Equal(records[0].FileID, live[0].GetRevision().GetFileId()) {
		t.Errorf("records of the second computer = %d, want the one of the new file id only", len(records))
	}
	sync(t, p.a, source)
	wantNote(t, p.a, source, "Shopping list.md", "milk")
	p.b.WriteNote(target, "Plan.md", "tea")
	sync(t, p.b, target)
	sync(t, p.a, source)
	wantNote(t, p.a, source, "Plan.md", "tea")
}
