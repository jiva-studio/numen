package cloud

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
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
		t.Errorf("reads = %d, want 2: one stored within %v and one after", server.reads, snapshotLife)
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
	requested, err := snapshot.readChain(ports.WithFreshReads(t.Context()), server.read)
	if err != nil {
		t.Fatal(err)
	}
	stored := mustRead(t, snapshot, server.read)

	if server.reads != 2 || string(requested) != "chain-2" || string(stored) != "chain-2" {
		t.Errorf("reads = %d, requested %q, stored %q; want 2 reads and the requested answer stored for the passes", server.reads, requested, stored)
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
	requested, err := snapshot.readCatalog(ports.WithFreshReads(t.Context()), fetch)
	if err != nil {
		t.Fatal(err)
	}
	stored := mustReadCatalog(t, snapshot, fetch)

	if len(requested) != 0 || len(stored) != 0 || !slices.Equal(since, []uint64{0, 0}) {
		t.Errorf("requested %v, stored %v after reads after %v; want the empty catalog of the server read whole and stored", versionsOf(requested), versionsOf(stored), since)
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

// countedReads is the subscription and the shares of the server, counting the reads of each.
type countedReads struct {
	subscriptions int
	shares        int
}

func (c *countedReads) readSubscription() (accountprotocol.Subscription, error) {
	c.subscriptions++
	return accountprotocol.Subscription{PlanID: "prod_basic"}, nil
}

func (c *countedReads) readShares() ([]*syncv1.ShareSummary, error) {
	c.shares++
	return []*syncv1.ShareSummary{{ShareRootId: []byte("share-1")}}, nil
}

func (c *countedReads) readBoth(t *testing.T, snapshot *Snapshot) {
	t.Helper()
	if _, err := snapshot.readSubscription(t.Context(), c.readSubscription); err != nil {
		t.Fatal(err)
	}
	if _, err := snapshot.readShares(t.Context(), c.readShares); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshot_KeepsAnAnswerForTwentyNineSecondsAndReadsItAgainAtThirty(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, server := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}
	mustRead(t, snapshot, server.read)

	clock.now = clock.now.Add(29 * time.Second)
	mustRead(t, snapshot, server.read)
	if server.reads != 1 {
		t.Fatalf("reads after 29 seconds = %d, want the answer stored", server.reads)
	}
	clock.now = clock.now.Add(time.Second)
	mustRead(t, snapshot, server.read)

	if server.reads != 2 {
		t.Errorf("reads after 30 seconds = %d, want the answer read again", server.reads)
	}
}

func TestSnapshot_DropsEveryAnswerWhenTheStreamOpens(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, chains, server := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}, &countedReads{}
	mustRead(t, snapshot, chains.read)
	server.readBoth(t, snapshot)

	snapshot.OpenStream()
	mustRead(t, snapshot, chains.read)
	server.readBoth(t, snapshot)

	if chains.reads != 2 || server.subscriptions != 2 || server.shares != 2 {
		t.Errorf("reads of the chain, the subscription and the shares = %d, %d, %d, want each read again after the open",
			chains.reads, server.subscriptions, server.shares)
	}
}

func TestSnapshot_DropsEveryAnswerAndKeepsTheNextForThirtySecondsWhenTheStreamCloses(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, chains := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}
	snapshot.OpenStream()
	mustRead(t, snapshot, chains.read)

	snapshot.CloseStream()
	mustRead(t, snapshot, chains.read)
	if chains.reads != 2 {
		t.Fatalf("reads after the stream closed = %d, want the chain read again", chains.reads)
	}
	if snapshot.IsStreamOpen() {
		t.Error("the snapshot counts a closed stream as open")
	}
	clock.now = clock.now.Add(time.Hour)
	mustRead(t, snapshot, chains.read)

	if chains.reads != 3 {
		t.Errorf("reads an hour after the stream closed = %d, want the chain read again", chains.reads)
	}
}

func TestSnapshot_KeepsTheCatalogAfterAHintOfItsOwnVersion(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	fetches := 0
	fetch := func(context.Context, uint64) ([]*syncv1.CatalogEntry, error) {
		fetches++
		return catalogOf(1, 2), nil
	}
	mustReadCatalog(t, snapshot, fetch)

	snapshot.ApplyAccount(ports.AccountHint{CatalogVersion: 2})
	got := mustReadCatalog(t, snapshot, fetch)

	if fetches != 1 || !slices.Equal(versionsOf(got), []uint64{1, 2}) {
		t.Errorf("fetches = %d and catalog %v, want the stored versions 1 and 2 without a read", fetches, versionsOf(got))
	}
}

func TestSnapshot_DropsTheChainAfterAHintOfAChainOfOneDevice(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot, chains := NewSnapshot(clock.Now), &countedChain{chain: []byte("chain-1")}
	snapshot.OpenStream()
	mustRead(t, snapshot, chains.read)

	snapshot.ApplyAccount(ports.AccountHint{ChainLength: 1})
	mustRead(t, snapshot, chains.read)

	if chains.reads != 2 {
		t.Errorf("reads = %d, want the chain read again after the hint", chains.reads)
	}
}

func TestSnapshot_DropsTheSubscriptionOnlyAfterAHintOfTheSubscriptionOrTheStoredBytes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		hint  ports.AccountHint
		reads int
	}{
		{name: "a hint of the subscription", hint: ports.AccountHint{IsEntitlementChanged: true}, reads: 2},
		{name: "a hint of the stored bytes", hint: ports.AccountHint{IsUsageChanged: true}, reads: 2},
		{name: "a hint of the chain", hint: ports.AccountHint{ChainLength: 2}, reads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
			snapshot, server := NewSnapshot(clock.Now), &countedReads{}
			snapshot.OpenStream()
			server.readBoth(t, snapshot)

			snapshot.ApplyAccount(tc.hint)
			server.readBoth(t, snapshot)

			if server.subscriptions != tc.reads {
				t.Errorf("reads of the subscription = %d, want %d", server.subscriptions, tc.reads)
			}
		})
	}
}

func TestSnapshot_DoesNotKeepACatalogReadWhileAWriteDroppedIt(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	fetches := 0
	fetch := func(context.Context, uint64) ([]*syncv1.CatalogEntry, error) {
		fetches++
		if fetches == 1 {
			snapshot.dropCatalog()
		}
		return nil, nil
	}

	mustReadCatalog(t, snapshot, fetch)
	mustReadCatalog(t, snapshot, fetch)

	if fetches != 2 {
		t.Errorf("fetches = %d, want 2: the first answer may miss the write", fetches)
	}
}

func TestSnapshot_ReturnsTheCachedCatalog(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	fetch := func(context.Context, uint64) ([]*syncv1.CatalogEntry, error) { return catalogOf(1, 2), nil }
	mustReadCatalog(t, snapshot, fetch)

	got := mustReadCatalog(t, snapshot, func(context.Context, uint64) ([]*syncv1.CatalogEntry, error) {
		t.Error("the stored catalog was read from the server again")
		return nil, nil
	})

	if !slices.Equal(versionsOf(got), []uint64{1, 2}) {
		t.Errorf("catalog = %v, want the stored versions 1 and 2", versionsOf(got))
	}
}

func TestSnapshot_ReturnsTheFailureOfACatalogReadAndKeepsNothing(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	rejected := errors.New("the sync server rejected the read")
	answers := []error{rejected, nil}
	fetch := func(context.Context, uint64) ([]*syncv1.CatalogEntry, error) {
		err := answers[0]
		answers = answers[1:]
		if err != nil {
			return nil, err
		}
		return catalogOf(1), nil
	}

	if _, err := snapshot.readCatalog(t.Context(), fetch); !errors.Is(err, rejected) {
		t.Fatalf("readCatalog = %v, want the error of the server", err)
	}
	got := mustReadCatalog(t, snapshot, fetch)

	if !slices.Equal(versionsOf(got), []uint64{1}) {
		t.Errorf("catalog after a failed read = %v, want version 1 read again", versionsOf(got))
	}
}

func TestSnapshot_ReturnsTheFailureOfTheReadOfTheWholeCatalog(t *testing.T) {
	t.Parallel()
	clock := &snapshotClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)}
	snapshot := NewSnapshot(clock.Now)
	snapshot.OpenStream()
	rejected := errors.New("the sync server rejected the read")
	fetch := func(_ context.Context, after uint64) ([]*syncv1.CatalogEntry, error) {
		if after == 0 {
			return nil, rejected
		}
		return catalogOf(5), nil
	}
	mustReadCatalog(t, snapshot, func(context.Context, uint64) ([]*syncv1.CatalogEntry, error) { return catalogOf(1, 2), nil })
	snapshot.dropCatalog()

	got, err := snapshot.readCatalog(t.Context(), fetch)

	if !errors.Is(err, rejected) || got != nil {
		t.Errorf("readCatalog = %v, %v, want no catalog and the error of the whole read", versionsOf(got), err)
	}
}
