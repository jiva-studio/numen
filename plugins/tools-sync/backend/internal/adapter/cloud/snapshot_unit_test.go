package cloud

import (
	"context"
	"slices"
	"testing"
	"time"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type snapshotClock struct{ now time.Time }

func (c *snapshotClock) Now() time.Time { return c.now }

// countedChain is a chain of the server that counts its reads.
type countedChain struct {
	reads int
	chain []byte
}

func (c *countedChain) read() ([]byte, error) {
	c.reads++
	return c.chain, nil
}

func TestSnapshot_KeepsTheChainWhileTheStreamIsOpenUntilAHintOfALongerOne(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, server := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}
	snapshot.OpenStream()

	for range 3 {
		clock.now = clock.now.Add(time.Hour)
		mustRead(t, snapshot, server.read)
	}
	snapshot.ApplyAccount(ports.AccountHint{IsUsageChanged: true})
	mustRead(t, snapshot, server.read)
	if server.reads != 1 {
		t.Fatalf("reads = %d, want one while no hint names the chain", server.reads)
	}

	server.chain = []byte("chain-2")
	snapshot.ApplyAccount(ports.AccountHint{ChainLength: 2})
	got := mustRead(t, snapshot, server.read)

	if server.reads != 2 || string(got) != "chain-2" {
		t.Errorf("reads = %d and chain %q after the hint, want 2 and the longer chain", server.reads, got)
	}
}

func TestSnapshot_KeepsAnAnswerForTheRoundOnlyWhileTheStreamIsClosed(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, server := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}

	mustRead(t, snapshot, server.read)
	clock.now = clock.now.Add(snapshotLife - time.Second)
	mustRead(t, snapshot, server.read)
	clock.now = clock.now.Add(time.Second)
	mustRead(t, snapshot, server.read)

	if server.reads != 2 {
		t.Errorf("reads = %d, want 2: one kept within %v and one after", server.reads, snapshotLife)
	}
}

func TestSnapshot_DoesNotKeepAnAnswerReadWhileAHintDroppedIt(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	reads := 0
	read := func() ([]byte, error) {
		reads++
		if reads == 1 {
			snapshot.ApplyAccount(ports.AccountHint{ChainLength: 3})
		}
		return []byte("chain"), nil
	}

	mustRead(t, snapshot, read)
	mustRead(t, snapshot, read)

	if reads != 2 {
		t.Errorf("reads = %d, want 2: the answer of the first read may be older than the hint", reads)
	}
}

func catalogOf(versions ...uint64) []*syncv1.CatalogEntry {
	entries := make([]*syncv1.CatalogEntry, len(versions))
	for i, version := range versions {
		entries[i] = &syncv1.CatalogEntry{Version: version}
	}
	return entries
}

func versionsOf(entries []*syncv1.CatalogEntry) []uint64 {
	versions := make([]uint64, len(entries))
	for i, entry := range entries {
		versions[i] = entry.GetVersion()
	}
	return versions
}

func TestSnapshot_ReadsOnlyTheEntriesOfTheCatalogAfterTheLastReadVersion(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	server := catalogOf(1, 2)
	var since []uint64
	fetch := func(_ context.Context, after uint64) ([]*syncv1.CatalogEntry, error) {
		since = append(since, after)
		return slices.DeleteFunc(slices.Clone(server), func(entry *syncv1.CatalogEntry) bool { return entry.GetVersion() <= after }), nil
	}

	mustReadCatalog(t, snapshot, fetch)
	mustReadCatalog(t, snapshot, fetch)
	server = catalogOf(1, 2, 3)
	snapshot.ApplyAccount(ports.AccountHint{CatalogVersion: 3})
	got, err := snapshot.readCatalog(t.Context(), fetch)

	if err != nil || !slices.Equal(versionsOf(got), []uint64{1, 2, 3}) {
		t.Fatalf("catalog = %v, %v, want versions 1 to 3", versionsOf(got), err)
	}
	if !slices.Equal(since, []uint64{0, 2}) {
		t.Errorf("reads after versions %v, want the whole catalog, then after version 2 only", since)
	}
}

func TestSnapshot_ReadsTheWholeCatalogWhenTheNewEntriesDoNotFollowTheLastReadVersion(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	var since []uint64
	answers := [][]*syncv1.CatalogEntry{catalogOf(1, 2), catalogOf(5), catalogOf(1, 2, 5)}
	fetch := func(_ context.Context, after uint64) ([]*syncv1.CatalogEntry, error) {
		since = append(since, after)
		answer := answers[0]
		answers = answers[1:]
		return answer, nil
	}

	mustReadCatalog(t, snapshot, fetch)
	snapshot.dropCatalog()
	got := mustReadCatalog(t, snapshot, fetch)

	if !slices.Equal(versionsOf(got), []uint64{1, 2, 5}) || !slices.Equal(since, []uint64{0, 2, 0}) {
		t.Errorf("catalog = %v after reads after %v, want 1, 2, 5 read again whole", versionsOf(got), since)
	}
}

func mustRead(t *testing.T, snapshot *Snapshot, read func() ([]byte, error)) []byte {
	t.Helper()
	chain, err := snapshot.readChain(t.Context(), read)
	if err != nil {
		t.Fatal(err)
	}
	return chain
}

func mustReadCatalog(t *testing.T, snapshot *Snapshot, fetch func(context.Context, uint64) ([]*syncv1.CatalogEntry, error)) []*syncv1.CatalogEntry {
	t.Helper()
	entries, err := snapshot.readCatalog(t.Context(), fetch)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestSnapshot_ReadsTheServerForAReadThePersonAskedForAndKeepsItsAnswer(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, server := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}
	snapshot.OpenStream()
	mustRead(t, snapshot, server.read)

	server.chain = []byte("chain-2")
	asked, err := snapshot.readChain(ports.WithFreshReads(t.Context()), server.read)
	if err != nil {
		t.Fatal(err)
	}
	kept := mustRead(t, snapshot, server.read)

	if server.reads != 2 || string(asked) != "chain-2" || string(kept) != "chain-2" {
		t.Errorf("reads = %d, asked %q, kept %q; want 2 reads and the asked answer kept for the passes", server.reads, asked, kept)
	}
}

func TestSnapshot_ReadsTheWholeCatalogAfterAHintThatAVaultWasDeleted(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	server := catalogOf(1, 2)
	var since []uint64
	fetch := func(_ context.Context, after uint64) ([]*syncv1.CatalogEntry, error) {
		since = append(since, after)
		return slices.DeleteFunc(slices.Clone(server), func(entry *syncv1.CatalogEntry) bool { return entry.GetVersion() <= after }), nil
	}

	mustReadCatalog(t, snapshot, fetch)
	server = nil
	snapshot.ApplyAccount(ports.AccountHint{IsUsageChanged: true})
	got := mustReadCatalog(t, snapshot, fetch)

	if len(got) != 0 || !slices.Equal(since, []uint64{0, 0}) {
		t.Errorf("catalog = %v after reads after %v, want the empty catalog of the server read whole", versionsOf(got), since)
	}
}

func TestSnapshot_ReadsTheWholeCatalogForAReadThePersonAskedFor(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	server := catalogOf(1, 2)
	var since []uint64
	fetch := func(_ context.Context, after uint64) ([]*syncv1.CatalogEntry, error) {
		since = append(since, after)
		return slices.DeleteFunc(slices.Clone(server), func(entry *syncv1.CatalogEntry) bool { return entry.GetVersion() <= after }), nil
	}

	mustReadCatalog(t, snapshot, fetch)
	server = nil
	asked, err := snapshot.readCatalog(ports.WithFreshReads(t.Context()), fetch)
	if err != nil {
		t.Fatal(err)
	}
	kept := mustReadCatalog(t, snapshot, fetch)

	if len(asked) != 0 || len(kept) != 0 || !slices.Equal(since, []uint64{0, 0}) {
		t.Errorf("asked %v, kept %v after reads after %v; want the empty catalog of the server read whole and kept", versionsOf(asked), versionsOf(kept), since)
	}
}

func TestSnapshot_ReadsTheWholeCatalogAndTheChainOfTheNextAccountAfterTheAccountIsDropped(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, chains := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-of-account-1")}
	snapshot.OpenStream()
	server := catalogOf(1, 2)
	var since []uint64
	fetch := func(_ context.Context, after uint64) ([]*syncv1.CatalogEntry, error) {
		since = append(since, after)
		return slices.DeleteFunc(slices.Clone(server), func(entry *syncv1.CatalogEntry) bool { return entry.GetVersion() <= after }), nil
	}
	mustReadCatalog(t, snapshot, fetch)
	mustRead(t, snapshot, chains.read)

	snapshot.DropAccount()
	server, chains.chain = catalogOf(1), []byte("chain-of-account-2")
	catalog := mustReadCatalog(t, snapshot, fetch)
	chain := mustRead(t, snapshot, chains.read)

	if !slices.Equal(versionsOf(catalog), []uint64{1}) || !slices.Equal(since, []uint64{0, 0}) {
		t.Errorf("catalog = %v after reads after %v, want the catalog of the next account read whole", versionsOf(catalog), since)
	}
	if string(chain) != "chain-of-account-2" {
		t.Errorf("chain = %q, want the chain of the next account", chain)
	}
	if snapshot.IsStreamOpen() {
		t.Error("the snapshot counts the stream of the dropped account as open")
	}
}

func TestSnapshot_DoesNotKeepAnAnswerReadWhileTheAccountWasDropped(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	reads := 0
	read := func() ([]byte, error) {
		reads++
		if reads == 1 {
			snapshot.DropAccount()
		}
		return []byte("chain"), nil
	}

	mustRead(t, snapshot, read)
	mustRead(t, snapshot, read)

	if reads != 2 {
		t.Errorf("reads = %d, want 2: the first answer may belong to the dropped account", reads)
	}
}
