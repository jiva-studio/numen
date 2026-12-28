package restore_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	usecase "github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/restore"
)

const (
	source = "Test"
	target = "Copy"
)

type pair struct {
	own    *ownstacktest.Stack
	server *stacktest.Server
	a      *synctest.Computer
	words  []string
	clock  *stacktest.Clock
}

func newFirst(t *testing.T) *pair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	return &pair{server: server, a: synctest.NewFirstComputer(t, server, clock, source, words), words: words, clock: clock}
}

func newOwnFirst(t *testing.T) *pair {
	t.Helper()
	own := ownstacktest.Get(t)
	p := newFirst(t)
	p.own = own
	return p
}

func readCache(t *testing.T, c *synctest.Computer) []*syncv1.CatalogEntry {
	t.Helper()
	journal, err := c.State.ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil {
		t.Fatal(err)
	}
	var entries []*syncv1.CatalogEntry
	for _, raw := range journal.Entries {
		entry, decodeErr := syncprotocol.DecodeCatalogEntry(raw)
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		entries = append(entries, entry)
	}
	return entries
}

func TestCatalogCache_ContainsTheVerifiedEntriesInOrderAfterAConnectAndARename(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	if _, err := p.a.Vaults.RenameVault(t.Context(), source, "Work"); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	cached := readCache(t, p.a)

	server := p.a.ReadCatalog(t)
	if len(cached) != 2 || len(server) != 2 {
		t.Fatalf("cache holds %d entries, server %d, want 2 each", len(cached), len(server))
	}
	for i := range cached {
		if !isSameEntry(t, cached[i], server[i]) {
			t.Errorf("cached entry %d differs from the entry on the server", i)
		}
	}
}

func TestRecoverVault_SendsNothingForAServerThatHasTheHeadsThisDeviceRecorded(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	if err := p.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	heads := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))

	if err := usecase.NewRecoverVault(p.a.RestoreDeps()).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	after := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))
	if len(after) != 1 || !bytes.Equal(after[0].GetRevId(), heads[0].GetRevId()) {
		t.Errorf("heads after the recovery = %v, want %v unchanged", after, heads)
	}
}

func isSameEntry(t *testing.T, a, b *syncv1.CatalogEntry) bool {
	t.Helper()
	left, err := syncprotocol.EncodeCatalogEntry(a)
	if err != nil {
		t.Fatal(err)
	}
	right, err := syncprotocol.EncodeCatalogEntry(b)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(left, right)
}

type renamingSender struct {
	usecase.Sender
	rename func()
}

func (r renamingSender) Send(ctx context.Context, target ports.RecoveryTarget, files []transfer.File) error {
	r.rename()
	return r.Sender.Send(ctx, target, files)
}

func (p *pair) restoreAndAnnounce(t *testing.T, kept ownstacktest.Snapshot) {
	t.Helper()
	p.own.RollBack(t, kept)
	p.own.CreateRestoreEpoch(t)
}

func TestRecoverAccount_SendsTheCachedCatalogEntriesTheServerLost(t *testing.T) {
	p := newOwnFirst(t)
	kept := p.own.CreateSnapshot(t)
	p.a.Connect(t, source)
	p.restoreAndAnnounce(t, kept)

	err := p.a.SyncDeps().Recovery.NewRecoverAccount().Execute(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	cached, server := readCache(t, p.a), p.a.ReadCatalog(t)
	if len(server) != 1 || len(cached) != 1 || !isSameEntry(t, cached[0], server[0]) {
		t.Errorf("server holds %d entries, want the one entry of the cache again", len(server))
	}
}

func TestRecoverAccount_RefusesAnAnnouncementNoKnownRootVouchesForAndSendsNothing(t *testing.T) {
	p := newOwnFirst(t)
	kept := p.own.CreateSnapshot(t)
	p.a.Connect(t, source)
	p.restoreAndAnnounce(t, kept)
	p.a.ClearRoots()

	err := p.a.SyncDeps().Recovery.NewRecoverAccount().Execute(t.Context())

	if !errors.Is(err, usecase.ErrEpochUntrusted) {
		t.Errorf("Execute = %v, want ErrEpochUntrusted", err)
	}
	if got := len(p.a.ReadCatalog(t)); got != 0 {
		t.Errorf("server holds %d catalog entries, want none sent", got)
	}
}

func TestRecoverVault_KeepsAChangeOfTheLinkMadeWhileItRuns(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	kept := p.own.CreateSnapshot(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	if err := p.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	p.restoreAndAnnounce(t, kept)
	deps := p.a.RestoreDeps()
	deps.Send = renamingSender{Sender: deps.Send, rename: func() {
		err := p.a.State.UpdateLink(t.Context(), source, func(link *vaultlink.Link) error {
			link.CatalogName = "Renamed"
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}}

	if err := usecase.NewRecoverVault(deps).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	link := p.a.Link(t, source)
	if link.CatalogName != "Renamed" || len(link.RestoreEpochID) == 0 {
		t.Errorf("link = name %q epoch %x, want the name Renamed and the epoch id of the recovery", link.CatalogName, link.RestoreEpochID)
	}
}

func TestRecoverVault_StoresTheEpochIdOfTheSignedAnnouncement(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	announced := p.own.CreateRestoreEpoch(t)

	if err := usecase.NewRecoverVault(p.a.RestoreDeps()).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	if got := p.a.Link(t, source).RestoreEpochID; !bytes.Equal(got, announced) {
		t.Errorf("epoch id of the link = %x, want %x of the announcement", got, announced)
	}
}

const phoneVault = "Phone"

func (p *pair) addPhone(t *testing.T) *synctest.Computer {
	t.Helper()
	phone := synctest.NewPhone(t, p.server, p.clock, phoneVault, p.words, p.a)
	phone.ConnectExisting(t, phoneVault, p.a.Link(t, source).RemoteVaultID)
	return phone
}

func (p *pair) writeAbsentFile(t *testing.T, phone *synctest.Computer, path string, size int) synctest.FileRow {
	t.Helper()
	p.a.WriteFileOfSize(source, path, size)
	p.clock.Advance(time.Minute)
	if err := p.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	if err := phone.Sync(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}
	if !phone.IsAbsent(t, phoneVault, path) {
		t.Fatalf("the phone does not list %s as not downloaded", path)
	}
	row, isThere := phone.GetFileRow(t, phoneVault, path)
	if !isThere {
		t.Fatalf("the phone has no record of %s", path)
	}
	return row
}

func readFileID(t *testing.T, row synctest.FileRow) []byte {
	t.Helper()
	var id []byte
	if err := json.Unmarshal(row.FileID, &id); err != nil {
		t.Fatal(err)
	}
	return id
}

func readHead(t *testing.T, c *synctest.Computer, id domain.VaultID, fileID []byte) (*syncv1.StoredRevision, bool) {
	t.Helper()
	for _, head := range c.ReadChanges(t, c.GetRemoteID(t, id)) {
		if bytes.Equal(head.GetRevision().GetFileId(), fileID) {
			return head, true
		}
	}
	return nil, false
}

func readSharedHead(t *testing.T, c *synctest.Computer, path string) *syncv1.StoredRevision {
	t.Helper()
	row, isThere := c.GetFileRow(t, source, path)
	if !isThere {
		t.Fatalf("no record of %s", path)
	}
	head, isThere := readHead(t, c, source, readFileID(t, row))
	if !isThere {
		t.Fatalf("server holds no head of %s", path)
	}
	return head
}

func TestRecoverVault_SendsANoteOfASharedFolderWithTheShareRoot(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	p.a.WriteNote(source, "Food/Soup.md", "carrots")
	syncVault(t, p.a, source)
	if err := p.a.CreateShare(t.Context(), source, "Food"); err != nil {
		t.Fatal(err)
	}
	p.a.WriteNote(source, "Food/Bread.md", "flour")
	syncVault(t, p.a, source)
	before := readSharedHead(t, p.a, "Food/Bread.md")
	if len(before.GetRevision().GetShareRootId()) != 16 {
		t.Fatalf("the head of Food/Bread.md has share root %x before the recovery, want the share", before.GetRevision().GetShareRootId())
	}
	records, err := p.a.State.ReadRecords(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	for i := range records {
		if records[i].Path == "Food/Bread.md" {
			records[i].HeadRev, records[i].Version = []byte("a head the server lost"), records[i].Version+1
		}
	}
	if err := p.a.State.WriteRecords(t.Context(), source, records); err != nil {
		t.Fatal(err)
	}

	if err := usecase.NewRecoverVault(p.a.RestoreDeps()).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	after := readSharedHead(t, p.a, "Food/Bread.md")
	if bytes.Equal(after.GetRevId(), before.GetRevId()) {
		t.Fatal("the recovery did not send Food/Bread.md again")
	}
	if got, want := after.GetRevision().GetShareRootId(), before.GetRevision().GetShareRootId(); !bytes.Equal(got, want) {
		t.Errorf("the recovered head of Food/Bread.md has share root %x, want %x of the share of Food", got, want)
	}
}
