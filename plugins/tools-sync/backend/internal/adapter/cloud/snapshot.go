package cloud

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// snapshotLife is how long an answer is kept while no stream is open to name its changes: the passes of one round share it.
const snapshotLife = 30 * time.Second

// Snapshot keeps the chain, the catalog, the subscription and the shares of the account between the reads of the passes.
// While the stream of hints is open an answer is kept until the stream names a change of it; without the stream it is
// kept for snapshotLife. A write of this device drops what it changes, since the server does not hint a change back to
// the session that made it. A read keeps its answer only when no drop came while it ran. A changed catalog is read only
// after the last kept version, since the log only grows; a hint that a vault was deleted drops the kept catalog. A read
// under ports.WithFreshReads goes to the server, for the whole catalog, and keeps its answer for the passes.
// It counts the changes of the catalog: a hint of a version past the highest one hinted, a write of this device to the
// catalog and a drop of the account.
type Snapshot struct {
	mu             sync.Mutex
	now            func() time.Time
	isOpen         bool
	catalogVersion uint64
	catalogChanges uint64
	chain          snapshotEntry[[]byte]
	catalog        snapshotEntry[[]*syncv1.CatalogEntry]
	subscription   snapshotEntry[syncprotocol.Subscription]
	shares         snapshotEntry[[]*syncv1.ShareSummary]
}

// snapshotEntry is one kept answer; a zero readAt means none is kept.
type snapshotEntry[T any] struct {
	value      T
	readAt     time.Time
	generation uint64
}

type chainReads interface {
	readChain(ctx context.Context, fetch func() ([]byte, error)) ([]byte, error)
	dropChain()
}

type catalogReads interface {
	readCatalog(ctx context.Context, fetch func(ctx context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error)) ([]*syncv1.CatalogEntry, error)
	dropCatalog()
}

type subscriptionReads interface {
	readSubscription(ctx context.Context, fetch func() (syncprotocol.Subscription, error)) (syncprotocol.Subscription, error)
	dropSubscription()
}

type shareReads interface {
	readShares(ctx context.Context, fetch func() ([]*syncv1.ShareSummary, error)) ([]*syncv1.ShareSummary, error)
	dropShares()
}

// NewSnapshot returns an empty snapshot over the clock now.
func NewSnapshot(now func() time.Time) *Snapshot {
	return &Snapshot{mu: sync.Mutex{}, now: now, isOpen: false, catalogVersion: 0, catalogChanges: 0, chain: newEntry[[]byte](),
		catalog: newEntry[[]*syncv1.CatalogEntry](), subscription: newEntry[syncprotocol.Subscription](), shares: newEntry[[]*syncv1.ShareSummary]()}
}

// Serve keeps the reads of each API in the snapshot; a write of an API drops what it changes.
func (s *Snapshot) Serve(apis ...interface{ UseSnapshot(snapshot *Snapshot) }) {
	for _, api := range apis {
		api.UseSnapshot(s)
	}
}

func newEntry[T any]() snapshotEntry[T] {
	var none T
	return snapshotEntry[T]{value: none, readAt: time.Time{}, generation: 0}
}

var _ ports.Snapshot = (*Snapshot)(nil)

// OpenStream runs once a stream sent the heads of the account. It drops every answer, since the account may have changed
// while no stream was open, and keeps the next ones until a hint.
func (s *Snapshot) OpenStream() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isOpen = true
	s.dropAll()
}

// IsStreamOpen reports whether a stream of hints is open that sent the heads of the account, so it names each change.
func (s *Snapshot) IsStreamOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isOpen
}

// CloseStream keeps the next answers for snapshotLife only.
func (s *Snapshot) CloseStream() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isOpen = false
	s.dropAll()
}

// DropAccount drops every answer and counts the stream as closed, for an identity that is gone or belongs to another
// account: the open stream and the answers belong to the account the session signed in to.
func (s *Snapshot) DropAccount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isOpen = false
	s.catalogVersion = 0
	s.catalogChanges++
	s.dropAll()
}

// CountCatalogChanges returns how many changes of the catalog the snapshot counted.
func (s *Snapshot) CountCatalogChanges() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.catalogChanges
}

// ApplyAccount drops the answers the hint names a change of. A stream that opens sends the heads of the account first;
// the drop at the open already covers them.
func (s *Snapshot) ApplyAccount(hint ports.AccountHint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if hint.CatalogVersion > getCatalogVersion(s.catalog.value) {
		s.markCatalogStale()
	}
	if hint.CatalogVersion > s.catalogVersion {
		s.catalogVersion = hint.CatalogVersion
		s.catalogChanges++
	}
	if hint.ChainLength > 0 {
		drop(&s.chain)
	}
	if hint.IsUsageChanged {
		drop(&s.catalog)
	}
	if hint.IsEntitlementChanged || hint.IsUsageChanged {
		drop(&s.subscription)
	}
}

// ApplyShare drops the list of the shares.
func (s *Snapshot) ApplyShare(ports.ShareHint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop(&s.shares)
}

func (s *Snapshot) dropAll() {
	drop(&s.chain)
	drop(&s.catalog)
	drop(&s.subscription)
	drop(&s.shares)
}

func (s *Snapshot) dropChain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop(&s.chain)
}

func (s *Snapshot) dropCatalog() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalogChanges++
	s.markCatalogStale()
}

func (s *Snapshot) markCatalogStale() {
	s.catalog.readAt = time.Time{}
	s.catalog.generation++
}

func (s *Snapshot) dropSubscription() {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop(&s.subscription)
}

func (s *Snapshot) dropShares() {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop(&s.shares)
}

func drop[T any](entry *snapshotEntry[T]) {
	var none T
	entry.value, entry.readAt = none, time.Time{}
	entry.generation++
}

func (s *Snapshot) readChain(ctx context.Context, fetch func() ([]byte, error)) ([]byte, error) {
	return readEntry(ctx, s, &s.chain, fetch)
}

func (s *Snapshot) readSubscription(ctx context.Context, fetch func() (syncprotocol.Subscription, error)) (syncprotocol.Subscription, error) {
	return readEntry(ctx, s, &s.subscription, fetch)
}

func (s *Snapshot) readShares(ctx context.Context, fetch func() ([]*syncv1.ShareSummary, error)) ([]*syncv1.ShareSummary, error) {
	return readEntry(ctx, s, &s.shares, fetch)
}

func readEntry[T any](ctx context.Context, s *Snapshot, entry *snapshotEntry[T], fetch func() (T, error)) (T, error) {
	s.mu.Lock()
	if s.isKept(ctx, entry.readAt) {
		value := entry.value
		s.mu.Unlock()
		return value, nil
	}
	generation := entry.generation
	s.mu.Unlock()
	value, err := fetch()
	if err != nil {
		return value, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.generation == generation {
		entry.value, entry.readAt = value, s.now()
	}
	return value, nil
}

func (s *Snapshot) isKept(ctx context.Context, readAt time.Time) bool {
	return !ports.IsFreshAsked(ctx) && !readAt.IsZero() && (s.isOpen || s.now().Sub(readAt) < snapshotLife)
}

func (s *Snapshot) readCatalog(ctx context.Context, fetch func(ctx context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error)) ([]*syncv1.CatalogEntry, error) {
	s.mu.Lock()
	if s.isKept(ctx, s.catalog.readAt) {
		kept := s.catalog.value
		s.mu.Unlock()
		return kept, nil
	}
	kept, generation := s.catalog.value, s.catalog.generation
	s.mu.Unlock()
	if ports.IsFreshAsked(ctx) {
		kept = nil
	}
	since := getCatalogVersion(kept)
	fresh, err := fetch(ctx, since)
	if err != nil {
		return nil, err
	}
	entries, isJoined := appendCatalog(kept, fresh)
	if !isJoined {
		if entries, err = fetch(ctx, 0); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.catalog.generation == generation {
		s.catalog.value, s.catalog.readAt = entries, s.now()
	}
	return entries, nil
}

func appendCatalog(kept, fresh []*syncv1.CatalogEntry) ([]*syncv1.CatalogEntry, bool) {
	if len(fresh) > 0 && fresh[0].GetVersion() != getCatalogVersion(kept)+1 {
		return nil, false
	}
	return append(append(make([]*syncv1.CatalogEntry, 0, len(kept)+len(fresh)), kept...), fresh...), true
}

func getCatalogVersion(entries []*syncv1.CatalogEntry) uint64 {
	if len(entries) == 0 {
		return 0
	}
	return entries[len(entries)-1].GetVersion()
}
