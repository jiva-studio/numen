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
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/resend"
)

const (
	source = "Test"
	target = "Copy"
)

type pair struct {
	own    *ownstacktest.Stack
	server *synctest.Server
	a      *synctest.Computer
	words  []string
	clock  *synctest.Clock
}

func newFirst(t *testing.T) *pair {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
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

func TestRecoverAccount_RefusesAServerThatAnnouncedNoRestore(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)

	err := usecase.NewRecoverAccount(p.a.RecoverAccountDeps()).Execute(t.Context())

	if !errors.Is(err, usecase.ErrEpochUntrusted) {
		t.Errorf("Execute = %v, want ErrEpochUntrusted", err)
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

	if err := usecase.NewRecoverVault(p.a.RecoverVaultDeps()).Execute(t.Context(), source); err != nil {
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

type renamingCommitter struct {
	resend.Committer
	rename func()
}

func (r renamingCommitter) Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	r.rename()
	return r.Committer.Execute(ctx, in)
}

func TestRecoverVault_SkipsRevisionWithBadSignature(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	other := synctest.NewSecondComputer(t, p.server, p.clock, target, p.words)
	other.ConnectExisting(t, target, p.a.Link(t, source).RemoteVaultID)
	other.WriteNote(target, "Plan.md", "tea")
	if err := other.Sync(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	forged := p.a.RecoverVaultDeps()
	forged.Heads.Revisions = cloud.NewRevisions(synctest.ForgedSignatures{Revisions: p.a.Cloud})

	if err := usecase.NewRecoverVault(forged).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	if text, isThere := p.a.ReadNote(source, "Plan.md"); isThere {
		t.Fatalf("note = %q, want none: its revision has a bad signature", text)
	}

	if err := usecase.NewRecoverVault(p.a.RecoverVaultDeps()).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	if text, isThere := p.a.ReadNote(source, "Plan.md"); !isThere || text != "tea" {
		t.Errorf("note = %q (there: %v), want tea from the honest server", text, isThere)
	}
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

	err := usecase.NewRecoverAccount(p.a.RecoverAccountDeps()).Execute(t.Context())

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

	err := usecase.NewRecoverAccount(p.a.RecoverAccountDeps()).Execute(t.Context())

	if !errors.Is(err, usecase.ErrEpochUntrusted) {
		t.Errorf("Execute = %v, want ErrEpochUntrusted", err)
	}
	if got := len(p.a.ReadCatalog(t)); got != 0 {
		t.Errorf("server holds %d catalog entries, want none sent", got)
	}
}

func TestRecoverAccount_SendsTheCatalogAgainToAServerThatLostTheAccountDataAndAnnouncedNoRestore(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	p.own.DeleteAccountData(t)

	err := usecase.NewRecoverAccount(p.a.RecoverAccountDeps()).Execute(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if got := len(p.a.ReadCatalog(t)); got != 1 {
		t.Errorf("server holds %d catalog entries, want the one of the cache again", got)
	}
}

func TestRecoverAccount_StopsWhenTheLogOfTheServerDiffersFromTheCache(t *testing.T) {
	p := newOwnFirst(t)
	kept := p.own.CreateSnapshot(t)
	p.a.Connect(t, source)
	p.restoreAndAnnounce(t, kept)
	other := synctest.NewSecondComputer(t, p.server, p.clock, target, p.words)
	other.Connect(t, target)

	err := usecase.NewRecoverAccount(p.a.RecoverAccountDeps()).Execute(t.Context())

	if !errors.Is(err, usecase.ErrDiverged) {
		t.Errorf("Execute = %v, want ErrDiverged", err)
	}
	if got := len(p.a.ReadCatalog(t)); got != 1 {
		t.Errorf("server holds %d catalog entries, want the one of the other computer untouched", got)
	}
}

func TestRecoverVault_WritesTheEpochIDToTheLinkOnlyAfterTheLastNote(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	kept := p.own.CreateSnapshot(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	if err := p.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	p.restoreAndAnnounce(t, kept)
	p.server.LoseNextResponse("/CommitRevisions")

	err := usecase.NewRecoverVault(p.a.RecoverVaultDeps()).Execute(t.Context(), source)

	if err == nil {
		t.Fatal("recovery with the response of the commit lost succeeded, want an error")
	}
	link := p.a.Link(t, source)
	if len(link.RestoreEpochID) != 0 || link.Recovery == nil {
		t.Errorf("link = epoch %x recovery %+v, want no epoch id and the progress kept", link.RestoreEpochID, link.Recovery)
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
	deps := p.a.RecoverVaultDeps()
	deps.Commit = renamingCommitter{Committer: deps.Commit, rename: func() {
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

func TestRecoverAccount_DropsTheCachedCatalogOfAnotherIdentityAndSendsNothing(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	clock := synctest.NewClock(synctest.GetStart())
	other := synctest.NewFirstComputer(t, synctest.NewServer(t, clock), clock, target, synctest.NewWords(t))
	stale, err := syncprotocol.EncodeCatalogEntry(other.NewCatalogEntry(t, nil, bytes.Repeat([]byte{7}, 16), true, []byte("body")))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.a.State.WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{stale}}); err != nil {
		t.Fatal(err)
	}
	p.own.DeleteAccountData(t)

	err = usecase.NewRecoverAccount(p.a.RecoverAccountDeps()).Execute(t.Context())

	if !errors.Is(err, usecase.ErrForeignJournal) {
		t.Errorf("Execute = %v, want ErrForeignJournal", err)
	}
	if got := len(readCache(t, p.a)); got != 0 {
		t.Errorf("cache holds %d entries, want it dropped", got)
	}
	if got := len(p.a.ReadCatalog(t)); got != 0 {
		t.Errorf("server holds %d catalog entries, want none sent", got)
	}
}

func TestRecoverVault_RefusesAnEpochIdThatTheSignedAnnouncementDoesNotName(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	p.own.CreateRestoreEpoch(t)
	claimed := p.a.RecoverVaultDeps()
	claimed.Heads.Revisions = cloud.NewRevisions(synctest.EpochClaim{Revisions: p.a.Cloud, ID: bytes.Repeat([]byte{0xAB}, 16)})

	err := usecase.NewRecoverVault(claimed).Execute(t.Context(), source)

	if !errors.Is(err, usecase.ErrEpochUntrusted) {
		t.Errorf("Execute = %v, want ErrEpochUntrusted", err)
	}
	if got := p.a.Link(t, source).RestoreEpochID; len(got) != 0 {
		t.Errorf("epoch id of the link = %x, want none stored from an unsigned claim", got)
	}
}

func TestRecoverVault_StoresTheEpochIdOfTheSignedAnnouncement(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	announced := p.own.CreateRestoreEpoch(t)

	if err := usecase.NewRecoverVault(p.a.RecoverVaultDeps()).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	if got := p.a.Link(t, source).RestoreEpochID; !bytes.Equal(got, announced) {
		t.Errorf("epoch id of the link = %x, want %x of the announcement", got, announced)
	}
}

const phoneVault = "Phone"

func (p *pair) addPhone(t *testing.T) *synctest.Computer {
	t.Helper()
	phone := synctest.NewPhone(t, p.server, p.clock, phoneVault, p.words)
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

func hasLiveHead(t *testing.T, c *synctest.Computer, id domain.VaultID, path string) bool {
	t.Helper()
	key := c.GetVaultKey(t, id)
	for _, head := range c.ReadChanges(t, c.GetRemoteID(t, id)) {
		if !head.GetRevision().GetDeleted() && synctest.OpenMeta(t, key, head.GetRevision()).Path == path {
			return true
		}
	}
	return false
}

func isSameRow(a, b synctest.FileRow) bool {
	return bytes.Equal(a.FileID, b.FileID) && a.Path == b.Path && a.BaseHash == b.BaseHash && bytes.Equal(a.HeadRev, b.HeadRev)
}

func checkStillListed(t *testing.T, phone *synctest.Computer, path string, before synctest.FileRow) {
	t.Helper()
	if !phone.IsAbsent(t, phoneVault, path) {
		t.Errorf("the phone no longer lists %s", path)
	}
	if row, isThere := phone.GetFileRow(t, phoneVault, path); !isThere || !isSameRow(row, before) {
		t.Errorf("record of %s = %+v (there: %v), want %+v unchanged", path, row, isThere, before)
	}
}

func TestRecoverVault_KeepsAFileThatIsNotDownloadedWhenTheServerHasItsHead(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	row := p.writeAbsentFile(t, phone, "Books/Guide.pdf", 5<<20)
	before := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))
	commits := p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure)

	if err := usecase.NewRecoverVault(phone.RecoverVaultDeps()).Execute(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}

	if got := p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure) - commits; got != 0 {
		t.Errorf("commit calls of the recovery = %d, want none", got)
	}
	after := p.a.ReadChanges(t, p.a.GetRemoteID(t, source))
	if len(after) != len(before) || !bytes.Equal(after[0].GetRevId(), before[0].GetRevId()) || after[0].GetRevision().GetDeleted() {
		t.Errorf("heads after the recovery = %v, want %v unchanged", after, before)
	}
	checkStillListed(t, phone, "Books/Guide.pdf", row)
	if link := phone.Link(t, phoneVault); link.Recovery != nil {
		t.Errorf("recovery of the link = %+v, want it finished", link.Recovery)
	}
}

func TestRecoverVault_SendsNoRemovalForAFileThatIsNotDownloadedAndThatTheServerLost(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		size int
	}{
		{name: "small", path: "Books/Receipt.pdf", size: 1 << 10},
		{name: "large", path: "Books/Guide.pdf", size: 5 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newOwnFirst(t)
			p.a.Connect(t, source)
			phone := p.addPhone(t)
			kept := p.own.CreateSnapshot(t)
			row := p.writeAbsentFile(t, phone, tc.path, tc.size)
			p.own.RollBack(t, kept)
			announced := p.own.CreateRestoreEpoch(t)

			if err := usecase.NewRecoverVault(phone.RecoverVaultDeps()).Execute(t.Context(), phoneVault); err != nil {
				t.Fatal(err)
			}

			link := phone.Link(t, phoneVault)
			if !bytes.Equal(link.RestoreEpochID, announced) || link.Recovery != nil {
				t.Errorf("link = epoch %x recovery %+v, want epoch %x and the recovery finished", link.RestoreEpochID, link.Recovery, announced)
			}
			if head, isThere := readHead(t, phone, phoneVault, readFileID(t, row)); isThere {
				t.Errorf("server holds %v for %s, want no head", head, tc.path)
			}
			checkStillListed(t, phone, tc.path, row)
		})
	}
}

func TestRecoverVault_SendsTheOtherNotesOfAVaultWithAFileThatIsNotDownloaded(t *testing.T) {
	p := newOwnFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	kept := p.own.CreateSnapshot(t)
	row := p.writeAbsentFile(t, phone, "Books/Guide.pdf", 5<<20)
	phone.WriteNote(phoneVault, "Shopping list.md", "milk")
	if err := phone.Sync(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}
	p.restoreAndAnnounce(t, kept)

	if err := usecase.NewRecoverVault(phone.RecoverVaultDeps()).Execute(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}

	if !hasLiveHead(t, phone, phoneVault, "Shopping list.md") {
		t.Error("server holds no head of Shopping list.md, want the note sent again")
	}
	if head, isThere := readHead(t, phone, phoneVault, readFileID(t, row)); isThere {
		t.Errorf("server holds %v for Books/Guide.pdf, want no head", head)
	}
	checkStillListed(t, phone, "Books/Guide.pdf", row)
}

func TestRecoverVault_SendsNothingForAFileThatIsNotDownloadedWhoseBodyTheServerLost(t *testing.T) {
	t.Parallel()
	p := newFirst(t)
	p.a.Connect(t, source)
	phone := p.addPhone(t)
	row := p.writeAbsentFile(t, phone, "Books/Guide.pdf", 5<<20)
	remote := p.a.GetRemoteID(t, source)
	head, isThere := readHead(t, p.a, source, readFileID(t, row))
	if !isThere {
		t.Fatal("server holds no head of Books/Guide.pdf")
	}
	p.a.DropBlob(t, remote, head.GetRevision().GetBlobId())
	commits := p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure)

	if err := usecase.NewRecoverVault(phone.RecoverVaultDeps()).Execute(t.Context(), phoneVault); err != nil {
		t.Fatal(err)
	}

	if got := p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure) - commits; got != 0 {
		t.Errorf("commit calls of the recovery = %d, want none", got)
	}
	if after, isThere := readHead(t, p.a, source, readFileID(t, row)); !isThere || !bytes.Equal(after.GetRevId(), head.GetRevId()) {
		t.Errorf("head of Books/Guide.pdf after the recovery = %v, want %v unchanged", after, head)
	}
	checkStillListed(t, phone, "Books/Guide.pdf", row)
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

	if err := usecase.NewRecoverVault(p.a.RecoverVaultDeps()).Execute(t.Context(), source); err != nil {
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
