package restore_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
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
